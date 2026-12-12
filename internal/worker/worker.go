// Package worker runs background jobs: webhook delivery, agent runs, scheduled
// prompts, notification fan-out and session cleanup.
package worker

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/robfig/cron/v3"

	"github.com/neurorune/itsaplan/internal/config"
	"github.com/neurorune/itsaplan/internal/store"
	"github.com/neurorune/itsaplan/internal/telegram"
)

// Worker owns the background loops.
type Worker struct {
	cfg      *config.Config
	st       *store.Store
	log      *slog.Logger
	http     *http.Client
	telegram *telegram.Client
	name     string
}

// New builds a worker.
func New(cfg *config.Config, st *store.Store, log *slog.Logger) *Worker {
	w := &Worker{cfg: cfg, st: st, log: log, name: "worker-" + strconv.Itoa(time.Now().Nanosecond()%1000)}
	w.http = &http.Client{
		Timeout: 20 * time.Second,
		Transport: &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			DialContext:           safeDialContext,
			ForceAttemptHTTP2:     true,
			MaxIdleConns:          20,
			IdleConnTimeout:       60 * time.Second,
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: 15 * time.Second,
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return fmt.Errorf("too many redirects")
			}
			if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
				return fmt.Errorf("redirect to unsupported scheme")
			}
			return nil
		},
	}
	if cfg.TelegramToken != "" {
		w.telegram = telegram.New(cfg.TelegramToken)
	}
	return w
}

// Run starts every loop and blocks until the context is canceled.
func (w *Worker) Run(ctx context.Context) {
	var wg sync.WaitGroup
	start := func(name string, interval time.Duration, fn func(context.Context)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			w.loop(ctx, name, interval, fn)
		}()
	}
	start("webhooks", 3*time.Second, w.deliverWebhooks)
	start("sessions", time.Hour, func(ctx context.Context) {
		if err := w.st.DeleteExpiredSessions(ctx); err != nil {
			w.log.Warn("session cleanup", "err", err)
		}
	})
	start("stale-runs", time.Minute, func(ctx context.Context) {
		if err := w.st.ReclaimStaleRuns(ctx); err != nil {
			w.log.Warn("reclaim runs", "err", err)
		}
	})
	start("schedules", 20*time.Second, w.fireSchedules)
	start("telegram", 10*time.Second, w.sendTelegram)
	if w.cfg.OpenAIAPIKey != "" {
		for i := 0; i < max(1, w.cfg.WorkerConcurrency); i++ {
			start("agent-run", 2*time.Second, w.runAgent)
		}
	} else {
		w.log.Warn("agent runner disabled: OPENAI_API_KEY is not set")
	}
	wg.Wait()
}

func (w *Worker) loop(ctx context.Context, name string, interval time.Duration, fn func(context.Context)) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		func() {
			defer func() {
				if rec := recover(); rec != nil {
					w.log.Error("worker panic", "loop", name, "err", rec)
				}
			}()
			fn(ctx)
		}()
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// ---------------- webhooks ----------------

func (w *Worker) deliverWebhooks(ctx context.Context) {
	items, err := w.st.PendingWebhookDeliveries(ctx, 20)
	if err != nil {
		w.log.Warn("pending webhooks", "err", err)
		return
	}
	for _, item := range items {
		w.deliverOne(ctx, item)
	}
}

func (w *Worker) deliverOne(ctx context.Context, item map[string]any) {
	id, _ := item["id"].(int)
	webhookID, _ := item["webhookId"].(int)
	eventType, _ := item["eventType"].(string)
	attempts, _ := item["attempts"].(int)
	payload, _ := item["payload"].([]byte)
	hook, err := w.st.WebhookByID(ctx, webhookID)
	if err != nil {
		_ = w.st.CompleteWebhookDelivery(ctx, id, false, 0, "", "webhook not found", time.Now().Add(time.Hour))
		return
	}
	secret, _ := w.st.WebhookSecret(ctx, webhookID)
	ts := time.Now().Unix()
	mac := hmac.New(sha256.New, []byte(secret))
	fmt.Fprintf(mac, "%d.", ts)
	mac.Write(payload)
	signature := fmt.Sprintf("t=%d,v1=%s", ts, hex.EncodeToString(mac.Sum(nil)))

	status, body, errMsg, ok, retryable := w.postWebhook(ctx, hook.URL, eventType, id, signature, payload)
	if ok {
		_ = w.st.CompleteWebhookDelivery(ctx, id, true, status, truncate(body, 2000), "", time.Time{})
		return
	}
	retryAt := time.Now().Add(backoff(attempts + 1))
	if !retryable {
		retryAt = time.Now().Add(24 * time.Hour)
		attempts = 4
	}
	_ = w.st.CompleteWebhookDelivery(ctx, id, false, status, truncate(body, 2000), errMsg, retryAt)
	if !retryable {
		// Permanently fail by exhausting the retry budget.
		_, _ = w.st.Pool.Exec(ctx, `UPDATE webhook_delivery SET status='failed' WHERE id=$1`, id)
	}
}

func (w *Worker) postWebhook(ctx context.Context, rawURL, eventType string, id int, signature string, payload []byte) (int, string, string, bool, bool) {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return 0, "", "invalid webhook URL", false, false
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, rawURL, bytes.NewReader(payload))
	if err != nil {
		return 0, "", err.Error(), false, false
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "itsaplan-webhooks/1")
	req.Header.Set("X-Itsaplan-Event", eventType)
	req.Header.Set("X-Itsaplan-Delivery", strconv.Itoa(id))
	req.Header.Set("X-Itsaplan-Signature", signature)
	res, err := w.http.Do(req)
	if err != nil {
		return 0, "", err.Error(), false, true
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(res.Body, 1<<16))
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		return res.StatusCode, string(data), "", true, false
	}
	retryable := res.StatusCode == 408 || res.StatusCode == 429 || res.StatusCode >= 500
	return res.StatusCode, string(data), fmt.Sprintf("HTTP %d", res.StatusCode), false, retryable
}

func backoff(attempt int) time.Duration {
	switch attempt {
	case 1:
		return 15 * time.Second
	case 2:
		return time.Minute
	case 3:
		return 5 * time.Minute
	case 4:
		return 30 * time.Minute
	}
	return time.Hour
}

// ---------------- schedules ----------------

func (w *Worker) fireSchedules(ctx context.Context) {
	due, err := w.st.DueSchedules(ctx, 20)
	if err != nil {
		w.log.Warn("due schedules", "err", err)
		return
	}
	for _, sc := range due {
		if sc.Type == "column" {
			continue
		}
		run := &store.AgentRun{AgentID: sc.AgentID, ProjectID: sc.ProjectID, ScheduleID: &sc.ID,
			Trigger: "schedule", Prompt: sc.Prompt}
		if err := w.st.EnqueueRun(ctx, run); err != nil {
			w.log.Warn("enqueue scheduled run", "err", err)
			continue
		}
		if sc.Type == "cron" && sc.Cron != nil {
			schedule, err := cron.ParseStandard(*sc.Cron)
			if err != nil {
				w.log.Warn("parse cron", "cron", *sc.Cron, "err", err)
				_ = w.st.MarkScheduleRun(ctx, sc.ID, nil)
				continue
			}
			next := schedule.Next(time.Now())
			_ = w.st.MarkScheduleRun(ctx, sc.ID, &next)
		} else {
			// One-shot: deactivate after enqueueing.
			sc.Status = "completed"
			sc.NextRunAt = nil
			_ = w.st.UpdateSchedule(ctx, &sc)
			_ = w.st.MarkScheduleRun(ctx, sc.ID, nil)
		}
	}
}

// ---------------- agent runs ----------------

const defaultAgentInstructions = `You are an AI teammate inside It's a Plan, a project tracker. Be concise and concrete.
Use the issue context provided. Produce the requested work directly in your final answer.
If you are unsure, state the assumptions you made.`

func (w *Worker) runAgent(ctx context.Context) {
	run, err := w.st.ClaimRun(ctx, w.name, 10*time.Minute)
	if err != nil {
		if !store.IsNotFound(err) {
			w.log.Debug("claim run", "err", err)
		}
		return
	}
	runCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	output, inTok, outTok, err := w.executeRun(runCtx, run)
	if err != nil {
		_ = w.st.FinishRun(ctx, run.ID, "failed", "", 0, 0, err.Error())
		w.log.Warn("agent run failed", "run", run.ID, "err", err)
		return
	}
	if err := w.st.FinishRun(ctx, run.ID, "completed", output, inTok, outTok, ""); err != nil {
		w.log.Warn("finish run", "err", err)
	}
	if run.IssueID != nil && strings.TrimSpace(output) != "" {
		if agent, err := w.st.AgentByID(ctx, run.AgentID); err == nil {
			if user, err := w.st.UserByID(ctx, agent.UserID); err == nil {
				_, _ = w.st.AddComment(ctx, run.IssueID, nil, user, output, nil)
			}
		}
	}
}

func (w *Worker) executeRun(ctx context.Context, run *store.AgentRun) (string, int, int, error) {
	agent, err := w.st.AgentByID(ctx, run.AgentID)
	if err != nil {
		return "", 0, 0, err
	}
	model := w.cfg.AgentModel
	if agent.Model != nil && *agent.Model != "" {
		model = *agent.Model
	}
	prompt := strings.TrimSpace(run.Prompt)
	if prompt == "" {
		prompt = "Review this issue and make progress on it."
	}
	contextText := w.issueContext(ctx, run)
	system := agent.Instructions
	if strings.TrimSpace(system) == "" {
		system = defaultAgentInstructions
	}
	temp := 0.3
	if agent.Temperature != nil {
		temp = *agent.Temperature
	}
	body := map[string]any{
		"model": model,
		"messages": []map[string]string{
			{"role": "system", "content": system},
			{"role": "user", "content": contextText + "\n\n---\n\n" + prompt},
		},
		"temperature": temp,
	}
	status, data, err := w.postJSON(ctx, w.cfg.OpenAIBaseURL+"/chat/completions", body, map[string]string{
		"Authorization": "Bearer " + w.cfg.OpenAIAPIKey,
	})
	if err != nil {
		return "", 0, 0, err
	}
	if status < 200 || status >= 300 {
		return "", 0, 0, fmt.Errorf("chat completions: HTTP %d: %s", status, truncate(string(data), 400))
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return "", 0, 0, err
	}
	if len(out.Choices) == 0 {
		return "", 0, 0, fmt.Errorf("model returned no choices")
	}
	return out.Choices[0].Message.Content, out.Usage.PromptTokens, out.Usage.CompletionTokens, nil
}

func (w *Worker) issueContext(ctx context.Context, run *store.AgentRun) string {
	project, err := w.st.ProjectByID(ctx, run.ProjectID)
	if err != nil {
		return "Project #" + strconv.Itoa(run.ProjectID)
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "Project: %s (%s)\n", project.Name, project.Key)
	if project.Description != "" {
		fmt.Fprintf(&sb, "Project description: %s\n", project.Description)
	}
	if run.IssueID != nil {
		if x, err := w.st.IssueByID(ctx, *run.IssueID); err == nil {
			fmt.Fprintf(&sb, "\nIssue %s: %s\nState: %s\nPriority: %s\n", x.Key, x.Title, x.ColumnName, deref(x.Priority, "none"))
			if x.Description != "" {
				fmt.Fprintf(&sb, "\nDescription:\n%s\n", x.Description)
			}
			if feed, err := w.st.IssueFeed(ctx, x.ID, 20); err == nil && len(feed) > 0 {
				sb.WriteString("\nRecent activity:\n")
				for _, a := range feed {
					who := deref(a.ActorName, "Someone")
					if a.Body != nil && *a.Body != "" {
						fmt.Fprintf(&sb, "- %s: %s\n", who, truncate(*a.Body, 500))
					} else if a.Action != nil && *a.Action != "" {
						fmt.Fprintf(&sb, "- %s %s\n", who, *a.Action)
					}
				}
			}
		}
	}
	return sb.String()
}

// ---------------- notifications ----------------

func (w *Worker) sendTelegram(ctx context.Context) {
	if w.telegram == nil {
		return
	}
	items, err := w.st.PendingTelegramNotifications(ctx, 20)
	if err != nil {
		w.log.Warn("pending telegram", "err", err)
		return
	}
	for _, n := range items {
		var text string
		switch n.Type {
		case "issue.commented":
			text = fmt.Sprintf("%s commented on %s", n.ActorName, n.IssueKey)
		case "issue.assigned":
			text = fmt.Sprintf("%s assigned you %s", n.ActorName, n.IssueKey)
		default:
			text = fmt.Sprintf("%s: %s", n.IssueKey, n.IssueTitle)
		}
		if n.IssueKey != "" {
			text += "\n" + n.IssueTitle
		}
		if err := w.telegram.SendMessage(ctx, n.ChatID, text); err != nil {
			w.log.Warn("telegram notification", "err", err)
		}
		_ = w.st.MarkTelegramSent(ctx, n.ID)
	}
}

// ---------------- helpers ----------------

func (w *Worker) postJSON(ctx context.Context, endpoint string, payload any, headers map[string]string) (int, []byte, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return 0, nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := w.http.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	return res.StatusCode, data, nil
}

func deref(s *string, def string) string {
	if s == nil || *s == "" {
		return def
	}
	return *s
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

func isPrivateIP(ip net.IP) bool {
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsUnspecified() || ip.IsMulticast() || ip.IsInterfaceLocalMulticast() {
		return true
	}
	// Block carrier-grade NAT and documentation ranges as well.
	if ip4 := ip.To4(); ip4 != nil {
		if ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127 {
			return true
		}
		if ip4[0] == 169 && ip4[1] == 254 {
			return true
		}
	}
	return false
}

// safeDialContext resolves hosts and refuses private destinations (SSRF guard).
func safeDialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	if len(ips) == 0 {
		return nil, fmt.Errorf("no addresses for %s", host)
	}
	for _, ipAddr := range ips {
		if isPrivateIP(ipAddr.IP) {
			return nil, fmt.Errorf("refusing to connect to private address %s", ipAddr.IP)
		}
	}
	d := &net.Dialer{Timeout: 10 * time.Second}
	return d.DialContext(ctx, network, net.JoinHostPort(ips[0].IP.String(), port))
}
