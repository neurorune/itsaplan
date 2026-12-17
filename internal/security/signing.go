package security

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
)

// SignPayload returns the upstream-compatible webhook/invocation signature:
// HMAC-SHA256 over "<timestamp>.<body>" formatted as "t=<ts>,v1=<hex>".
func SignPayload(secret string, timestampSeconds int64, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	fmt.Fprintf(mac, "%d.", timestampSeconds)
	mac.Write(body)
	return fmt.Sprintf("t=%d,v1=%s", timestampSeconds, hex.EncodeToString(mac.Sum(nil)))
}

// VerifyPayloadSignature recomputes SignPayload and compares in constant time.
// It tolerates either a single v1 signature or multiple comma-separated
// signatures, as GitHub-style webhooks sometimes send.
func VerifyPayloadSignature(secret string, timestampSeconds int64, body []byte, header string) bool {
	expected := SignPayload(secret, timestampSeconds, body)
	for _, part := range strings.Split(header, ",") {
		part = strings.TrimSpace(part)
		if strings.HasPrefix(part, "v1=") {
			if subtleCompare(expected, "t="+strconv.FormatInt(timestampSeconds, 10)+","+part) {
				return true
			}
		}
	}
	return false
}

// ParseSignatureHeader extracts the timestamp and v1 signatures.
func ParseSignatureHeader(header string) (int64, []string) {
	var ts int64 = -1
	var sigs []string
	for _, part := range strings.Split(header, ",") {
		k, v, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		switch k {
		case "t":
			if n, err := strconv.ParseInt(v, 10, 64); err == nil {
				ts = n
			}
		case "v1":
			if v != "" {
				sigs = append(sigs, v)
			}
		}
	}
	return ts, sigs
}
