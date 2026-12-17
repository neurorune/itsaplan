package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/neurorune/itsaplan/internal/mailer"
	"github.com/neurorune/itsaplan/internal/store"
	"github.com/neurorune/itsaplan/internal/telegram"
)

// eventKeyForType maps a notification type to the email template and the
// preference toggle it belongs to.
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

// buildNotificationPayload renders the email/telegram/push payload for one
// inbox notification.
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
		"project": n.ProjectName, "to": n.ToState, "from": n.FromState, "emoji": n.Emoji, "role": "",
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

// channelEnabled checks per-project notification preferences first, then the
// legacy notify-prefs setting, defaulting to enabled.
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
	m, ok := saved[channel+"Events"].(map[string]any)
	if !ok {
		return true
	}
	if v, ok := m[eventKey].(bool); ok {
		return v
	}
	return true
}

// processNotifications fans new inbox items out into the delivery outbox and
// drains due deliveries.
func (w *Worker) processNotifications(ctx context.Context) {
	// Fan out new inbox notifications into the delivery outbox.
	if sources, err := w.st.UnprocessedNotifications(ctx, 50); err != nil {
		w.log.Warn("notification fanout", "err", err)
	} else {
		for _, n := range sources {
			if n.IsAgent {
				// Agent identities never receive human channel messages.
				_ = w.st.MarkNotificationOutboxed(ctx, n.ID)
				continue
			}
			payload, eventKey := w.buildNotificationPayload(n)
			uid := n.UserID
			projectID := n.ProjectID
			nid := n.ID
			if n.UserEmail != "" && w.mail != nil && w.mail.Enabled() && w.channelEnabled(ctx, uid, "email", eventKey, projectID) {
				if err := w.st.EnqueueNotificationDelivery(ctx, projectID, &uid, &nid, "email", n.UserEmail, payload,
					fmt.Sprintf("notif:%d:email:%s", nid, n.UserEmail)); err != nil {
					w.log.Warn("enqueue email delivery", "notification", nid, "err", err)
				}
			}
			if acct, err := w.st.TelegramAccountFor(ctx, uid); err == nil && acct != nil && w.channelEnabled(ctx, uid, "telegram", eventKey, projectID) {
				recipient := strconv.FormatInt(acct.ChatID, 10)
				if err := w.st.EnqueueNotificationDelivery(ctx, projectID, &uid, &nid, "telegram", recipient, payload,
					fmt.Sprintf("notif:%d:telegram:%s", nid, recipient)); err != nil {
					w.log.Warn("enqueue telegram delivery", "notification", nid, "err", err)
				}
			}
			if subs, err := w.st.ListPushSubscriptions(ctx, uid); err == nil && w.channelEnabled(ctx, uid, "push", eventKey, projectID) {
				for _, sub := range subs {
					recipient := strconv.Itoa(sub.ID)
					if err := w.st.EnqueueNotificationDelivery(ctx, projectID, &uid, &nid, "push", recipient, payload,
						fmt.Sprintf("notif:%d:push:%s", nid, recipient)); err != nil {
						w.log.Warn("enqueue push delivery", "notification", nid, "err", err)
					}
				}
			}
			if projectID != nil {
				channels := w.notificationChannels(ctx, *projectID)
				if channels.SlackToken != "" && w.channelEnabled(ctx, uid, "slack", eventKey, projectID) {
					if slackUserID, err := w.st.SlackAccountFor(ctx, channels.SlackTeamID, uid); err == nil && slackUserID != "" {
						if err := w.st.EnqueueNotificationDelivery(ctx, projectID, &uid, &nid, "slack", slackUserID, payload,
							fmt.Sprintf("notif:%d:slack:%s", nid, slackUserID)); err != nil {
							w.log.Warn("enqueue slack delivery", "notification", nid, "err", err)
						}
					}
				}
				if channels.DiscordToken != "" && w.channelEnabled(ctx, uid, "discord", eventKey, projectID) {
					if acct, err := w.st.DiscordAccountFor(ctx, uid); err == nil && acct != nil && acct.DiscordID != "" {
						if err := w.st.EnqueueNotificationDelivery(ctx, projectID, &uid, &nid, "discord", acct.DiscordID, payload,
							fmt.Sprintf("notif:%d:discord:%s", nid, acct.DiscordID)); err != nil {
							w.log.Warn("enqueue discord delivery", "notification", nid, "err", err)
						}
					}
				}
			}
			if err := w.st.MarkNotificationOutboxed(ctx, n.ID); err != nil {
				w.log.Warn("mark notification outboxed", "id", n.ID, "err", err)
			}
		}
	}

	// Drain due outbox rows.
	lease := time.Duration(w.cfg.NotificationLeaseSeconds) * time.Second
	if lease <= 0 {
		lease = 2 * time.Minute
	}
	limit := w.cfg.NotificationBatchSize
	if limit <= 0 {
		limit = 20
	}
	items, err := w.st.ClaimDueNotificationDeliveries(ctx, limit, lease)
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
		if ok && d.NotificationID != nil {
			_ = w.st.MarkNotificationChannelSent(ctx, *d.NotificationID, d.Channel)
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
		res := w.mail.Deliver(mailer.Message{To: d.Recipient, Subject: subject, Text: text, HTML: html,
			IdempotencyKey: fmt.Sprintf("notif-%d", d.ID)})
		if !res.OK {
			return false, res.Retryable, res.Error
		}
		return true, false, ""
	case "telegram":
		if w.telegram == nil {
			if token := resolveTelegramToken(ctx, w.st, w.cfg); token != "" {
				w.telegram = telegram.New(token)
				if strings.TrimSpace(w.cfg.TelegramBaseURL) != "" {
					w.telegram.BaseURL = w.cfg.TelegramBaseURL
				}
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
			if errors.As(err, &apiErr) && apiErr.Code >= 400 && apiErr.Code < 500 && apiErr.Code != 429 {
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
