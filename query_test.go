package news_api_test

import (
	"net/url"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	news "github.com/aekam27/newsAPIWrapper"
)

func decoded(t *testing.T, endpoint string, params map[string]any) *url.URL {
	t.Helper()
	raw, err := news.ConstructQueryURL(endpoint, params)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if u.Scheme != "https" || u.Host != "newsapi.org" || u.Fragment != "" || u.User != nil {
		t.Fatalf("unexpected URL %s", u)
	}
	return u
}

func TestQueryRoundTrip(t *testing.T) {
	const start = "2026-12-29T09:30:00+05:30"
	params := map[string]any{"q": "C++ & Go", "from": start, "page": 2}
	u := decoded(t, "everything", params)
	got, err := url.ParseQuery(u.RawQuery)
	want := url.Values{"q": {"C++ & Go"}, "from": {start}, "page": {"2"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, %v; want %q", got, err, want)
	}
}

func TestEndpoints(t *testing.T) {
	for _, tc := range []struct {
		name, kind, path string
		in               map[string]any
		want             url.Values
	}{
		{"empty directory", "sources", "top-headlines/sources", nil, url.Values{}},
		{"filtered directory", "SOURCES", "top-headlines/sources",
			map[string]any{"category": []string{"Business"}, "country": "us", "language": " EN ", "q": "unused", "page": 2},
			url.Values{"country": {"us"}, "category": {"business"}, "language": {"en"}}},
		{"country only", "top-headlines", "top-headlines", map[string]any{"country": "us"}, url.Values{"country": {"us"}}},
		{"category only", "top-headlines", "top-headlines", map[string]any{"category": "sports", "sources": []string{}}, url.Values{"category": {"sports"}}},
		{"selected sources", "TOP-HEADLINES", "top-headlines",
			map[string]any{"sources": []string{"bbc-news", "cnn"}, "pageSize": 10, "page": int64(3), "sortBy": "ignored"},
			url.Values{"sources": {"bbc-news,cnn"}, "pageSize": {"10"}, "page": {"3"}}},
		{"headlines query", "top-headlines", "top-headlines",
			map[string]any{"q": " apple ", "page": int64(-1), "pageSize": int64(0)},
			url.Values{"q": {"apple"}, "page": {"1"}, "pageSize": {"100"}}},
		{"everything", "everything", "everything",
			map[string]any{"q": "東京 & café", "searchIn": "TITLE, content", "domains": []string{"a.com", "b.com"}, "excludeDomains": "c.com", "from": "2026-12-29", "to": "2026-12-29T19:30:00", "sortBy": "PublishedAt", "pageSize": 101, "language": []string{"fr"}, "country": "us", "apiKey": "ignored"},
			url.Values{"q": {"東京 & café"}, "searchIn": {"title,content"}, "domains": {"a.com,b.com"}, "excludeDomains": {"c.com"}, "from": {"2026-12-29"}, "to": {"2026-12-29T19:30:00"}, "sortBy": {"publishedAt"}, "pageSize": {"100"}, "language": {"fr"}}},
		{"domain only", "everything", "everything", map[string]any{"domains": "example.com"}, url.Values{"domains": {"example.com"}}},
		{"equal instants", "everything", "everything",
			map[string]any{"sources": "bbc-news", "from": "2026-12-29T09:30:00+05:30", "to": "2026-12-29T04:00:00Z"},
			url.Values{"sources": {"bbc-news"}, "from": {"2026-12-29T09:30:00+05:30"}, "to": {"2026-12-29T04:00:00Z"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u := decoded(t, tc.kind, tc.in)
			if u.Path != "/v2/"+tc.path || !reflect.DeepEqual(u.Query(), tc.want) || u.ForceQuery {
				t.Fatalf("got %s; want %s %q", u, tc.path, tc.want)
			}
		})
	}
}

func TestBoundaries(t *testing.T) {
	in := []string{" Title ", "Description"}
	term := strings.Repeat("界", 500)
	sources := strings.Repeat("a,", 19) + "b"
	u := decoded(t, "everything", map[string]any{"q": term, "searchIn": in, "sources": sources})
	if u.Query().Get("q") != term || u.Query().Get("sources") != sources || u.Query().Get("searchIn") != "title,description" || in[0] != " Title " {
		t.Fatal("lost or mutated boundary value")
	}
}

func TestInvalidQueries(t *testing.T) {
	for _, tc := range []struct {
		kind   string
		params map[string]any
	}{
		{"unknown", nil}, {"everything", nil}, {"top-headlines", nil},
		{"top-headlines", map[string]any{"sources": "a", "country": "us"}},
		{"top-headlines", map[string]any{"sources": "a", "category": "science"}},
		{"sources", map[string]any{"country": "us,de"}},
		{"sources", map[string]any{"category": "unknown"}},
		{"sources", map[string]any{"language": 123}},
		{"everything", map[string]any{"q": "  "}},
		{"everything", map[string]any{"q": strings.Repeat("界", 501)}},
		{"everything", map[string]any{"q": "x", "domains": "one,,two"}},
		{"everything", map[string]any{"sources": strings.Repeat("a,", 20) + "b"}},
		{"everything", map[string]any{"q": "x", "from": "2026-02-29"}},
		{"everything", map[string]any{"q": "x", "to": "yesterday"}},
		{"everything", map[string]any{"q": "x", "from": "2026-12-28T05:00:00Z", "to": "2026-12-28T09:30:00+05:30"}},
		{"everything", map[string]any{"q": "x", "sortBy": "typo"}},
		{"everything", map[string]any{"q": "x", "searchIn": []string{"typo"}}},
		{"everything", map[string]any{"q": "x", "page": 2.0}},
	} {
		if u, err := news.ConstructQueryURL(tc.kind, tc.params); u != "" || err == nil {
			t.Errorf("accepted %s %v", tc.kind, tc.params)
		}
	}
}

func FuzzQueryRoundTrip(f *testing.F) {
	for _, s := range []string{"C++ & Go", "%2B+", "café 東京", "a&apiKey=ignored#foo", "x;? y", "\xff", " "} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		want := strings.TrimSpace(s)
		if want == "" || !utf8.ValidString(want) || utf8.RuneCountInString(want) > 500 {
			if _, err := news.ConstructQueryURL("everything", map[string]any{"q": s}); err == nil {
				t.Fatal("invalid input accepted")
			}
			return
		}
		u := decoded(t, "everything", map[string]any{"q": s})
		got, err := url.ParseQuery(u.RawQuery)
		if err != nil || len(got) != 1 || len(got["q"]) != 1 || got.Get("q") != want {
			t.Fatalf("got %q, %v; want %q", got, err, want)
		}
	})
}
