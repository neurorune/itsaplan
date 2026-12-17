package security

import (
	"context"
	"testing"
	"time"
)

func TestSignAndVerifyPayload(t *testing.T) {
	body := []byte(`{"hello":"world"}`)
	header := SignPayload("secret", 1700000000, body)
	if header == "" {
		t.Fatal("empty signature")
	}
	if !VerifyPayloadSignature("secret", 1700000000, body, header) {
		t.Fatal("signature did not verify")
	}
	if VerifyPayloadSignature("other", 1700000000, body, header) {
		t.Fatal("signature verified with wrong secret")
	}
	if VerifyPayloadSignature("secret", 1700000001, body, header) {
		t.Fatal("signature verified with wrong timestamp")
	}
	this := time.Unix(1700000000, 0)
	if !VerifySignatureHeader("secret", header, body, this, 5*time.Minute) {
		t.Fatal("header did not verify")
	}
	if VerifySignatureHeader("secret", header, body, this.Add(10*time.Minute), 5*time.Minute) {
		t.Fatal("stale header verified")
	}
	ts, sigs := ParseSignatureHeader(header)
	if ts != 1700000000 || len(sigs) != 1 {
		t.Fatalf("parsed ts=%d sigs=%v", ts, sigs)
	}
}

func TestValidateOutboundURLBlocksPrivateHosts(t *testing.T) {
	ctx := context.Background()
	_, _, err := ValidateOutboundURL(ctx, "https://127.0.0.1/", OutboundOptions{})
	if err == nil {
		t.Fatal("loopback literal allowed")
	}
	_, _, err = ValidateOutboundURL(ctx, "http://example.com/", OutboundOptions{})
	if err == nil {
		t.Fatal("http allowed without AllowHTTP")
	}
	_, ips, err := ValidateOutboundURL(ctx, "https://8.8.8.8/", OutboundOptions{PublicOnly: true})
	if err != nil {
		t.Fatalf("public literal rejected: %v", err)
	}
	if len(ips) != 1 || ips[0].String() != "8.8.8.8" {
		t.Fatalf("ips = %v", ips)
	}
	if _, _, err := ValidateOutboundURL(ctx, "https://user:pass@8.8.8.8/", OutboundOptions{PublicOnly: true}); err == nil {
		t.Fatal("credentials URL allowed")
	}
	if _, _, err := ValidateOutboundURL(ctx, "https://127.0.0.1/", OutboundOptions{AllowedHosts: []string{"127.0.0.1"}}); err != nil {
		t.Fatalf("allowlisted host rejected: %v", err)
	}
	if IsPrivateIP(nil) != true {
		t.Fatal("nil IP should be private")
	}
	if !HostAllowed("[::1]", []string{"::1"}) {
		t.Fatal("IPv6 host allowlist mismatch")
	}
}
