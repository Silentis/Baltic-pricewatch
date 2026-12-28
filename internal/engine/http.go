package engine

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

type FetchResult struct {
	URL        string
	StatusCode int
	Body       []byte
	Header     http.Header
	Err        error
	Restricted bool
	Broken     bool
}

type Client struct {
	HTTP       *http.Client
	UserAgent  string
	MaxBytes   int64
	mu         sync.Mutex
	lastByHost map[string]time.Time
	cache      map[string]FetchResult
}

func NewClient(timeout time.Duration, ua string, maxBytes int64) *Client {
	transport := &http.Transport{
		// A non-nil TLSNextProto map disables automatic HTTP/2 negotiation.
		// This is a compatibility fallback for older retailer reverse proxies.
		TLSNextProto:      map[string]func(string, *tls.Conn) http.RoundTripper{},
		ForceAttemptHTTP2: false,
	}
	return &Client{HTTP: &http.Client{Transport: transport, Timeout: timeout, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 8 {
			return fmt.Errorf("too many redirects")
		}
		return nil
	}}, UserAgent: ua, MaxBytes: maxBytes, lastByHost: map[string]time.Time{}, cache: map[string]FetchResult{}}
}

func (c *Client) Get(ctx context.Context, rawURL string, delay time.Duration, useCache bool) FetchResult {
	if useCache {
		c.mu.Lock()
		cached, ok := c.cache[rawURL]
		c.mu.Unlock()
		if ok {
			return cached
		}
	}
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return FetchResult{URL: rawURL, Err: fmt.Errorf("invalid URL")}
	}
	c.mu.Lock()
	last := c.lastByHost[u.Host]
	wait := delay - time.Since(last)
	c.mu.Unlock()
	if wait > 0 {
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return FetchResult{URL: rawURL, Err: ctx.Err()}
		case <-timer.C:
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return FetchResult{URL: rawURL, Err: err}
	}
	req.Header.Set("User-Agent", c.UserAgent)
	req.Header.Set("Accept", "text/html,application/ld+json,application/json;q=0.9,*/*;q=0.7")
	req.Header.Set("Accept-Language", "lv-LV,lt-LT,et-EE,en;q=0.8")
	resp, err := c.HTTP.Do(req)
	c.mu.Lock()
	c.lastByHost[u.Host] = time.Now()
	c.mu.Unlock()
	if err != nil {
		return FetchResult{URL: rawURL, Err: err}
	}
	defer resp.Body.Close()
	limit := c.MaxBytes
	if limit <= 0 {
		limit = 8 * 1024 * 1024
	}
	body, readErr := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if readErr != nil {
		return FetchResult{URL: rawURL, StatusCode: resp.StatusCode, Err: readErr}
	}
	if int64(len(body)) > limit {
		return FetchResult{URL: rawURL, StatusCode: resp.StatusCode, Err: fmt.Errorf("response exceeded %d byte limit", limit)}
	}
	r := FetchResult{URL: rawURL, StatusCode: resp.StatusCode, Body: body, Header: resp.Header.Clone(), Restricted: resp.StatusCode == 401 || resp.StatusCode == 403 || resp.StatusCode == 429, Broken: resp.StatusCode == 404 || resp.StatusCode >= 500}
	if useCache && resp.StatusCode >= 200 && resp.StatusCode < 300 {
		c.mu.Lock()
		c.cache[rawURL] = r
		c.mu.Unlock()
	}
	return r
}

func ClassifyHTTP(r FetchResult) string {
	if r.Err != nil {
		return "request_error"
	}
	if r.Restricted {
		return "access_restricted"
	}
	if r.Broken {
		return "broken_url"
	}
	if r.StatusCode < 200 || r.StatusCode >= 300 {
		return fmt.Sprintf("http_%d", r.StatusCode)
	}
	return "ok"
}

func Canonicalize(base, href string) string {
	href = strings.TrimSpace(href)
	if href == "" || strings.HasPrefix(href, "#") || strings.HasPrefix(strings.ToLower(href), "javascript:") || strings.HasPrefix(strings.ToLower(href), "mailto:") {
		return ""
	}
	b, err := url.Parse(base)
	if err != nil {
		return ""
	}
	r, err := url.Parse(href)
	if err != nil {
		return ""
	}
	x := b.ResolveReference(r)
	x.Fragment = ""
	if x.Scheme != "http" && x.Scheme != "https" {
		return ""
	}
	return x.String()
}
