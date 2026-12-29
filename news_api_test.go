package news_api_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	news "github.com/aekam27/newsAPIWrapper"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func response(code int, body string) *http.Response {
	return &http.Response{StatusCode: code, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}

const (
	articlesURL = "https://newsapi.org/v2/everything?q=art"
	sourcesURL  = "https://newsapi.org/v2/top-headlines/sources"
)

func newClient(t *testing.T, tr transport) *news.Client {
	t.Helper()
	c, err := news.NewClient(" demo-key ", tr)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestInitialize(t *testing.T) {
	for _, key := range []string{"", "   ", "one\r\ntwo"} {
		if c, err := news.InitializeNewsAPI(key); err == nil || c != nil {
			t.Errorf("invalid key accepted")
		}
	}
	if c, err := news.InitializeNewsAPI("example"); err != nil || c == nil {
		t.Fatalf("initialize: %v", err)
	}
	var zero news.Client
	if _, err := zero.GetNews(articlesURL); err == nil {
		t.Fatal("zero client accepted")
	}
}

func TestRequests(t *testing.T) {
	calls := 0
	var api news.NewsAPIDAO = newClient(t, func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Method != "GET" || r.Header.Get("X-Api-Key") != "demo-key" || r.Header.Get("Accept") != "application/json" || strings.Contains(r.URL.String(), "demo-key") {
			t.Fatal("unexpected request")
		}
		if deadline, ok := r.Context().Deadline(); !ok || time.Until(deadline) > 15*time.Second {
			t.Fatal("missing request timeout")
		}
		if r.URL.Path == "/v2/top-headlines/sources" {
			return response(200, `{"status":"ok","sources":[{"id":"daily","name":"Daily","language":"en"}]}`), nil
		}
		if r.URL.Query().Get("q") != "C++ & Go" || r.URL.Query().Get("page") != "2" {
			t.Fatal("query changed")
		}
		return response(200, `{"status":"ok","totalResults":25,"articles":[{"title":"A","author":null,"source":{"id":null,"name":"Daily"}}]}`), nil
	})
	for _, kind := range []string{"everything", "top-headlines"} {
		u, err := news.ConstructQueryURL(kind, map[string]any{"q": "C++ & Go", "page": 2})
		if err != nil {
			t.Fatal(err)
		}
		page, err := api.GetNews(u)
		if err != nil || page.TotalResults != 25 || len(page.Articles) != 1 || page.Articles[0].Title != "A" || page.Articles[0].Source.(map[string]any)["name"] != "Daily" {
			t.Fatalf("%s: %+v %v", kind, page, err)
		}
	}
	result, err := api.GetSources(sourcesURL)
	if err != nil || len(result.Sources) != 1 || result.Sources[0].Id != "daily" || result.Sources[0].Name != "Daily" || calls != 3 {
		t.Fatalf("%+v %v, %d requests", result, err, calls)
	}
}

func TestInvalidDestination(t *testing.T) {
	c := newClient(t, func(*http.Request) (*http.Response, error) { t.Fatal("key sent to invalid endpoint"); return nil, nil })
	for _, u := range []string{
		"://demo-key", "http://newsapi.org/v2/everything", "https://newsapi.org.invalid/v2/everything",
		"https://newsapi.org@other.invalid/v2/everything", "https://demo-key@newsapi.org/v2/everything",
		"https://newsapi.org:8080/v2/everything", "https://newsapi.org/other", "https://newsapi.org/v2%2Feverything",
		articlesURL + "#demo-key", articlesURL + "&%61piKEY=demo-key", articlesURL + ";x", sourcesURL,
	} {
		if _, err := c.GetNews(u); err == nil || strings.Contains(err.Error(), "demo-key") {
			t.Fatalf("invalid endpoint: %v", err)
		}
	}
	if _, err := c.GetSources(articlesURL); err == nil {
		t.Fatal("wrong endpoint")
	}
}

func TestAPIErrors(t *testing.T) {
	for _, tc := range []struct {
		status              int
		body, code, message string
	}{
		{401, `{"status":"error","code":"apiKeyInvalid","message":"invalid demo-key"}`, "apiKeyInvalid", "invalid [redacted]"},
		{429, `{"status":"error","code":"rateLimited","message":"try later"}`, "rateLimited", "try later"},
		{200, `{"status":"error","code":"badQuery"}`, "badQuery", "badQuery"},
		{403, `{"status":"error","code":"demo-key"}`, "[redacted]", "[redacted]"},
		{502, "<html>gateway error</html>", "", "newsapi: HTTP 502"},
		{503, `{"status":"ok","sources":[]}`, "", "newsapi: HTTP 503"},
		{302, "", "", "newsapi: HTTP 302"},
	} {
		calls := 0
		c := newClient(t, func(r *http.Request) (*http.Response, error) {
			calls++
			if r.URL.Host != "newsapi.org" {
				t.Fatal("followed redirect")
			}
			resp := response(tc.status, tc.body)
			if tc.status == 302 {
				resp.Header.Set("Location", "https://other.invalid/")
			}
			return resp, nil
		})
		_, err := c.GetSources(sourcesURL)
		var apiErr *news.APIError
		if !errors.As(err, &apiErr) || apiErr.StatusCode != tc.status || apiErr.Code != tc.code || err.Error() != tc.message || calls != 1 {
			t.Fatalf("status %d: %#v, calls %d", tc.status, err, calls)
		}
	}
}

func TestUnexpectedBody(t *testing.T) {
	for _, body := range []string{"", "null", "{}", "[]", `{"status":"pending"}`, `{"status":"ok"}`, `{"status":"ok","articles":{}}`, `{"status":"ok","articles":[]} {}`, strings.Repeat(" ", 8<<20) + `{"status":"ok","articles":[]}`} {
		c := newClient(t, func(*http.Request) (*http.Response, error) { return response(200, body), nil })
		if page, err := c.GetNews(articlesURL); err == nil || page.Articles != nil {
			t.Errorf("accepted invalid response of size %d", len(body))
		}
	}
	c := newClient(t, func(*http.Request) (*http.Response, error) {
		return response(200, `{"status":"ok","articles":[]}`), nil
	})
	if _, err := c.GetSources(sourcesURL); err == nil {
		t.Error("missing sources")
	}
	if _, err := c.GetNews(articlesURL); err != nil {
		t.Error("empty result is valid", err)
	}
}

func TestCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c := newClient(t, func(r *http.Request) (*http.Response, error) {
		cancel()
		select {
		case <-r.Context().Done():
			return nil, r.Context().Err()
		case <-time.After(time.Second):
			t.Fatal("context not forwarded")
			return nil, nil
		}
	})
	if _, err := c.GetNewsContext(ctx, articlesURL); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
}

type brokenBody struct{ closed bool }

func (*brokenBody) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }
func (b *brokenBody) Close() error           { b.closed = true; return nil }

func TestReadError(t *testing.T) {
	b := &brokenBody{}
	c := newClient(t, func(*http.Request) (*http.Response, error) { return &http.Response{StatusCode: 200, Body: b}, nil })
	if _, err := c.GetSourcesContext(context.Background(), sourcesURL); !errors.Is(err, io.ErrUnexpectedEOF) || !b.closed {
		t.Fatalf("got %v, closed %v", err, b.closed)
	}
}

// Reuse the same client concurrently, just as an HTTP service would.
func TestSharedClient(t *testing.T) {
	client := newClient(t, func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/v2/top-headlines/sources" {
			return response(200, `{"status":"ok","sources":[]}`), nil
		}
		return response(200, `{"status":"ok","articles":[]}`), nil
	})
	for i := 0; i < 8; i++ {
		t.Run("read", func(t *testing.T) {
			t.Parallel()
			if _, err := client.GetNews(articlesURL); err != nil {
				t.Fatal(err)
			}
			if _, err := client.GetSources(sourcesURL); err != nil {
				t.Fatal(err)
			}
		})
	}
}
