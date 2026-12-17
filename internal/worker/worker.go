// Package worker runs background jobs: webhook delivery, notification outbox,
// import jobs, issue reminders, agent runs, scheduled prompts and cleanup.
package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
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
	"github.com/neurorune/itsaplan/internal/imports"
	"github.com/neurorune/itsaplan/internal/mailer"
	"github.com/neurorune/itsaplan/internal/security"
	"github.com/neurorune/itsaplan/internal/store"
	"github.com/neurorune/itsaplan/internal/telegram"
)

const maxImportAttempts = 5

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
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 4 {
				return fmt.Errorf("too many redirects")
			}
			_, _, err := security.ValidateOutboundURL(req.Context(), req.URL.String(), security.OutboundOptions{
				AllowHTTP: true, AllowedHosts: allowed,
			})
			return err
		},
	}
	if ci, err := security.NewCipher(cfg.EncryptionKey); err == nil {
		w.cipher = ci
	} else {
		log.Warn("worker cipher disabled", "err", err)
		w.cipher, _ = security.NewCipher("")
	}
	if token := resolveTelegramToken(context.Background(), st, cfg); token != "" {
		w.telegram = telegram.New(token)
	}
	return w
}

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
	start("webhooks", 3*time.Second, w.deliverWebhooks)
	start("notifications", 5*time.Second, w.processNotifications)
	start("imports", intervalOr(w.cfg.ImportPollInterval, 3*time.Second), w.processImports)
	start("reminders", 10*time.Minute, w.processReminders)
	start("webhook-cleanup", time.Hour, w.cleanupWebhooks)
	start("notification-cleanup", time.Hour, func(ctx context.Context) {
		if n, err := w.st.CleanupNotificationDeliveries(ctx, 30); err != nil {
			w.log.Warn("notification cleanup", "err", err)
		} else if n > 0 {
			w.log.Info("notification cleanup", "removed", n)
		}
		if n, err := w.st.CleanupOIDCStates(ctx); err != nil {
			w.log.Warn("oidc state cleanup", "err", err)
		} else if n > 0 {
			w.log.Info("oidc state cleanup", "removed", n)
		}
	})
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
	if w.cfg.OpenAIAPIKey != "" {
		for i := 0; i < max(1, w.cfg.WorkerConcurrency); i++ {
			start("agent-run", poll, w.runAgent)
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

// ---------------- webhooks ----------------

func (w *Worker) deliverWebhooks(ctx context.Context) {
	lease := time.Duration(w.cfg.WebhookLeaseSeconds) * time.Second
	if lease <= 0 {
		lease = 2 * time.Minute
	}
	items, err := w.st.ClaimDueWebhookDeliveries(ctx, 20, lease)
	if err != nil {
		w.log.Warn("claim webhooks", "err", err)
		return
	}
	maxAttempts := w.cfg.WebhookMaxAttempts
	if maxAttempts <= 0 {
		maxAttempts = 8
	}
	threshold := w.cfg.WebhookDisableThreshold
	if threshold <= 0 {
		threshold = 20
	}
	for _, item := range items {
		if !item.IsActive {
			_ = w.st.MarkWebhookDeliverySkipped(ctx, item.ID)
			continue
		}
		if strings.TrimSpace(item.URL) == "" || item.Secret == "" {
			_ = w.st.FinishWebhookDelivery(ctx, item.ID, item.WebhookID, false, 0, "", "webhook url or secret unavailable", time.Now(), true, threshold)
			continue
		}
		ts := time.Now().Unix()
		payload := item.Payload
		// Include the delivery's event id in the JSON envelope when the
		// producer did not already set one; the signature covers the final body.
		if item.EventID != "" {
			var envelope map[string]any
			if json.Unmarshal(payload, &envelope) == nil {
				if _, ok := envelope["eventId"]; !ok {
					envelope["eventId"] = item.EventID
					if b, err := json.Marshal(envelope); err == nil {
						payload = b
					}
				}
			}
		}
		signature := security.SignPayload(item.Secret, ts, payload)
		status, body, errMsg, ok, retryable := w.postWebhook(ctx, item.URL, item.EventType, item.ID, item.EventID, signature, payload)
		if ok {
			_ = w.st.FinishWebhookDelivery(ctx, item.ID, item.WebhookID, true, status, truncate(body, 2000), "", time.Time{}, false, threshold)
			continue
		}
		final := !retryable || item.Attempts >= maxAttempts
		retryAt := time.Now().Add(backoff(item.Attempts))
		if final {
			retryAt = time.Now()
		}
		if err := w.st.FinishWebhookDelivery(ctx, item.ID, item.WebhookID, false, status, truncate(body, 2000), errMsg, retryAt, final, threshold); err != nil {
			w.log.Warn("finish webhook delivery", "id", item.ID, "err", err)
		}
	}
}

func (w *Worker) postWebhook(ctx context.Context, rawURL, eventType string, id int, eventID, signature string, payload []byte) (int, string, string, bool, bool) {
	_, _, err := security.ValidateOutboundURL(ctx, rawURL, security.OutboundOptions{AllowHTTP: true, AllowedHosts: w.cfg.SSRFAllowedHosts})
	if err != nil {
		return 0, "", err.Error(), false, false
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, rawURL, bytes.NewReader(payload))
	if err != nil {
		return 0, "", err.Error(), false, false
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "itsaplan-webhooks/1")
	req.Header.Set("X-Itsaplan-Event", eventType)
	req.Header.Set("X-Itsaplan-Delivery", strconv.Itoa(id))
	if eventID != "" {
		req.Header.Set("X-Itsaplan-Event-Id", eventID)
	}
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

func (w *Worker) cleanupWebhooks(ctx context.Context) {
	days := w.cfg.WebhookRetentionDays
	if days <= 0 {
		days = 30
	}
	if n, err := w.st.CleanupWebhookDeliveries(ctx, days); err != nil {
		w.log.Warn("webhook cleanup", "err", err)
	} else if n > 0 {
		w.log.Info("webhook cleanup", "removed", n)
	}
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

// ---------------- notification outbox ----------------

func eventKeyForType(typ string) (template, event string) {
	lower := strings.ToLower(typ)
	switch {
	case strings.Contains(lower, "assign"):
		return "assigned", "assigned"
	case strings.Contains(lower, "mention"):
		return "mentioned", "mentioned"
	case strings.Contains(lower, "comment"):
		return "commented", "commented"
	case strings.Contains(lower, "react"):
		return "reacted", "reacted"
	case strings.Contains(lower, "due") || strings.Contains(lower, "remind"):
		return "assigned", "assigned"
	default:
		return "stateChanged", "state_changed"
	}
}

func (w *Worker) buildNotificationPayload(n store.NotificationOutboxSource) (map[string]any, string) {
	link := strings.TrimRight(w.cfg.AppURL, "/")
	if n.IssueID != nil {
		link = fmt.Sprintf("%s/issues/%d", link, *n.IssueID)
	}
	tplKey, eventKey := eventKeyForType(n.Type)
	actor := n.ActorName
	if actor == "" {
		actor = "Someone"
	}
	vars := map[string]string{
		"actor": actor, "ref": n.IssueKey, "title": n.IssueTitle,
		"project": n.ProjectName, "to": "", "from": "", "emoji": "", "role": "",
	}
	subject, text, html, err := mailer.RenderTemplate(tplKey, vars, link, w.cfg.AppName, w.cfg.AppURL)
	if err != nil {
		subject = strings.TrimSpace(n.IssueKey + " " + n.IssueTitle)
		text = fmt.Sprintf("%s: %s\n%s", actor, n.IssueTitle, link)
		html = mailer.Wrap(subject, mailer.TextToHTML(text), w.cfg.AppURL)
	}
	if n.Type == "issue.due_soon" || strings.Contains(strings.ToLower(n.Type), "due") {
		subject = fmt.Sprintf("%s is due", n.IssueKey)
		text = fmt.Sprintf("Reminder: %s (%s) is due.\n%s", n.IssueKey, n.IssueTitle, link)
		html = mailer.Wrap(subject, mailer.TextToHTML(text), w.cfg.AppURL)
	}
	return map[string]any{
		"notificationId": n.ID, "type": n.Type, "event": eventKey,
		"actorName": n.ActorName, "issueKey": n.IssueKey, "issueTitle": n.IssueTitle,
		"projectName": n.ProjectName, "userName": n.UserName, "url": link,
		"subject": subject, "text": text, "html": html,
	}, eventKey
}

func (w *Worker) channelEnabled(ctx context.Context, userID, channel, eventKey string, projectID *int) bool {
	if projectID != nil {
		if prefs, err := w.st.ProjectNotificationPreference(ctx, userID, *projectID); err == nil && prefs != nil {
			if m, ok := prefs[channel+"Events"].(map[string]any); ok {
				if v, ok := m[eventKey].(bool); ok {
					return v
				}
			}
		}
	}
	raw, err := w.st.Setting(ctx, "notify-prefs:"+userID)
	if err != nil || raw == nil {
		return true
	}
	var saved map[string]any
	if json.Unmarshal(raw, &saved) != nil {
		return true
	}
	key := channel + "Events"
	m, ok := saved[key].(map[string]any)
	if !ok {
		return true
	}
	if v, ok := m[eventKey].(bool); ok {
		return v
	}
	return true
}

func (w *Worker) processNotifications(ctx context.Context) {
	// Fan out new inbox notifications into the delivery outbox.
	if sources, err := w.st.UnprocessedNotifications(ctx, 50); err != nil {
		w.log.Warn("notification fanout", "err", err)
	} else {
		for _, n := range sources {
			payload, eventKey := w.buildNotificationPayload(n)
			uid := n.UserID
			projectID := n.ProjectID
			nid := n.ID
			fanoutOK := true
			enqueue := func(channel, recipient, dedupe string) {
				if err := w.st.EnqueueNotificationDelivery(ctx, projectID, &uid, &nid, channel, recipient, payload, dedupe); err != nil {
					fanoutOK = false
					w.log.Warn("enqueue notification delivery", "notification", nid, "channel", channel, "err", err)
				}
			}
			if n.UserEmail != "" && w.mail != nil && w.mail.Enabled() && w.channelEnabled(ctx, uid, "email", eventKey, projectID) {
				enqueue("email", n.UserEmail, fmt.Sprintf("notif:%d:email:%s", nid, n.UserEmail))
			}
			if acct, err := w.st.TelegramAccountFor(ctx, uid); err == nil && acct != nil && w.channelEnabled(ctx, uid, "telegram", eventKey, projectID) {
				recipient := strconv.FormatInt(acct.ChatID, 10)
				enqueue("telegram", recipient, fmt.Sprintf("notif:%d:telegram:%s", nid, recipient))
			}
			if subs, err := w.st.ListPushSubscriptions(ctx, uid); err == nil && w.channelEnabled(ctx, uid, "push", eventKey, projectID) {
				for _, sub := range subs {
					recipient := strconv.Itoa(sub.ID)
					enqueue("push", recipient, fmt.Sprintf("notif:%d:push:%s", nid, recipient))
				}
			}
			if projectID != nil {
				channels := w.notificationChannels(ctx, *projectID)
				if channels.SlackToken != "" && w.channelEnabled(ctx, uid, "slack", eventKey, projectID) {
					if slackUserID, err := w.st.SlackAccountFor(ctx, channels.SlackTeamID, uid); err == nil && slackUserID != "" {
						enqueue("slack", slackUserID, fmt.Sprintf("notif:%d:slack:%s", nid, slackUserID))
					}
				}
				if channels.DiscordToken != "" && w.channelEnabled(ctx, uid, "discord", eventKey, projectID) {
					if acct, err := w.st.DiscordAccountFor(ctx, uid); err == nil && acct != nil && acct.DiscordID != "" {
						enqueue("discord", acct.DiscordID, fmt.Sprintf("notif:%d:discord:%s", nid, acct.DiscordID))
					}
				}
			}
			if fanoutOK {
				if err := w.st.MarkNotificationOutboxed(ctx, n.ID); err != nil {
					w.log.Warn("mark notification outboxed", "id", n.ID, "err", err)
				}
			}
		}
	}

	// Drain due outbox rows.
	lease := time.Duration(w.cfg.NotificationLeaseSeconds) * time.Second
	if lease <= 0 {
		lease = 2 * time.Minute
	}
	items, err := w.st.ClaimDueNotificationDeliveries(ctx, 20, lease)
	if err != nil {
		w.log.Warn("claim notification deliveries", "err", err)
		return
	}
	maxAttempts := w.cfg.NotificationMaxAttempts
	if maxAttempts <= 0 {
		maxAttempts = 5
	}
	for _, d := range items {
		ok, retryable, errMsg := w.deliverNotification(ctx, d)
		final := !ok && (!retryable || d.Attempts >= maxAttempts)
		retryAt := time.Now().Add(backoff(d.Attempts))
		if err := w.st.FinishNotificationDelivery(ctx, d.ID, ok, final, retryAt, errMsg); err != nil {
			w.log.Warn("finish notification delivery", "id", d.ID, "err", err)
		}
	}
}

func (w *Worker) deliverNotification(ctx context.Context, d store.NotificationDeliveryRow) (bool, bool, string) {
	var payload map[string]any
	_ = json.Unmarshal(d.Payload, &payload)
	text := stringField(payload, "text")
	subject := stringField(payload, "subject")
	html := stringField(payload, "html")
	link := stringField(payload, "url")
	switch d.Channel {
	case "email":
		if d.Recipient == "" {
			return false, false, "no recipient"
		}
		if w.mail == nil || !w.mail.Enabled() {
			return false, false, "no email provider configured"
		}
		if subject == "" {
			subject = w.cfg.AppName + " notification"
		}
		if err := w.mail.Send(d.Recipient, subject, text, html); err != nil {
			return false, true, err.Error()
		}
		return true, false, ""
	case "telegram":
		if w.telegram == nil {
			if token := resolveTelegramToken(ctx, w.st, w.cfg); token != "" {
				w.telegram = telegram.New(token)
			}
		}
		if w.telegram == nil {
			return false, false, "telegram not configured"
		}
		chatID, err := strconv.ParseInt(strings.TrimSpace(d.Recipient), 10, 64)
		if err != nil || chatID == 0 {
			return false, false, "invalid chat id"
		}
		msg := text
		if link != "" {
			msg = strings.TrimRight(msg, "\n") + "\n" + link
		}
		if err := w.telegram.SendMessage(ctx, chatID, msg); err != nil {
			var apiErr *telegram.APIError
			if errors.As(err, &apiErr) && apiErr.Code >= 400 && apiErr.Code < 500 && apiErr.Code != http.StatusTooManyRequests {
				return false, false, err.Error()
			}
			return false, true, err.Error()
		}
		return true, false, ""
	case "push":
		return w.sendPush(ctx, d.Recipient, d.Payload)
	case "slack":
		if d.ProjectID == nil {
			return false, false, "no project for slack delivery"
		}
		return w.sendSlack(ctx, *d.ProjectID, d.Recipient, text, link)
	case "discord":
		if d.ProjectID == nil {
			return false, false, "no project for discord delivery"
		}
		return w.sendDiscord(ctx, *d.ProjectID, d.Recipient, text, link)
	default:
		return false, false, "unsupported channel " + d.Channel
	}
}

func stringField(m map[string]any, k string) string {
	if v, ok := m[k].(string); ok {
		return v
	}
	return ""
}

func (w *Worker) sendPush(ctx context.Context, recipient string, rawPayload []byte) (bool, bool, string) {
	subID, err := strconv.Atoi(strings.TrimSpace(recipient))
	if err != nil || subID <= 0 {
		return false, false, "invalid push subscription id"
	}
	sub, err := w.st.PushSubscriptionByID(ctx, subID)
	if err != nil {
		return false, false, "push subscription not found"
	}
	if strings.TrimSpace(w.cfg.VAPIDPublicKey) == "" || strings.TrimSpace(w.cfg.VAPIDPrivateKey) == "" {
		return false, false, "push not configured"
	}
	storedVapid := fmt.Sprint(sub["vapidPublicKey"])
	if storedVapid != "" && storedVapid != w.cfg.VAPIDPublicKey {
		return false, false, "push subscription made with other VAPID keys"
	}
	var payload map[string]any
	var pushBody []byte
	if json.Unmarshal(rawPayload, &payload) == nil {
		body := map[string]any{
			"title": payload["subject"],
			"body":  payload["text"],
			"url":   payload["url"],
			"type":  payload["type"],
		}
		pushBody, _ = json.Marshal(body)
	} else {
		pushBody = rawPayload
	}
	if len(pushBody) > pushMaxPlaintextBytes {
		pushBody = pushBody[:pushMaxPlaintextBytes]
	}
	endpoint := fmt.Sprint(sub["endpoint"])
	p256dh := fmt.Sprint(sub["p256dh"])
	auth := fmt.Sprint(sub["auth"])
	encrypted, err := encryptPushPayload(pushBody, p256dh, auth)
	if err != nil {
		return false, false, err.Error()
	}
	authHeader, err := vapidAuthorization(endpoint, w.cfg.VAPIDPublicKey, w.cfg.VAPIDPrivateKey, w.cfg.WebPushSubject)
	if err != nil {
		return false, false, err.Error()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(encrypted))
	if err != nil {
		return false, false, err.Error()
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("TTL", "86400")
	req.Header.Set("Urgency", "normal")
	req.Header.Set("Authorization", authHeader)
	res, err := w.http.Do(req)
	if err != nil {
		return false, true, err.Error()
	}
	defer res.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(res.Body, 1024))
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		return true, false, ""
	}
	if res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusGone {
		_ = w.st.DeletePushSubscriptionByIDGlobal(ctx, subID)
		return false, false, fmt.Sprintf("push HTTP %d", res.StatusCode)
	}
	retryable := res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500
	return false, retryable, fmt.Sprintf("push HTTP %d: %s", res.StatusCode, truncate(strings.TrimSpace(string(respBody)), 200))
}

// ---------------- issue reminders ----------------

func (w *Worker) processReminders(ctx context.Context) {
	candidates, err := w.st.IssueReminderCandidates(ctx, 100)
	if err != nil {
		w.log.Warn("issue reminders", "err", err)
		return
	}
	for _, c := range candidates {
		claimed, err := w.st.ClaimIssueReminder(ctx, c.IssueID, c.UserID, "due")
		if err != nil || !claimed {
			continue
		}
		pid, iid := c.ProjectID, c.IssueID
		if _, err := w.st.CreateSystemNotification(ctx, c.UserID, &pid, &iid, "issue.due_soon", c.IssueKey+" is due"); err != nil {
			w.log.Warn("create reminder notification", "issue", c.IssueID, "err", err)
		}
	}
}

// ---------------- import jobs ----------------

func (w *Worker) processImports(ctx context.Context) {
	if n, err := w.st.ReapStaleImportJobs(ctx, maxImportAttempts); err != nil {
		w.log.Warn("reap import jobs", "err", err)
	} else if n > 0 {
		w.log.Warn("failed stale import jobs", "count", n)
	}
	jobs, err := w.st.ClaimDueImportJobs(ctx, 1, 5*time.Minute, []string{"plane", "linear", "trello"})
	if err != nil {
		w.log.Warn("claim import jobs", "err", err)
		return
	}
	for _, job := range jobs {
		w.processImportJob(ctx, job)
	}
}

func (w *Worker) processImportJob(ctx context.Context, job store.ImportJobClaim) {
	var cfg map[string]any
	_ = json.Unmarshal(job.Config, &cfg)
	credJSON := job.CredentialCipher
	if w.cipher != nil {
		plain, err := w.cipher.Decrypt(credJSON)
		if err != nil {
			_ = w.st.FailImportJob(ctx, job.ID, "cannot decrypt import credential")
			return
		}
		credJSON = plain
	}
	var cred map[string]any
	if err := json.Unmarshal([]byte(credJSON), &cred); err != nil || len(cred) == 0 {
		_ = w.st.FailImportJob(ctx, job.ID, "missing or invalid import credential")
		return
	}
	project, err := w.st.ProjectByID(ctx, job.ProjectID)
	if err != nil {
		_ = w.st.FailImportJob(ctx, job.ID, "project not found")
		return
	}
	columns, err := w.st.Columns(ctx, project.ID)
	if err != nil || len(columns) == 0 {
		_ = w.st.FailImportJob(ctx, job.ID, "project has no workflow columns")
		return
	}
	var issues []imports.IssueData
	var sourceName, sourceURL string
	switch job.Source {
	case "plane":
		baseURL := stringField(cred, "baseUrl")
		slug := stringField(cred, "workspaceSlug")
		apiKey := stringField(cred, "apiKey")
		projectID := stringField(cfg, "planeProjectId")
		if projectID == "" {
			_ = w.st.FailImportJob(ctx, job.ID, "import job has no source project configured")
			return
		}
		sourceName = firstNonEmptyStr(stringField(cfg, "planeProjectKey"), projectID)
		issues, err = imports.PlaneFetchIssues(ctx, baseURL, slug, apiKey, projectID)
	case "linear":
		apiKey := stringField(cred, "apiKey")
		teamID := stringField(cfg, "teamId")
		projectFilter := firstNonEmptyStr(stringField(cfg, "projectFilter"), "none")
		projectID := stringField(cfg, "projectId")
		sourceName = firstNonEmptyStr(stringField(cfg, "teamKey"), teamID)
		issues, err = imports.LinearFetchIssues(ctx, apiKey, teamID, projectFilter, projectID)
	case "trello":
		apiKey := stringField(cred, "apiKey")
		token := stringField(cred, "token")
		if token == "" {
			token = stringField(cred, "apiToken")
		}
		boardID := stringField(cfg, "boardId")
		sourceName = boardID
		issues, err = imports.TrelloFetchIssues(ctx, apiKey, token, boardID)
	default:
		_ = w.st.FailImportJob(ctx, job.ID, "unsupported import source "+job.Source)
		return
	}
	if err != nil {
		_ = w.st.AppendImportLog(ctx, job.ID, "error", err.Error(), 1)
		if isPermanentImportError(err) || job.Attempts >= maxImportAttempts {
			_ = w.st.FailImportJob(ctx, job.ID, err.Error())
		} else {
			_ = w.st.RetryImportJobLater(ctx, job.ID, time.Duration(job.Attempts)*30*time.Second, err.Error())
		}
		return
	}
	if sourceName != "" {
		_ = w.st.SaveImportJobSourceProject(ctx, job.ID, sourceName, sourceURL)
	}
	actorID := ""
	if job.CreatedByUserID != nil {
		actorID = *job.CreatedByUserID
	}
	created := 0
	skipped := 0
	for _, item := range issues {
		if strings.TrimSpace(item.Title) == "" {
			skipped++
			continue
		}
		if existing, err := w.st.ImportRecordLocalID(ctx, job.ID, "issue", item.SourceID); err == nil && existing != nil {
			skipped++
			continue
		}
		columnID := chooseImportColumn(columns, item.State)
		issue := &store.Issue{
			ProjectID:   project.ID,
			Title:       item.Title,
			Description: item.Description,
			Priority:    normalizePriority(item.Priority, columns, item.State),
			DueDate:     item.DueDate,
		}
		if err := w.st.CreateIssue(ctx, issue, columnID, actorID); err != nil {
			_ = w.st.AppendImportLog(ctx, job.ID, "warn", "Could not import "+item.Title+": "+err.Error(), 1)
			skipped++
			continue
		}
		_ = w.st.ImportRecordUpsert(ctx, job.ID, "issue", item.SourceID, &issue.ID, "issue")
		created++
	}
	_ = w.st.AppendImportLog(ctx, job.ID, "info", fmt.Sprintf("Imported %d issues (%d skipped)", created, skipped), 1)
	_ = w.st.SaveImportJobCursor(ctx, job.ID, map[string]any{"issues": len(issues)}, "done", true)
	_ = w.st.CompleteImportJob(ctx, job.ID)
}

func isPermanentImportError(err error) bool {
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "blocked url") || strings.Contains(msg, "required") || strings.Contains(msg, "not configured") {
		return true
	}
	for _, code := range []string{"http 400", "http 401", "http 403", "http 404", "http 422"} {
		if strings.Contains(msg, code) {
			return true
		}
	}
	return false
}

func chooseImportColumn(columns []store.ProjectColumn, state string) int {
	lower := strings.ToLower(strings.TrimSpace(state))
	if lower != "" {
		for _, c := range columns {
			if strings.ToLower(c.Name) == lower || strings.ToLower(c.StateType) == lower {
				return c.ID
			}
		}
		switch {
		case strings.Contains(lower, "done") || strings.Contains(lower, "complete") || strings.Contains(lower, "closed"):
			for _, c := range columns {
				if c.StateType == "completed" {
					return c.ID
				}
			}
		case strings.Contains(lower, "progress") || strings.Contains(lower, "doing") || strings.Contains(lower, "review"):
			for _, c := range columns {
				if c.StateType == "started" {
					return c.ID
				}
			}
		}
	}
	for _, c := range columns {
		if c.StateType == "unstarted" || c.StateType == "backlog" {
			return c.ID
		}
	}
	return columns[0].ID
}

func normalizePriority(priority string, columns []store.ProjectColumn, state string) *string {
	p := strings.ToLower(strings.TrimSpace(priority))
	switch p {
	case "urgent", "high", "medium", "low":
		return &p
	case "none", "":
		return nil
	}
	// Linear numeric priorities are already mapped; clamp unknown to nil.
	if strings.Contains(strings.ToLower(state), "cancel") {
		return nil
	}
	return nil
}

func firstNonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// ---------------- schedules ----------------

func parseCronWithTimezone(expr, timezone string) (cron.Schedule, error) {
	parser := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Descriptor)
	spec := strings.TrimSpace(expr)
	if spec == "" {
		return nil, errors.New("empty cron expression")
	}
	tz := strings.TrimSpace(timezone)
	if tz != "" && tz != "UTC" && !strings.HasPrefix(spec, "CRON_TZ=") && !strings.HasPrefix(spec, "TZ=") {
		if _, err := time.LoadLocation(tz); err != nil {
			return nil, fmt.Errorf("invalid timezone %q", tz)
		}
		spec = "CRON_TZ=" + tz + " " + spec
	}
	return parser.Parse(spec)
}

func (w *Worker) fireSchedules(ctx context.Context) {
	// Cron schedules are claimed with a lease; status schedules are queued by
	// the database trigger when an issue enters their column.
	due, err := w.st.ClaimDueCronSchedules(ctx, 20, 2*time.Minute)
	if err != nil {
		w.log.Warn("claim schedules", "err", err)
		return
	}
	for _, sc := range due {
		if sc.Cron == nil || strings.TrimSpace(*sc.Cron) == "" {
			_ = w.st.PauseInvalidSchedule(ctx, sc.ID, "cron expression is missing")
			continue
		}
		schedule, err := parseCronWithTimezone(*sc.Cron, sc.Timezone)
		if err != nil {
			w.log.Warn("parse cron", "cron", *sc.Cron, "timezone", sc.Timezone, "err", err)
			_ = w.st.PauseInvalidSchedule(ctx, sc.ID, err.Error())
			continue
		}
		now := time.Now()
		next := schedule.Next(now)
		if next.IsZero() {
			_ = w.st.PauseInvalidSchedule(ctx, sc.ID, "cron expression has no next run")
			continue
		}
		scheduledFor := now
		if sc.NextRunAt != nil {
			scheduledFor = *sc.NextRunAt
		}
		if err := w.st.EnqueueCronScheduleRun(ctx, &sc, next, scheduledFor); err != nil {
			w.log.Warn("enqueue scheduled run", "schedule", sc.ID, "err", err)
			_ = w.st.ReleaseScheduleLease(ctx, sc.ID)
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

// ensure net/url remains referenced by helper code paths.
var _ = url.Parse
var _ = net.JoinHostPort
