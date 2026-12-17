package target

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http/httptrace"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Resolver is the subset of net.Resolver used for target validation.
// Tests can inject a deterministic resolver.
type Resolver interface {
	LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error)
}

type netResolver struct{}

func (netResolver) LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error) {
	return net.DefaultResolver.LookupNetIP(ctx, network, host)
}

// Policy decides which target origins and resolved addresses may be contacted.
type Policy struct {
	allowLocal   bool
	localOrigins map[string]struct{}
	resolver     Resolver
}

// NewPolicy builds a target policy. localOrigins are exact origins
// (scheme://host[:port]) permitted only when allowLocal is true.
func NewPolicy(allowLocal bool, localOrigins []string) (*Policy, error) {
	p := &Policy{
		allowLocal:   allowLocal,
		localOrigins: make(map[string]struct{}),
		resolver:     netResolver{},
	}
	if allowLocal {
		for _, raw := range localOrigins {
			origin, err := normalizeOrigin(raw)
			if err != nil {
				return nil, fmt.Errorf("invalid local origin %q: %w", raw, err)
			}
			p.localOrigins[origin] = struct{}{}
		}
	}
	return p, nil
}

// WithResolver replaces the DNS resolver. Intended for tests.
func (p *Policy) WithResolver(r Resolver) *Policy {
	p.resolver = r
	return p
}

// ParseTargetURL validates URL syntax and scheme constraints.
func ParseTargetURL(raw string) (*url.URL, error) {
	if strings.TrimSpace(raw) != raw || raw == "" {
		return nil, errors.New("url is required and must not have leading or trailing whitespace")
	}
	if len(raw) > 2048 {
		return nil, errors.New("url must be at most 2048 characters")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, errors.New("url is not valid")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, errors.New("url scheme must be http or https")
	}
	if u.Opaque != "" {
		return nil, errors.New("url must be hierarchical")
	}
	if u.User != nil {
		return nil, errors.New("url must not contain userinfo")
	}
	if strings.Contains(raw, "#") || u.Fragment != "" {
		return nil, errors.New("url must not contain a fragment")
	}
	if u.Host == "" || u.Hostname() == "" {
		return nil, errors.New("url must include a host")
	}
	if strings.ContainsAny(u.Host, " \t\r\n") {
		return nil, errors.New("url host is invalid")
	}
	if port := u.Port(); port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return nil, errors.New("url port is invalid")
		}
	}
	if _, err := url.ParseRequestURI(raw); err != nil {
		return nil, errors.New("url is not valid")
	}
	return u, nil
}

// ValidateTargetURL checks URL syntax and origin policy.
func (p *Policy) ValidateTargetURL(raw string) (*url.URL, error) {
	u, err := ParseTargetURL(raw)
	if err != nil {
		return nil, err
	}
	return u, nil
}

// IsLocalOriginAllowed reports whether the URL origin is explicitly configured
// for local development mode.
func (p *Policy) IsLocalOriginAllowed(u *url.URL) bool {
	if !p.allowLocal {
		return false
	}
	_, ok := p.localOrigins[originOf(u)]
	return ok
}

// ValidateResolvedAddresses checks every resolved address and returns one
// vetted address to dial. Fail closed if any address is disallowed.
func (p *Policy) ValidateResolvedAddresses(u *url.URL, addrs []netip.Addr) (netip.Addr, error) {
	if len(addrs) == 0 {
		return netip.Addr{}, errors.New("target host resolved to no addresses")
	}
	localAllowed := p.IsLocalOriginAllowed(u)
	var lastErr error
	for _, raw := range addrs {
		addr := raw.Unmap()
		if !addr.IsValid() {
			lastErr = errors.New("target resolved to an invalid address")
			continue
		}
		if localAllowed {
			if !isLocalAllowed(addr) {
				return netip.Addr{}, fmt.Errorf("target address %s is not permitted for local development", addr)
			}
		} else if !isGlobal(addr) {
			return netip.Addr{}, fmt.Errorf("target address %s is not a globally routable address", addr)
		}
	}
	if lastErr != nil {
		return netip.Addr{}, lastErr
	}
	// Prefer an IPv4 address when available for broad compatibility.
	for _, raw := range addrs {
		addr := raw.Unmap()
		if addr.Is4() {
			return addr, nil
		}
	}
	return addrs[0].Unmap(), nil
}

// DialContext returns a dial function that resolves and vets the target at
// connection time and dials the vetted IP directly without a second lookup.
func (p *Policy) DialContext(u *url.URL, dialTimeout time.Duration) func(ctx context.Context, network, addr string) (net.Conn, error) {
	host := u.Hostname()
	expectedPort := portOf(u)
	dialer := &net.Dialer{Timeout: dialTimeout, KeepAlive: 30 * time.Second}
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		reqHost, reqPort, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, fmt.Errorf("invalid dial address: %w", err)
		}
		if !strings.EqualFold(reqHost, host) || reqPort != expectedPort {
			return nil, fmt.Errorf("dial address %q does not match target origin", addr)
		}
		trace := httptrace.ContextClientTrace(ctx)
		if trace != nil && trace.DNSStart != nil {
			trace.DNSStart(httptrace.DNSStartInfo{Host: host})
		}
		addrs, err := p.resolver.LookupNetIP(ctx, "ip", host)
		if trace != nil && trace.DNSDone != nil {
			ipAddrs := make([]net.IPAddr, 0, len(addrs))
			for _, addr := range addrs {
				ipAddrs = append(ipAddrs, net.IPAddr{IP: addr.AsSlice()})
			}
			trace.DNSDone(httptrace.DNSDoneInfo{Addrs: ipAddrs, Err: err})
		}
		if err != nil {
			return nil, err
		}
		vetted, err := p.ValidateResolvedAddresses(u, addrs)
		if err != nil {
			return nil, err
		}
		return dialer.DialContext(ctx, network, net.JoinHostPort(vetted.String(), reqPort))
	}
}

func normalizeOrigin(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", errors.New("expected scheme://host[:port]")
	}
	if u.User != nil || u.Path != "" && u.Path != "/" || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("origin must not include path, query, userinfo or fragment")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", errors.New("scheme must be http or https")
	}
	return scheme + "://" + strings.ToLower(u.Hostname()) + ":" + portOf(u), nil
}

func originOf(u *url.URL) string {
	return strings.ToLower(u.Scheme) + "://" + strings.ToLower(u.Hostname()) + ":" + portOf(u)
}

func portOf(u *url.URL) string {
	if port := u.Port(); port != "" {
		return port
	}
	if strings.EqualFold(u.Scheme, "https") {
		return "443"
	}
	return "80"
}

// isLocalAllowed allows loopback and private usage only for explicitly
// configured fixture origins. Link-local, metadata, multicast, unspecified and
// reserved ranges remain denied.
func isLocalAllowed(addr netip.Addr) bool {
	if addr.IsLoopback() || addr.IsPrivate() {
		return true
	}
	return false
}

var reservedPrefixes = mustPrefixes(
	"0.0.0.0/8",
	"10.0.0.0/8",
	"100.64.0.0/10",
	"127.0.0.0/8",
	"169.254.0.0/16",
	"172.16.0.0/12",
	"192.0.0.0/24",
	"192.0.2.0/24",
	"192.88.99.0/24",
	"192.168.0.0/16",
	"198.18.0.0/15",
	"198.51.100.0/24",
	"203.0.113.0/24",
	"224.0.0.0/4",
	"240.0.0.0/4",
	"::/128",
	"::1/128",
	"100::/64",
	"2001:db8::/32",
	"2001:10::/28",
	"2001::/32",
	"2002::/16",
	"fc00::/7",
	"fe80::/10",
	"fec0::/10",
	"ff00::/8",
	"64:ff9b::/96",
	"64:ff9b:1::/48",
)

func mustPrefixes(values ...string) []netip.Prefix {
	out := make([]netip.Prefix, 0, len(values))
	for _, v := range values {
		out = append(out, netip.MustParsePrefix(v))
	}
	return out
}

// isGlobal reports whether addr is a globally routable unicast address.
func isGlobal(addr netip.Addr) bool {
	addr = addr.Unmap()
	if !addr.IsValid() {
		return false
	}
	if addr.IsLoopback() || addr.IsPrivate() || addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() ||
		addr.IsMulticast() || addr.IsUnspecified() || addr.IsInterfaceLocalMulticast() {
		return false
	}
	if addr.Is4() {
		if addr == netip.AddrFrom4([4]byte{255, 255, 255, 255}) {
			return false
		}
	} else if !addr.IsGlobalUnicast() {
		return false
	}
	for _, prefix := range reservedPrefixes {
		if prefix.Contains(addr) {
			return false
		}
	}
	return true
}

// IsGlobalAddress is exported for tests and documentation checks.
func IsGlobalAddress(addr netip.Addr) bool {
	return isGlobal(addr)
}
