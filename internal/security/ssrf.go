package security

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"time"
)

// ErrURLNotAllowed is returned when a URL fails SSRF validation. Callers use it
// to distinguish a permanent policy failure from a transient network error.
var ErrURLNotAllowed = errors.New("url not allowed")

// ErrPrivateAddress is returned when a URL resolves to a private or local
// address. It wraps ErrURLNotAllowed.
var ErrPrivateAddress = fmt.Errorf("%w: private or local address", ErrURLNotAllowed)

// OutboundOptions controls SSRF validation for user-supplied URLs.
type OutboundOptions struct {
	// PublicOnly rejects documentation, benchmarking, carrier-grade NAT and
	// other non-public ranges in addition to the usual private ranges.
	PublicOnly bool
	// RequireHTTPS rejects plain http URLs even when AllowHTTP is set.
	RequireHTTPS bool
	// AllowedHosts names exact hostnames an operator trusts even when they
	// resolve privately (for example a self-hosted git server).
	AllowedHosts []string
	// AllowHTTP permits http. Secure callers should leave this false unless
	// they explicitly support local/plain-http development targets.
	AllowHTTP bool
}

func hostAllowed(host string, allowed []string) bool {
	host = normalizeHost(host)
	for _, entry := range allowed {
		if normalizeHost(entry) == host {
			return true
		}
	}
	return false
}

func normalizeHost(host string) string {
	host = strings.TrimSpace(strings.ToLower(host))
	host = strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	host = strings.TrimSuffix(host, ".")
	return host
}

func hostAllowedFromEnv(host string) bool {
	raw := strings.TrimSpace(getenvForSecurity("SSRF_ALLOWED_HOSTS"))
	if raw == "" {
		return false
	}
	return hostAllowed(host, strings.Split(raw, ","))
}

func getenvForSecurity(key string) string {
	return strings.TrimSpace(os.Getenv(key))
}

// IsPrivateIP reports whether ip is in a loopback, private, link-local,
// multicast, unspecified or otherwise non-routable range.
func IsPrivateIP(ip net.IP) bool {
	addr, ok := netip.AddrFromSlice(ip)
	if !ok {
		return true
	}
	return isPrivateAddr(addr.Unmap())
}

func embeddedIPv4(addr netip.Addr) (netip.Addr, bool) {
	if !addr.Is6() {
		return netip.Addr{}, false
	}
	b := addr.As16()
	// IPv4-compatible (::a.b.c.d) and IPv4-mapped (::ffff:a.b.c.d) forms.
	allZero := true
	for i := 0; i < 10; i++ {
		if b[i] != 0 {
			allZero = false
			break
		}
	}
	if allZero && b[10] == 0 && b[11] == 0 {
		return netip.AddrFrom4([4]byte{b[12], b[13], b[14], b[15]}), true
	}
	if allZero && b[10] == 0xff && b[11] == 0xff {
		return netip.AddrFrom4([4]byte{b[12], b[13], b[14], b[15]}), true
	}
	// NAT64 well-known prefix 64:ff9b::/96 carries an IPv4 address.
	if b[0] == 0x00 && b[1] == 0x64 && b[2] == 0xff && b[3] == 0x9b {
		zero := true
		for i := 4; i < 12; i++ {
			if b[i] != 0 {
				zero = false
				break
			}
		}
		if zero {
			return netip.AddrFrom4([4]byte{b[12], b[13], b[14], b[15]}), true
		}
	}
	return netip.Addr{}, false
}

func isPrivateAddr(addr netip.Addr) bool {
	if !addr.IsValid() {
		return true
	}
	addr = addr.Unmap()
	if v4, ok := embeddedIPv4(addr); ok {
		return isPrivateAddr(v4)
	}
	if addr.IsLoopback() || addr.IsPrivate() || addr.IsUnspecified() ||
		addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() ||
		addr.IsMulticast() || addr.IsInterfaceLocalMulticast() {
		return true
	}
	if addr.Is4() {
		b := addr.As4()
		switch {
		case b[0] == 0: // 0.0.0.0/8 "this network"
			return true
		case b[0] == 100 && b[1] >= 64 && b[1] <= 127: // CGNAT 100.64/10
			return true
		case b[0] == 192 && b[1] == 0 && b[2] == 0: // 192.0.0.0/24 protocol assignments
			return true
		case b[0] == 192 && b[1] == 0 && b[2] == 2: // TEST-NET-1
			return true
		case b[0] == 192 && b[1] == 88 && b[2] == 99: // deprecated 6to4 relay
			return true
		case b[0] == 198 && b[1] >= 18 && b[1] <= 19: // benchmarking 198.18/15
			return true
		case b[0] == 198 && b[1] == 51 && b[2] == 100: // TEST-NET-2
			return true
		case b[0] == 203 && b[1] == 0 && b[2] == 113: // TEST-NET-3
			return true
		case b[0] >= 240: // reserved / broadcast
			return true
		}
	}
	return false
}

func isPublicAddr(addr netip.Addr) bool {
	addr = addr.Unmap()
	if v4, ok := embeddedIPv4(addr); ok {
		return isPublicAddr(v4)
	}
	if isPrivateAddr(addr) {
		return false
	}
	if !addr.IsGlobalUnicast() {
		return false
	}
	if addr.Is6() {
		s := addr.String()
		if strings.HasPrefix(s, "2001:db8:") || strings.HasPrefix(s, "2001:10:") ||
			strings.HasPrefix(s, "2001:20:") || strings.HasPrefix(s, "2002:") ||
			strings.HasPrefix(s, "3fff:") || strings.HasPrefix(s, "64:ff9b:") {
			return false
		}
	}
	return true
}

func isLocalHostname(host string) bool {
	host = normalizeHost(host)
	return host == "localhost" || strings.HasSuffix(host, ".local") ||
		host == "localhost.localdomain" || strings.HasSuffix(host, ".localhost")
}

// ValidateOutboundURL parses raw and checks its scheme, host and every resolved
// address against the SSRF policy. It returns the parsed URL and the resolved
// addresses (the first of which callers may pin the dial to).
func ValidateOutboundURL(ctx context.Context, raw string, opts OutboundOptions) (*url.URL, []net.IP, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Hostname() == "" || u.Opaque != "" {
		return nil, nil, fmt.Errorf("%w: url must be valid", ErrURLNotAllowed)
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
	case "http":
		if opts.RequireHTTPS || !opts.AllowHTTP {
			return nil, nil, fmt.Errorf("%w: url must use https", ErrURLNotAllowed)
		}
	default:
		return nil, nil, fmt.Errorf("%w: url must use http or https", ErrURLNotAllowed)
	}
	if opts.PublicOnly && (u.User != nil) {
		return nil, nil, fmt.Errorf("%w: url must not include credentials", ErrURLNotAllowed)
	}
	if strings.ContainsAny(u.Host, "\x00\r\n\t ") || strings.Contains(u.Hostname(), "%") {
		return nil, nil, fmt.Errorf("%w: url host is invalid", ErrURLNotAllowed)
	}
	host := normalizeHost(u.Hostname())
	if host == "" {
		return nil, nil, fmt.Errorf("%w: url host is invalid", ErrURLNotAllowed)
	}
	allowed := hostAllowed(host, opts.AllowedHosts) || hostAllowedFromEnv(host)

	if ip, err := netip.ParseAddr(host); err == nil {
		ip = ip.Unmap()
		if (opts.PublicOnly && !isPublicAddr(ip)) || (!opts.PublicOnly && isPrivateAddr(ip)) {
			if !allowed {
				return nil, nil, ErrPrivateAddress
			}
		}
		return u, []net.IP{net.IP(ip.AsSlice())}, nil
	}
	if isLocalHostname(host) && !allowed {
		return nil, nil, ErrPrivateAddress
	}
	lookupCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	addrs, err := net.DefaultResolver.LookupIPAddr(lookupCtx, host)
	if err != nil || len(addrs) == 0 {
		return nil, nil, fmt.Errorf("%w: url host could not be resolved", ErrURLNotAllowed)
	}
	ips := make([]net.IP, 0, len(addrs))
	for _, a := range addrs {
		ips = append(ips, a.IP)
		addr, ok := netip.AddrFromSlice(a.IP)
		if !ok {
			if !allowed {
				return nil, nil, ErrPrivateAddress
			}
			continue
		}
		addr = addr.Unmap()
		if opts.PublicOnly {
			if !isPublicAddr(addr) && !allowed {
				return nil, nil, ErrPrivateAddress
			}
		} else if isPrivateAddr(addr) && !allowed {
			return nil, nil, ErrPrivateAddress
		}
	}
	return u, ips, nil
}

// NewSafeDialer validates every connection's destination and pins the dial to
// the address that was checked, preventing DNS-rebinding between check and use.
func NewSafeDialer(allowedHosts []string, publicOnly bool) func(ctx context.Context, network, addr string) (net.Conn, error) {
	allowed := append([]string(nil), allowedHosts...)
	return func(ctx context.Context, network, rawAddr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(rawAddr)
		if err != nil {
			return nil, err
		}
		host = normalizeHost(host)
		// Build a temporary URL so the same policy applies to dials.
		scheme := "https"
		_, ips, err := ValidateOutboundURL(ctx, scheme+"://"+net.JoinHostPort(host, port), OutboundOptions{
			PublicOnly: publicOnly, AllowedHosts: allowed, AllowHTTP: true,
		})
		if err != nil {
			return nil, err
		}
		d := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
		var lastErr error
		for _, ip := range ips {
			conn, err := d.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
			if err == nil {
				return conn, nil
			}
			lastErr = err
		}
		if lastErr == nil {
			lastErr = fmt.Errorf("no addresses for %s", host)
		}
		return nil, lastErr
	}
}

// SafeDialContext is the default dialer reading SSRF_ALLOWED_HOSTS from env.
func SafeDialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	return NewSafeDialer(nil, false)(ctx, network, addr)
}

// HostAllowed checks an exact hostname against an explicit allowlist.
func HostAllowed(host string, allowed []string) bool { return hostAllowed(host, allowed) }

// RevalidateRedirect checks a redirect target against the same SSRF policy as
// the original request. It rejects more than five hops.
func RevalidateRedirect(ctx context.Context, req *http.Request, via []*http.Request, opts OutboundOptions) error {
	if len(via) >= 5 {
		return fmt.Errorf("%w: too many redirects", ErrURLNotAllowed)
	}
	_, _, err := ValidateOutboundURL(ctx, req.URL.String(), opts)
	return err
}

// RedirectPolicy returns an http.Client CheckRedirect function that applies
// RevalidateRedirect to every hop.
func RedirectPolicy(opts OutboundOptions) func(req *http.Request, via []*http.Request) error {
	return func(req *http.Request, via []*http.Request) error {
		ctx := req.Context()
		if ctx == nil {
			ctx = context.Background()
		}
		return RevalidateRedirect(ctx, req, via, opts)
	}
}
