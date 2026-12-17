// Package worker runs background jobs: webhook delivery, notification outbox,
// import jobs, issue reminders, agent runs, scheduled prompts and cleanup.
package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/neurorune/itsaplan/internal/config"
	"github.com/neurorune/itsaplan/internal/mailer"
	"github.com/neurorune/itsaplan/internal/security"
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
	mail     *mailer.Mailer
	cipher   *security.Cipher
	name     string
}

// New builds a worker.
func New(cfg *config.Config, st *store.Store, log *slog.Logger) *Worker {
	w := &Worker{cfg: cfg, st: st, log: log, name: "worker-" + strconv.Itoa(time.Now().Nanosecond()%1000),
		mail: mailer.New(cfg, log)}
	allowed := append([]string(nil), cfg.SSRFAllowedHosts...)
	w.http = &http.Client{
		Timeout: 20 * time.Second,
		Transport: &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			DialContext:           security.NewSafeDialer(allowed, false),
			ForceAttemptHTTP2:     true,
			MaxIdleConns:          20,
			IdleConnTimeout:       60 * time.Second,
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: 15 * time.Second,
		},
		CheckRedirect: security.RedirectPolicy(security.OutboundOptions{AllowHTTP: true, AllowedHosts: allowed}),
	}
	if ci, err := security.NewCipher(cfg.EncryptionKey); err == nil {
		w.cipher = ci
	} else {
		log.Warn("worker cipher disabled", "err", err)
		w.cipher, _ = security.NewCipher("")
	}
	if token := resolveTelegramToken(context.Background(), st, cfg); token != "" {
		w.telegram = telegram.New(token)
		if strings.TrimSpace(cfg.TelegramBaseURL) != "" {
			w.telegram.BaseURL = cfg.TelegramBaseURL
		}
	}
	return w
}

// resolveTelegramToken prefers the environment token and falls back to the
// admin-managed god:telegram-settings row.
func resolveTelegramToken(ctx context.Context, st *store.Store, cfg *config.Config) string {
	if strings.TrimSpace(cfg.TelegramToken) != "" {
		return strings.TrimSpace(cfg.TelegramToken)
	}
	raw, err := st.Setting(ctx, "god:telegram-settings")
	if err != nil || raw == nil {
		return ""
	}
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil {
		return ""
	}
	for _, k := range []string{"botToken", "token", "telegramBotToken"} {
		if v, ok := m[k].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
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
	poll := w.cfg.WorkerPollInterval
	if poll <= 0 {
		poll = 2 * time.Second
	}
	start("webhooks", intervalOr(w.cfg.WebhookPollInterval, 3*time.Second), w.deliverWebhooks)
	start("notifications", 5*time.Second, w.processNotifications)
	start("imports", intervalOr(w.cfg.ImportPollInterval, 3*time.Second), w.processImports)
	start("reminders", intervalOr(w.cfg.ReminderInterval, time.Hour), w.processReminders)
	start("webhook-cleanup", intervalOr(w.cfg.WebhookCleanupInterval, time.Hour), w.cleanupWebhooks)
	start("sessions", time.Hour, func(ctx context.Context) {
		if err := w.st.DeleteExpiredSessions(ctx); err != nil {
			w.log.Warn("session cleanup", "err", err)
		}
	})
	start("stale-runs", time.Minute, func(ctx context.Context) {
		if err := w.st.ReclaimStaleRuns(ctx); err != nil {
			w.log.Warn("reclaim runs", "err", err)
		}
		if err := w.st.ReclaimStaleScheduleLeases(ctx); err != nil {
			w.log.Warn("reclaim schedule leases", "err", err)
		}
	})
	start("schedules", intervalOr(w.cfg.SchedulePollInterval, 20*time.Second), w.fireSchedules)
	if w.cfg.OpenAIAPIKey != "" {
		for i := 0; i < max(1, w.cfg.WorkerConcurrency); i++ {
			start("agent-run", intervalOr(w.cfg.AgentRunPollInterval, poll), w.runAgent)
		}
	} else {
		w.log.Warn("agent runner disabled: OPENAI_API_KEY is not set")
	}
	wg.Wait()
}

func intervalOr(v, def time.Duration) time.Duration {
	if v <= 0 {
		return def
	}
	return v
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

// ---------------- agent runs ----------------

const defaultAgentInstructions = `You are an AI teammate inside itsplan, a project tracker. Be concise and concrete.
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
	timeout := intervalOr(w.cfg.AgentRunTimeout, 5*time.Minute)
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	output, inTok, outTok, err := w.executeRun(runCtx, run)
	if err != nil {
		maxAttempts := w.cfg.AgentRunMaxAttempts
		if maxAttempts > 0 && run.Attempts < maxAttempts {
			_ = w.st.RetryRun(ctx, run.ID, backoff(run.Attempts), err.Error())
			w.log.Warn("agent run retried", "run", run.ID, "attempt", run.Attempts, "err", err)
			return
		}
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
