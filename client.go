package news_api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

const maxResponseBytes = 8 << 20

// Client fetches NewsAPI responses. Create one with NewClient and reuse it.
type Client struct {
	key  string
	http *http.Client
}

// APIError describes an HTTP failure or a NewsAPI error response.
// Use errors.As to inspect the HTTP status and NewsAPI error code.
type APIError struct {
	StatusCode int
	Code       string
	Message    string
}

func (e *APIError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	if e.Code != "" {
		return e.Code
	}
	return fmt.Sprintf("newsapi: HTTP %d", e.StatusCode)
}

// InitializeNewsAPI returns a client with the original two-method interface.
func InitializeNewsAPI(apiKey string) (NewsAPIDAO, error) {
	client, err := NewClient(apiKey, nil)
	if err != nil {
		return nil, err
	}
	return client, nil
}

// NewClient uses the default HTTP transport when transport is nil.
// A custom transport will see the key and must be trusted. Requests time out
// after 15 seconds and never follow redirects.
func NewClient(apiKey string, transport http.RoundTripper) (*Client, error) {
	key := strings.TrimSpace(apiKey)
	if key == "" || strings.ContainsAny(key, "\r\n") {
		return nil, errors.New("invalid api key")
	}
	return &Client{key: key, http: &http.Client{
		Transport:     transport,
		Timeout:       15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

// GetNews fetches an everything or top-headlines page.
func (c *Client) GetNews(apiURL string) (NewsResp, error) {
	return c.GetNewsContext(context.Background(), apiURL)
}

// GetNewsContext fetches an article page with caller cancellation.
func (c *Client) GetNewsContext(ctx context.Context, apiURL string) (NewsResp, error) {
	var page NewsResp
	if err := c.get(ctx, apiURL, &page, everything, headlines); err != nil {
		return NewsResp{}, err
	}
	if page.Articles == nil {
		return NewsResp{}, errors.New("newsapi: missing articles")
	}
	return page, nil
}

// GetSources fetches the publisher directory.
func (c *Client) GetSources(apiURL string) (SourcesResp, error) {
	return c.GetSourcesContext(context.Background(), apiURL)
}

// GetSourcesContext fetches the publisher directory with caller cancellation.
func (c *Client) GetSourcesContext(ctx context.Context, apiURL string) (SourcesResp, error) {
	var directory SourcesResp
	if err := c.get(ctx, apiURL, &directory, sources); err != nil {
		return SourcesResp{}, err
	}
	if directory.Sources == nil {
		return SourcesResp{}, errors.New("newsapi: missing sources")
	}
	return directory, nil
}

// Reject arbitrary destinations before attaching the key. Do not include a
// rejected input URL in errors, as it could contain credentials.
func validEndpoint(u *url.URL, paths []string) bool {
	if u.Scheme != "https" || strings.ToLower(u.Host) != "newsapi.org" || u.User != nil || u.Fragment != "" || u.RawPath != "" {
		return false
	}
	if !slices.Contains(paths, u.Path) {
		return false
	}
	values, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return false
	}
	for k := range values {
		if strings.EqualFold(k, "apiKey") {
			return false
		}
	}
	return true
}

func (c *Client) get(ctx context.Context, raw string, dest any, paths ...string) error {
	if c == nil || c.http == nil {
		return errors.New("newsapi: uninitialized client")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil || !validEndpoint(req.URL, paths) {
		return errors.New("newsapi: invalid endpoint URL")
	}
	req.Header.Set("X-Api-Key", c.key)
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("newsapi: request failed: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return fmt.Errorf("newsapi: read response: %w", err)
	}
	if len(body) > maxResponseBytes {
		return errors.New("newsapi: response exceeds 8 MiB")
	}

	var envelope struct{ Status, Code, Message string }
	err = json.Unmarshal(body, &envelope)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || envelope.Status == "error" {
		return &APIError{
			StatusCode: resp.StatusCode,
			Code:       strings.ReplaceAll(envelope.Code, c.key, "[redacted]"),
			Message:    strings.ReplaceAll(envelope.Message, c.key, "[redacted]"),
		}
	}
	if err != nil {
		return fmt.Errorf("newsapi: invalid JSON: %w", err)
	}
	if envelope.Status != "ok" {
		return errors.New("newsapi: unexpected response status")
	}
	return json.Unmarshal(body, dest)
}
