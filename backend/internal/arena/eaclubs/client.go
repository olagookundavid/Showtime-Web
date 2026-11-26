package eaclubs

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	DefaultBaseURL = "https://proclubs.ea.com/api/fc"
	// PlatformPS5 is the identifier the community reports for current-gen
	// consoles. Verify it against real responses.
	PlatformPS5 = "common-gen5"

	MatchTypeFriendly = "friendlyMatch"
	MatchTypeLeague   = "leagueMatch"
	MatchTypePlayoff  = "playoffMatch"

	// MaxMatches is the most EA returns per call; there is no paging.
	MaxMatches = 10
)

// BlockedError means EA's edge refused the request (403) or rate limited it
// (429). It is not retried: the right response is to stop and report it.
type BlockedError struct {
	Status int
	Path   string
	Body   string
}

func (e *BlockedError) Error() string {
	return fmt.Sprintf("EA refused the request (HTTP %d) for %s", e.Status, e.Path)
}

// Client talks to the Pro Clubs feed. It is safe for concurrent use; requests
// are spaced at least MinGap apart.
type Client struct {
	BaseURL   string
	HTTP      *http.Client
	UserAgent string
	MinGap    time.Duration

	mu   sync.Mutex
	last time.Time
}

// New returns a client with a 15 second timeout, an honest user agent and a
// 1.5 second gap between requests.
func New() *Client {
	return &Client{
		BaseURL:   DefaultBaseURL,
		HTTP:      &http.Client{Timeout: 15 * time.Second},
		UserAgent: "ClubsArena-probe/0.1",
		MinGap:    1500 * time.Millisecond,
	}
}

func (c *Client) wait(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if d := time.Until(c.last.Add(c.MinGap)); d > 0 {
		select {
		case <-time.After(d):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	c.last = time.Now()
	return nil
}

// Get fetches path (for example "/clubs/matches") and returns the body.
func (c *Client) Get(ctx context.Context, path string, q url.Values) ([]byte, error) {
	if err := c.wait(ctx); err != nil {
		return nil, err
	}
	u := strings.TrimRight(c.BaseURL, "/") + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	if c.UserAgent != "" {
		req.Header.Set("User-Agent", c.UserAgent)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request %s: %w", path, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	switch {
	case resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests:
		return nil, &BlockedError{Status: resp.StatusCode, Path: path, Body: snippet(body)}
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("EA %s returned HTTP %d: %s", path, resp.StatusCode, snippet(body))
	}
	return body, nil
}

// Matches returns a club's recent matches of one type: the raw body and the
// decoded list. count is capped at MaxMatches.
func (c *Client) Matches(ctx context.Context, platform, clubID, matchType string, count int) ([]byte, []Match, error) {
	switch matchType {
	case MatchTypeFriendly, MatchTypeLeague, MatchTypePlayoff:
	default:
		return nil, nil, fmt.Errorf("unknown match type %q", matchType)
	}
	if count < 1 || count > MaxMatches {
		count = MaxMatches
	}
	body, err := c.Get(ctx, "/clubs/matches", url.Values{
		"platform":       {platform},
		"clubIds":        {clubID},
		"matchType":      {matchType},
		"maxResultCount": {strconv.Itoa(count)},
	})
	if err != nil {
		return nil, nil, err
	}
	ms, err := ParseMatches(body)
	return body, ms, err
}

// ClubInfo returns the raw /clubs/info body for one or more clubs.
func (c *Client) ClubInfo(ctx context.Context, platform string, clubIDs ...string) ([]byte, error) {
	return c.Get(ctx, "/clubs/info", url.Values{
		"platform": {platform},
		"clubIds":  {strings.Join(clubIDs, ",")},
	})
}

// MemberStats returns the raw /members/stats body for a club.
func (c *Client) MemberStats(ctx context.Context, platform, clubID string) ([]byte, error) {
	return c.Get(ctx, "/members/stats", url.Values{
		"platform": {platform},
		"clubId":   {clubID},
	})
}

func snippet(b []byte) string {
	s := strings.Join(strings.Fields(string(b)), " ")
	if len(s) > 200 {
		s = s[:200] + "..."
	}
	return s
}
