package worker

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/neurorune/itsaplan/internal/security"
)

// deliverWebhooks claims due deliveries with a lease, then posts each one.
func (w *Worker) deliverWebhooks(ctx context.Context) {
	lease := time.Duration(w.cfg.WebhookLeaseSeconds) * time.Second
	if lease <= 0 {
		lease = 2 * time.Minute
	}
	limit := w.cfg.WebhookBatchSize
	if limit <= 0 {
		limit = 20
	}
	items, err := w.st.ClaimDueWebhookDeliveries(ctx, limit, lease)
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
		hook, err := w.st.WebhookByID(ctx, item.WebhookID)
		if err != nil {
			_ = w.st.FinishWebhookDelivery(ctx, item.ID, item.WebhookID, false, 0, "", "webhook not found", time.Now(), true, threshold)
			continue
		}
		if !hook.IsActive {
			_ = w.st.MarkWebhookDeliverySkipped(ctx, item.ID)
			continue
		}
		secret, err := w.st.WebhookSecret(ctx, item.WebhookID)
		if err != nil {
			_ = w.st.FinishWebhookDelivery(ctx, item.ID, item.WebhookID, false, 0, "", "webhook secret unavailable", time.Now(), true, threshold)
			continue
		}
		ts := time.Now().Unix()
		signature := security.SignPayload(secret, ts, item.Payload)
		status, body, errMsg, ok, retryable := w.postWebhook(ctx, hook.URL, item.EventType, item.ID, item.EventID, signature, item.Payload)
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
	req.Header.Set(security.EventHeader, eventType)
	req.Header.Set(security.DeliveryHeader, strconv.Itoa(id))
	if eventID != "" {
		req.Header.Set(security.EventIDHeader, eventID)
	}
	req.Header.Set(security.SignatureHeader, signature)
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
	if n, err := w.st.DeleteOldNotificationDeliveries(ctx, days); err != nil {
		w.log.Warn("notification cleanup", "err", err)
	} else if n > 0 {
		w.log.Info("notification cleanup", "removed", n)
	}
}
