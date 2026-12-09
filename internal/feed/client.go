package feed

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// userAgent is deliberately plain. Yahoo answers a bare "Mozilla/5.0" but
// rate-limits curl's agent and full browser strings first.
const userAgent = "Mozilla/5.0 (compatible; cooked)"

// ErrRateLimited is returned when a source says to slow down.
var ErrRateLimited = errors.New("rate limited")

// Client fetches from every source. Its zero value is not usable; call New.
type Client struct {
	HTTP *http.Client

	// Base URLs, so tests can point them at a fake server.
	Yahoo      string // query1.finance.yahoo.com
	YahooFeeds string // feeds.finance.yahoo.com
	Nasdaq     string // api.nasdaq.com
	DowJones   string // feeds.content.dowjones.io: MarketWatch and the WSJ
	CNBC       string // search.cnbc.com
	Fed        string // www.federalreserve.gov

	mu        sync.Mutex
	coolUntil map[string]time.Time // host -> when to try again after a 429
}

// New returns a client for the real endpoints.
func New() *Client {
	return &Client{
		HTTP:       &http.Client{Timeout: 12 * time.Second},
		Yahoo:      "https://query1.finance.yahoo.com",
		YahooFeeds: "https://feeds.finance.yahoo.com",
		Nasdaq:     "https://api.nasdaq.com",
		DowJones:   "https://feeds.content.dowjones.io",
		CNBC:       "https://search.cnbc.com",
		Fed:        "https://www.federalreserve.gov",
		coolUntil:  map[string]time.Time{},
	}
}

// StatusError is a response that was not a 200.
type StatusError struct {
	Code int
	URL  string
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("%s answered %d", Source(hostOf(e.URL)), e.Code)
}

// Unreachable is a source that could not be reached at all: no network, a
// name that would not resolve, a connection refused or timed out.
type Unreachable struct {
	Host    string
	Timeout bool
	Err     error
}

func (e *Unreachable) Error() string {
	if e.Timeout {
		return Source(e.Host) + " took too long to answer"
	}
	return "can't reach " + Source(e.Host)
}

func (e *Unreachable) Unwrap() error { return e.Err }

// Source names a host the way a person would.
func Source(host string) string {
	switch {
	case strings.HasSuffix(host, "yahoo.com"):
		return "Yahoo Finance"
	case strings.HasSuffix(host, "nasdaq.com"):
		return "Nasdaq"
	case strings.HasSuffix(host, "dowjones.io"), strings.HasSuffix(host, "marketwatch.com"):
		return "MarketWatch"
	case strings.HasSuffix(host, "cnbc.com"):
		return "CNBC"
	case strings.HasSuffix(host, "federalreserve.gov"):
		return "the Federal Reserve"
	}
	return host
}

// get fetches a URL and returns its body. A 429 cools the host down for a
// while, so a refresh loop does not hammer a source that asked it to stop.
func (c *Client) get(ctx context.Context, raw string) ([]byte, error) {
	host := hostOf(raw)
	c.mu.Lock()
	until := c.coolUntil[host]
	c.mu.Unlock()
	if time.Now().Before(until) {
		return nil, fmt.Errorf("%s: %w", Source(host), ErrRateLimited)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json, application/xml;q=0.9, */*;q=0.8")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		if ctx.Err() == context.Canceled {
			return nil, err
		}
		var ne net.Error
		return nil, &Unreachable{Host: host, Timeout: errors.As(err, &ne) && ne.Timeout(), Err: err}
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	switch {
	case resp.StatusCode == http.StatusTooManyRequests:
		c.mu.Lock()
		c.coolUntil[host] = time.Now().Add(30 * time.Second)
		c.mu.Unlock()
		return nil, fmt.Errorf("%s: %w", Source(host), ErrRateLimited)
	case resp.StatusCode != http.StatusOK:
		return nil, &StatusError{Code: resp.StatusCode, URL: raw}
	}
	return body, nil
}

func hostOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	return u.Host
}

// symbolsParam joins symbols for a query string, escaping each.
func symbolsParam(symbols []string) string {
	esc := make([]string, len(symbols))
	for i, s := range symbols {
		esc[i] = url.QueryEscape(s)
	}
	return strings.Join(esc, ",")
}
