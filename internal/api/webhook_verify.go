package api

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
)

// verifyWebhookSignature checks the shared secret of an incoming provider
// webhook. GitHub signs the raw body with HMAC-SHA256 in
// X-Hub-Signature-256; GitLab sends the secret as a plain X-Gitlab-Token.
// A webhook with no secret, or a request that does not prove it knows the
// secret, is refused.
func verifyWebhookSignature(r *http.Request, secret string, body []byte) error {
	if strings.TrimSpace(secret) == "" {
		return statusErr(http.StatusUnauthorized, "Webhook secret is not configured")
	}
	if tok := strings.TrimSpace(r.Header.Get("X-Gitlab-Token")); tok != "" {
		if hmac.Equal([]byte(tok), []byte(secret)) {
			return nil
		}
		return statusErr(http.StatusUnauthorized, "Invalid webhook token")
	}
	sig := strings.TrimSpace(r.Header.Get("X-Hub-Signature-256"))
	if sig == "" {
		return statusErr(http.StatusUnauthorized, "Missing webhook signature")
	}
	got, ok := strings.CutPrefix(sig, "sha256=")
	if !ok {
		return statusErr(http.StatusUnauthorized, "Unsupported webhook signature")
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	want := hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(strings.ToLower(got)), []byte(want)) {
		return statusErr(http.StatusUnauthorized, "Invalid webhook signature")
	}
	return nil
}
