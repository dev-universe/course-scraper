package crawler

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

type Client struct {
	http    *http.Client
	limiter *rate.Limiter
	ua      string
	mu      sync.Mutex
}

func NewClient(rps float64, burst int, userAgent string) (*Client, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}

	tr := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   10 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,

		ForceAttemptHTTP2: true,

		MaxIdleConns:        200,
		MaxIdleConnsPerHost: 50,
		MaxConnsPerHost:     50,

		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}

	return &Client{
		http: &http.Client{
			Timeout:   120 * time.Second,
			Jar:       jar,
			Transport: tr,
		},
		limiter: rate.NewLimiter(rate.Limit(rps), burst),
		ua:      userAgent,
	}, nil
}

func (c *Client) doWithRetry(req *http.Request) (*http.Response, error) {
	req.Header.Set("User-Agent", c.ua)
	req.Header.Set("Accept-Language", "ja,en;q=0.8")
	req.Header.Set("Connection", "keep-alive")

	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		resp, err := c.http.Do(req)
		if err == nil && resp.StatusCode < 400 {
			return resp, nil
		}
		if err != nil {
			lastErr = err
		} else {
			lastErr = fmt.Errorf("http %d: %s", resp.StatusCode, req.URL.String())
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
		}
		time.Sleep(time.Duration(250*(1<<attempt)) * time.Millisecond)
	}
	return nil, lastErr
}

func (c *Client) Get(ctx context.Context, rawURL string) (*http.Response, error) {
	if err := c.limiter.Wait(ctx); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, "GET", rawURL, nil)
	if err != nil {
		return nil, err
	}
	return c.doWithRetry(req)
}

func (c *Client) PostForm(ctx context.Context, rawURL string, form url.Values) (*http.Response, error) {
	if err := c.limiter.Wait(ctx); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", rawURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return c.doWithRetry(req)
}

func (c *Client) SetRate(rps float64, burst int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if rps <= 0 {
		rps = 0.1
	}
	if burst <= 0 {
		burst = 1
	}
	c.limiter.SetLimit(rate.Limit(rps))
	c.limiter.SetBurst(burst)
}

func (c *Client) GetRate() (float64, int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return float64(c.limiter.Limit()), c.limiter.Burst()
}
