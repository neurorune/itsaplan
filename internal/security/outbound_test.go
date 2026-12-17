package security

import (
	"context"
	"net"
	"testing"
)

func TestIsPrivateIP(t *testing.T) {
	cases := []struct {
		ip   string
		want bool
	}{
		{"127.0.0.1", true},
		{"10.0.0.5", true},
		{"192.168.1.10", true},
		{"172.16.0.1", true},
		{"169.254.169.254", true},
		{"100.64.0.1", true},
		{"::1", true},
		{"fc00::1", true},
		{"8.8.8.8", false},
		{"1.1.1.1", false},
	}
	for _, tc := range cases {
		ip := net.ParseIP(tc.ip)
		if got := IsPrivateIP(ip); got != tc.want {
			t.Errorf("IsPrivateIP(%s)=%v want %v", tc.ip, got, tc.want)
		}
	}
}

func TestValidateOutboundURLRejectsPrivateAndBadSchemes(t *testing.T) {
	ctx := context.Background()
	if _, _, err := ValidateOutboundURL(ctx, "http://127.0.0.1:8080/x", OutboundOptions{AllowHTTP: true}); err == nil {
		t.Fatal("expected loopback URL to be rejected")
	}
	if _, _, err := ValidateOutboundURL(ctx, "http://169.254.169.254/latest/meta-data", OutboundOptions{AllowHTTP: true}); err == nil {
		t.Fatal("expected metadata URL to be rejected")
	}
	if _, _, err := ValidateOutboundURL(ctx, "file:///etc/passwd", OutboundOptions{AllowHTTP: true}); err == nil {
		t.Fatal("expected file scheme to be rejected")
	}
	if _, _, err := ValidateOutboundURL(ctx, "http://example.com/x", OutboundOptions{RequireHTTPS: true}); err == nil {
		t.Fatal("expected plain http to be rejected when https required")
	}
	// An explicitly allowlisted private host is accepted.
	if _, _, err := ValidateOutboundURL(ctx, "https://127.0.0.1/x", OutboundOptions{AllowedHosts: []string{"127.0.0.1"}}); err != nil {
		t.Fatalf("allowlisted host rejected: %v", err)
	}
}

func TestSignAndVerifyPayload(t *testing.T) {
	header := SignPayload("whsec_test", 1700000000, []byte(`{"ok":true}`))
	ts, sigs := ParseSignatureHeader(header)
	if ts != 1700000000 || len(sigs) != 1 {
		t.Fatalf("unexpected parsed header: ts=%d sigs=%v", ts, sigs)
	}
	if !VerifyPayloadSignature("whsec_test", ts, []byte(`{"ok":true}`), header) {
		t.Fatal("valid signature did not verify")
	}
	if VerifyPayloadSignature("whsec_test", ts, []byte(`{"ok":false}`), header) {
		t.Fatal("tampered body verified")
	}
	if VerifyPayloadSignature("wrong", ts, []byte(`{"ok":true}`), header) {
		t.Fatal("wrong secret verified")
	}
}
