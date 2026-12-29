# NewsAPI Wrapper for Go

Build [NewsAPI v2](https://newsapi.org/docs) queries, search articles, browse headlines and list publishers. The library and its tests use the Go standard library. Requires Go 1.21.6 or later.

```sh
go get github.com/aekam27/newsAPIWrapper@v1.1.0
```

## Try it offline

From the root of a checkout or the extracted [source archive](https://github.com/aekam27/newsAPIWrapper/releases/tag/v1.1.0), run the example without an account.

```sh
go run ./examples/roundtrip
```

The example prints the encoded query, then checks the values a Go receiver reads. The offset starts with `%2B` in the encoded query. A bare plus there would decode as a space.

```text
q = "C++ & Go"
from = "2026-12-29T09:30:00+05:30"
page = "2"
```

## Fetch headlines

For live requests, set `NEWSAPI_KEY` to your [NewsAPI key](https://newsapi.org/docs/authentication) in the environment of your Go process. Your NewsAPI plan determines the available data and request limits.

```go
package main

import (
    "context"
    "errors"
    "fmt"
    "log"
    "os"
    "time"

    news "github.com/aekam27/newsAPIWrapper"
)

func main() {
    client, err := news.NewClient(os.Getenv("NEWSAPI_KEY"), nil)
    if err != nil {
        log.Fatal(err)
    }
    endpoint, err := news.ConstructQueryURL("top-headlines", map[string]any{
        "country": "us", "category": "science", "pageSize": 5,
    })
    if err != nil {
        log.Fatal(err)
    }
    ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
    defer cancel()
    page, err := client.GetNewsContext(ctx, endpoint)
    if err != nil {
        var apiErr *news.APIError
        if errors.As(err, &apiErr) {
            log.Fatalf("NewsAPI returned HTTP %d (%s)", apiErr.StatusCode, apiErr.Code)
        }
        log.Fatal(err)
    }
    for _, article := range page.Articles {
        fmt.Println(article.Title, article.Url)
    }
}
```

## Choose an endpoint

Pass the original, unescaped strings to `ConstructQueryURL`. The builder encodes the query once. It ignores keys outside the selected endpoint, including `apiKey`. Check the returned error before fetching.

| Query type | Starting filters | Other filters | Client method |
| --- | --- | --- | --- |
| [everything](https://newsapi.org/docs/endpoints/everything) | At least one of `q`, `sources` or `domains` | `excludeDomains`, `searchIn`, `from`, `to`, `language`, `sortBy`, `page`, `pageSize` | `GetNewsContext` |
| [top-headlines](https://newsapi.org/docs/endpoints/top-headlines) | At least one of `q`, `country`, `category` or `sources` | `page`, `pageSize` | `GetNewsContext` |
| [sources](https://newsapi.org/docs/endpoints/sources) | None required. Pass `nil` for all publishers. | `country`, `category`, `language` | `GetSourcesContext` |

- `q` accepts up to 500 Unicode code points after trimming. For example, pass `"C++ & Go"` directly.
- `searchIn`, `sources`, `domains` and `excludeDomains` take a comma-separated string or `[]string`. Use up to 20 sources for `everything`. For headlines, choose either `sources` or a country/category filter.
- `country`, `category` and `language` accept one string or a single-element `[]string`. For example, try `news.ConstructQueryURL("sources", map[string]any{"language": "en"})`.
- `from` and `to` accept `YYYY-MM-DD`, `YYYY-MM-DDThh:mm:ss` or RFC 3339 timestamps. For range comparisons the builder treats dates as midnight and missing offsets as UTC. It preserves the supplied offset in the query.
- `sortBy` accepts `publishedAt`, `relevancy` or `popularity`. Pagination accepts `int` and `int64`. As in v1, a page below 1 becomes 1 and an explicit page size outside 1–100 becomes 100. Omitted pagination uses the service defaults.

## Upgrading from v1

The original `InitializeNewsAPI(key)`, `NewsAPIDAO`, `GetNews`, `GetSources` and response types remain available. `NewClient(key, nil)` adds context-aware requests. Pass a trusted `http.RoundTripper` in place of `nil` to supply a transport for tests. It receives the key in the `X-Api-Key` header.

- Compare decoded parameters in tests. Query order and escaping have changed. Source discovery no longer requires or sends a search term.
- Check builder errors for invalid dates, reversed ranges, conflicting headline filters, unsupported filter values or wrong types. Some of these inputs used to be silently dropped or replaced.
- Use URLs returned by the builder. The client accepts only the matching HTTPS endpoints on `newsapi.org`, rejects embedded credentials and stops at redirects. Requests time out after 15 seconds or an earlier context deadline. Responses are limited to 8 MiB.
- [Service errors](https://newsapi.org/docs/errors) and non-2xx responses expose `*news.APIError`. Transport, cancellation and decoding failures return Go errors. The client does not automatically retry requests.

## Development

```sh
go vet ./...
go build ./...
go test -race -shuffle=on -cover ./...
go test -fuzz='^FuzzQueryRoundTrip$' -fuzztime=10s .
go run ./examples/roundtrip
```

The tests use an in-memory transport. They never contact NewsAPI. The example exits unsuccessfully if the decoded query changes.
