package target

import (
	"net/http"
	"net/url"
	"time"
)

// NewClient builds a per-run HTTP client and transport. Redirects are not
// followed, environment proxies are disabled and TLS verification is kept.
func NewClient(policy *Policy, u *url.URL, concurrency int, timeout time.Duration) (*http.Client, *http.Transport) {
	transport := &http.Transport{
		Proxy:                 nil,
		DialContext:           policy.DialContext(u, timeout),
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          concurrency * 2,
		MaxIdleConnsPerHost:   concurrency,
		MaxConnsPerHost:       concurrency,
		IdleConnTimeout:       30 * time.Second,
		TLSHandshakeTimeout:   timeout,
		ResponseHeaderTimeout: timeout,
		ExpectContinueTimeout: time.Second,
		DisableCompression:    true,
	}
	client := &http.Client{
		Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	return client, transport
}
