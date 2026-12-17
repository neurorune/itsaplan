package security

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Upstream-compatible outbound webhook/invocation headers and signature version.
const (
	SignatureHeader = "X-Itsaplan-Signature"
	EventHeader     = "X-Itsaplan-Event"
	DeliveryHeader  = "X-Itsaplan-Delivery"
	EventIDHeader   = "X-Itsaplan-Event-Id"
	SignatureV1     = "v1"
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
		if strings.HasPrefix(part, SignatureV1+"=") {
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
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		switch k {
		case "t":
			if n, err := strconv.ParseInt(v, 10, 64); err == nil {
				ts = n
			}
		case SignatureV1:
			if v != "" {
				sigs = append(sigs, v)
			}
		}
	}
	return ts, sigs
}

// VerifySignatureHeader verifies a raw X-Itsaplan-Signature header, including a
// timestamp freshness check (for replay protection). Unlike
// VerifyPayloadSignature it parses the timestamp from the header itself.
func VerifySignatureHeader(secret string, header string, body []byte, now time.Time, tolerance time.Duration) bool {
	ts, sigs := ParseSignatureHeader(header)
	if ts < 0 || len(sigs) == 0 {
		return false
	}
	if tolerance > 0 {
		diff := now.Unix() - ts
		if diff < 0 {
			diff = -diff
		}
		if time.Duration(diff)*time.Second > tolerance {
			return false
		}
	}
	expected := SignPayload(secret, ts, body)
	for _, sig := range sigs {
		if subtleCompare(expected, "t="+strconv.FormatInt(ts, 10)+",v1="+sig) {
			return true
		}
	}
	return false
}
