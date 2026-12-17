package security_test

import (
	"context"
	"errors"
	"net"
	"testing"

	"github.com/neurorune/itsaplan/internal/security"
)

func TestIsPrivateIP(t *testing.T) {
	tests := []struct {
		ip   string
		want bool
	}{
		// Private, loopback, link-local, multicast and reserved ranges.
		{"127.0.0.1", true},
		{"127.255.255.254", true},
		{"10.0.0.1", true},
		{"172.16.0.1", true},
		{"172.31.255.255", true},
		{"192.168.1.1", true},
		{"169.254.169.254", true},
		{"0.0.0.0", true},
		{"224.0.0.1", true},
		{"255.255.255.255", true},
		{"100.64.0.1", true},
		{"198.18.0.1", true},
		{"203.0.113.9", true},
		{"::1", true},
		{"::", true},
		{"fc00::1", true},
		{"fd12:3456::1", true},
		{"fe80::1", true},
		{"ff02::1", true},
		{"::ffff:127.0.0.1", true},
		{"::ffff:10.0.0.1", true},
		// Public addresses.
		{"8.8.8.8", false},
		{"1.1.1.1", false},
		{"93.184.216.34", false},
		{"172.32.0.1", false},
		{"2606:4700:4700::1111", false},
		{"2001:4860:4860::8888", false},
	}
	for _, tc := range tests {
		ip := net.ParseIP(tc.ip)
		if ip == nil {
			t.Fatalf("test case %q is not a valid IP", tc.ip)
		}
		if got := security.IsPrivateIP(ip); got != tc.want {
			t.Errorf("IsPrivateIP(%q) = %v, want %v", tc.ip, got, tc.want)
		}
	}

	// Invalid input is treated as unsafe.
	if !security.IsPrivateIP(nil) {
		t.Error("IsPrivateIP(nil) = false, want true")
	}
	if !security.IsPrivateIP(net.IP{1, 2, 3}) {
		t.Error("IsPrivateIP(malformed) = false, want true")
	}
}

func TestValidateOutboundURL(t *testing.T) {
	t.Setenv("SSRF_ALLOWED_HOSTS", "")

	tests := []struct {
		name    string
		raw     string
		opts    security.OutboundOptions
		wantIP  string
		wantErr bool
		private bool
	}{
		{name: "public https ip", raw: "https://8.8.8.8/resolve", wantIP: "8.8.8.8"},
		{name: "public http needs opt-in", raw: "http://8.8.8.8/", wantErr: true},
		{name: "public http allowed", raw: "http://8.8.8.8/", opts: security.OutboundOptions{AllowHTTP: true}, wantIP: "8.8.8.8"},
		{name: "https required", raw: "http://8.8.8.8/", opts: security.OutboundOptions{AllowHTTP: true, RequireHTTPS: true}, wantErr: true},
		{name: "loopback v4", raw: "https://127.0.0.1/", wantErr: true, private: true},
		{name: "loopback v4 with port", raw: "https://127.0.0.1:8443/", wantErr: true, private: true},
		{name: "private v4", raw: "https://10.1.2.3/", wantErr: true, private: true},
		{name: "metadata service", raw: "https://169.254.169.254/latest/meta-data/", wantErr: true, private: true},
		{name: "loopback v6", raw: "https://[::1]/", wantErr: true, private: true},
		{name: "mapped private v4", raw: "https://[::ffff:10.0.0.1]/", wantErr: true, private: true},
		{name: "localhost name", raw: "https://localhost/", wantErr: true, private: true},
		{name: "local suffix", raw: "https://printer.local/", wantErr: true, private: true},
		{name: "unsupported scheme", raw: "ftp://8.8.8.8/", wantErr: true},
		{name: "missing host", raw: "https:///path", wantErr: true},
		{name: "garbage", raw: "not a url", wantErr: true},
		{name: "empty", raw: "", wantErr: true},
		{name: "credentials rejected when public only", raw: "https://user:pass@8.8.8.8/", opts: security.OutboundOptions{PublicOnly: true}, wantErr: true},
		{name: "public only rejects cgnat", raw: "https://100.64.0.1/", opts: security.OutboundOptions{PublicOnly: true}, wantErr: true, private: true},
		{name: "public only rejects documentation v6", raw: "https://[2001:db8::1]/", opts: security.OutboundOptions{PublicOnly: true}, wantErr: true, private: true},
		{name: "public only allows global", raw: "https://1.1.1.1/", opts: security.OutboundOptions{PublicOnly: true}, wantIP: "1.1.1.1"},
		{name: "allowed host bypasses private check", raw: "https://127.0.0.1:8080/", opts: security.OutboundOptions{AllowedHosts: []string{"127.0.0.1"}}, wantIP: "127.0.0.1"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			u, ips, err := security.ValidateOutboundURL(context.Background(), tc.raw, tc.opts)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("ValidateOutboundURL(%q) = %v, %v, want error", tc.raw, u, ips)
				}
				if !errors.Is(err, security.ErrURLNotAllowed) {
					t.Fatalf("error = %v, want ErrURLNotAllowed", err)
				}
				if got := errors.Is(err, security.ErrPrivateAddress); got != tc.private {
					t.Fatalf("errors.Is(err, ErrPrivateAddress) = %v, want %v (err = %v)", got, tc.private, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("ValidateOutboundURL(%q): %v", tc.raw, err)
			}
			if u == nil {
				t.Fatalf("ValidateOutboundURL(%q) returned a nil URL", tc.raw)
			}
			if len(ips) == 0 {
				t.Fatalf("ValidateOutboundURL(%q) returned no addresses", tc.raw)
			}
			if tc.wantIP != "" && ips[0].String() != tc.wantIP {
				t.Fatalf("first address = %q, want %q", ips[0].String(), tc.wantIP)
			}
		})
	}
}

func TestValidateOutboundURLEnvAllowedHosts(t *testing.T) {
	t.Setenv("SSRF_ALLOWED_HOSTS", " 127.0.0.1 , example.internal ")

	_, ips, err := security.ValidateOutboundURL(context.Background(), "https://127.0.0.1:9000/", security.OutboundOptions{})
	if err != nil {
		t.Fatalf("allowed host was rejected: %v", err)
	}
	if len(ips) != 1 || ips[0].String() != "127.0.0.1" {
		t.Fatalf("addresses = %v, want [127.0.0.1]", ips)
	}
}

func TestHostAllowed(t *testing.T) {
	tests := []struct {
		host    string
		allowed []string
		want    bool
	}{
		{"example.com", []string{"example.com"}, true},
		{"Example.COM", []string{" example.com "}, true},
		{"[::1]", []string{"::1"}, true},
		{"sub.example.com", []string{"example.com"}, false},
		{"example.com", nil, false},
		{"example.com", []string{"other.com", "example.com"}, true},
	}
	for _, tc := range tests {
		if got := security.HostAllowed(tc.host, tc.allowed); got != tc.want {
			t.Errorf("HostAllowed(%q, %v) = %v, want %v", tc.host, tc.allowed, got, tc.want)
		}
	}
}

func TestDialersRejectUnsafeTargets(t *testing.T) {
	t.Setenv("SSRF_ALLOWED_HOSTS", "")
	dial := security.NewSafeDialer(nil, false)

	if _, err := dial(context.Background(), "tcp", "127.0.0.1:80"); !errors.Is(err, security.ErrPrivateAddress) {
		t.Fatalf("dial loopback error = %v, want ErrPrivateAddress", err)
	}
	if _, err := dial(context.Background(), "tcp", "10.0.0.1:80"); !errors.Is(err, security.ErrPrivateAddress) {
		t.Fatalf("dial private error = %v, want ErrPrivateAddress", err)
	}
	if _, err := dial(context.Background(), "tcp", "127.0.0.1"); err == nil {
		t.Fatal("dial with a malformed address succeeded, want error")
	}

	if _, err := security.SafeDialContext(context.Background(), "tcp", "127.0.0.1:80"); !errors.Is(err, security.ErrPrivateAddress) {
		t.Fatalf("SafeDialContext loopback error = %v, want ErrPrivateAddress", err)
	}
}
