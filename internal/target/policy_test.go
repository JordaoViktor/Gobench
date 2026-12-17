package target

import (
	"context"
	"net"
	"net/netip"
	"testing"
	"time"
)

type fakeResolver struct {
	addrs map[string][]netip.Addr
	err   error
}

func (f fakeResolver) LookupNetIP(_ context.Context, _, host string) ([]netip.Addr, error) {
	if f.err != nil {
		return nil, f.err
	}
	if addrs, ok := f.addrs[host]; ok {
		return addrs, nil
	}
	return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
}

func TestParseTargetURL(t *testing.T) {
	valid := []string{
		"http://example.com",
		"https://example.com:8443/path?q=1",
		"http://127.0.0.1:8081/demo/ok",
	}
	for _, raw := range valid {
		if _, err := ParseTargetURL(raw); err != nil {
			t.Errorf("ParseTargetURL(%q) unexpected error: %v", raw, err)
		}
	}
	invalid := []string{
		"",
		" example.com",
		"ftp://example.com",
		"http://user:pass@example.com",
		"http://example.com/#frag",
		"http://example.com/#",
		"http:///path",
		"http://example.com:99999/",
		"http://example.com:abc/",
		"mailto:test@example.com",
	}
	for _, raw := range invalid {
		if _, err := ParseTargetURL(raw); err == nil {
			t.Errorf("ParseTargetURL(%q) expected error", raw)
		}
	}
}

func TestGlobalAddressPolicy(t *testing.T) {
	cases := []struct {
		addr string
		want bool
	}{
		{"8.8.8.8", true},
		{"1.1.1.1", true},
		{"2606:4700:4700::1111", true},
		{"127.0.0.1", false},
		{"10.0.0.1", false},
		{"172.16.0.1", false},
		{"192.168.1.1", false},
		{"169.254.169.254", false},
		{"100.64.0.1", false},
		{"0.0.0.0", false},
		{"224.0.0.1", false},
		{"255.255.255.255", false},
		{"192.0.2.10", false},
		{"::1", false},
		{"::", false},
		{"fe80::1", false},
		{"fc00::1", false},
		{"ff02::1", false},
		{"2001:db8::1", false},
		{"::ffff:127.0.0.1", false},
		{"::ffff:10.0.0.1", false},
		{"::ffff:169.254.169.254", false},
	}
	for _, tc := range cases {
		addr := netip.MustParseAddr(tc.addr)
		if got := IsGlobalAddress(addr); got != tc.want {
			t.Errorf("IsGlobalAddress(%s) = %v, want %v", tc.addr, got, tc.want)
		}
	}
}

func TestValidateResolvedAddressesMixed(t *testing.T) {
	p, err := NewPolicy(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := ParseTargetURL("https://example.com")
	_, err = p.ValidateResolvedAddresses(u, []netip.Addr{
		netip.MustParseAddr("93.184.216.34"),
		netip.MustParseAddr("127.0.0.1"),
	})
	if err == nil {
		t.Fatal("mixed DNS answers containing a loopback address must be rejected")
	}
	vetted, err := p.ValidateResolvedAddresses(u, []netip.Addr{
		netip.MustParseAddr("2606:4700:4700::1111"),
		netip.MustParseAddr("93.184.216.34"),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if vetted.String() != "93.184.216.34" {
		t.Fatalf("expected IPv4 vetted address, got %s", vetted)
	}
}

func TestLocalDevelopmentMode(t *testing.T) {
	p, err := NewPolicy(true, []string{"http://localhost:8081", "http://127.0.0.1:8081"})
	if err != nil {
		t.Fatal(err)
	}
	allowed, _ := ParseTargetURL("http://localhost:8081/demo/ok")
	if !p.IsLocalOriginAllowed(allowed) {
		t.Fatal("configured local origin should be allowed")
	}
	otherPort, _ := ParseTargetURL("http://localhost:8082/demo/ok")
	if p.IsLocalOriginAllowed(otherPort) {
		t.Fatal("unconfigured local origin must not be allowed")
	}
	if _, err := p.ValidateResolvedAddresses(allowed, []netip.Addr{netip.MustParseAddr("127.0.0.1")}); err != nil {
		t.Fatalf("loopback should be allowed for configured local fixture: %v", err)
	}
	// Metadata/link-local stays denied even for configured local origins.
	if _, err := p.ValidateResolvedAddresses(allowed, []netip.Addr{netip.MustParseAddr("169.254.169.254")}); err == nil {
		t.Fatal("metadata address must never be allowed")
	}
	// Private loopback is denied for origins not configured in local mode.
	if _, err := p.ValidateResolvedAddresses(otherPort, []netip.Addr{netip.MustParseAddr("127.0.0.1")}); err == nil {
		t.Fatal("unconfigured private target must be denied")
	}
}

func TestDialContextRejectsMixedDNS(t *testing.T) {
	resolver := fakeResolver{addrs: map[string][]netip.Addr{
		"example.com": {netip.MustParseAddr("93.184.216.34"), netip.MustParseAddr("10.0.0.5")},
	}}
	p, _ := NewPolicy(false, nil)
	p.WithResolver(resolver)
	u, _ := ParseTargetURL("http://example.com:80")
	dial := p.DialContext(u, time.Second)
	if _, err := dial(context.Background(), "tcp", "example.com:80"); err == nil {
		t.Fatal("expected dial-time validation to reject mixed DNS answers")
	}
}

func TestDialContextRejectsMismatchedHost(t *testing.T) {
	p, _ := NewPolicy(false, nil)
	u, _ := ParseTargetURL("http://example.com:80")
	dial := p.DialContext(u, time.Second)
	if _, err := dial(context.Background(), "tcp", "other.example:80"); err == nil {
		t.Fatal("expected dial address mismatch to be rejected")
	}
}

func TestLocalOriginValidation(t *testing.T) {
	if _, err := NewPolicy(true, []string{"http://localhost:8081/path"}); err == nil {
		t.Fatal("origin with path must be rejected")
	}
	if _, err := NewPolicy(true, []string{"ftp://localhost:8081"}); err == nil {
		t.Fatal("non-http origin must be rejected")
	}
}
