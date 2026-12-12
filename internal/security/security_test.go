package security

import "testing"

func TestCipherRoundTrip(t *testing.T) {
	key := "0123456789abcdef0123456789abcdef"
	c, err := NewCipher(key)
	if err != nil {
		t.Fatalf("new cipher: %v", err)
	}
	if !c.Enabled() {
		t.Fatal("cipher should be enabled")
	}
	secret := "plan_live_abcdef"
	enc, err := c.Encrypt(secret)
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	if enc == secret {
		t.Fatal("ciphertext equals plaintext")
	}
	dec, err := c.Decrypt(enc)
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	if dec != secret {
		t.Fatalf("got %q want %q", dec, secret)
	}
}

func TestDisabledCipherIsPassthrough(t *testing.T) {
	c, err := NewCipher("")
	if err != nil {
		t.Fatalf("new cipher: %v", err)
	}
	if c.Enabled() {
		t.Fatal("cipher should be disabled")
	}
	enc, err := c.Encrypt("plain")
	if err != nil || enc != "plain" {
		t.Fatalf("passthrough encrypt: %q %v", enc, err)
	}
}

func TestNewIDIsUnique(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 1000; i++ {
		id := NewID()
		if len(id) != 36 {
			t.Fatalf("unexpected id %q", id)
		}
		if seen[id] {
			t.Fatalf("duplicate id %q", id)
		}
		seen[id] = true
	}
}
