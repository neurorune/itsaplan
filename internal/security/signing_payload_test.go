package security_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/neurorune/itsaplan/internal/security"
)

func TestSignPayloadMatchesHMAC(t *testing.T) {
	secret := "whsec_test_secret"
	body := []byte(`{"event":"issue.created","id":42}`)
	ts := int64(1_700_000_000)

	mac := hmac.New(sha256.New, []byte(secret))
	fmt.Fprintf(mac, "%d.", ts)
	mac.Write(body)
	want := fmt.Sprintf("t=%d,v1=%s", ts, hex.EncodeToString(mac.Sum(nil)))

	got := security.SignPayload(secret, ts, body)
	if got != want {
		t.Fatalf("SignPayload = %q, want %q", got, want)
	}
	if again := security.SignPayload(secret, ts, body); again != got {
		t.Fatalf("SignPayload is not deterministic: %q != %q", again, got)
	}
	if !regexp.MustCompile(`^t=\d+,v1=[0-9a-f]{64}$`).MatchString(got) {
		t.Fatalf("unexpected signature format %q", got)
	}

	different := []string{
		security.SignPayload(secret+"x", ts, body),
		security.SignPayload(secret, ts+1, body),
		security.SignPayload(secret, ts, []byte("other body")),
	}
	for _, sig := range different {
		if sig == got {
			t.Fatalf("signature did not change for different input: %q", sig)
		}
	}
}

func TestVerifyPayloadSignature(t *testing.T) {
	secret := "whsec_test_secret"
	body := []byte("payload")
	ts := int64(1_700_000_000)
	header := security.SignPayload(secret, ts, body)

	if !security.VerifyPayloadSignature(secret, ts, body, header) {
		t.Fatal("valid signature did not verify")
	}
	if security.VerifyPayloadSignature(secret+"x", ts, body, header) {
		t.Fatal("signature verified with a different secret")
	}
	if security.VerifyPayloadSignature(secret, ts+1, body, header) {
		t.Fatal("signature verified with a different timestamp")
	}
	if security.VerifyPayloadSignature(secret, ts, []byte("other"), header) {
		t.Fatal("signature verified with a different body")
	}
	if security.VerifyPayloadSignature(secret, ts, body, "") {
		t.Fatal("empty header verified")
	}
	if security.VerifyPayloadSignature(secret, ts, body, "t=1,v1=deadbeef") {
		t.Fatal("bogus signature verified")
	}

	// GitHub-style headers can carry several v1 signatures, with whitespace.
	multi := header + ",v1=deadbeef"
	if !security.VerifyPayloadSignature(secret, ts, body, multi) {
		t.Fatalf("multi-signature header %q did not verify", multi)
	}
	spaced := strings.Replace(header, ",", " , ", 1)
	if !security.VerifyPayloadSignature(secret, ts, body, spaced) {
		t.Fatalf("spaced header %q did not verify", spaced)
	}
}

func TestParseSignatureHeader(t *testing.T) {
	tests := []struct {
		name     string
		header   string
		wantTS   int64
		wantSigs []string
	}{
		{"full", "t=1700000000,v1=abc123", 1700000000, []string{"abc123"}},
		{"multiple signatures", "t=42,v1=aaa,v1=bbb", 42, []string{"aaa", "bbb"}},
		{"spaces", " t=42 , v1=aaa ", 42, []string{"aaa"}},
		{"missing timestamp", "v1=abc", -1, []string{"abc"}},
		{"invalid timestamp", "t=nope,v1=abc", -1, []string{"abc"}},
		{"empty values", "t=,v1=", -1, nil},
		{"junk parts", "foo,bar=baz,t=7", 7, nil},
		{"empty header", "", -1, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ts, sigs := security.ParseSignatureHeader(tc.header)
			if ts != tc.wantTS {
				t.Fatalf("timestamp = %d, want %d", ts, tc.wantTS)
			}
			if !slices.Equal(sigs, tc.wantSigs) {
				t.Fatalf("signatures = %v, want %v", sigs, tc.wantSigs)
			}
		})
	}
}
