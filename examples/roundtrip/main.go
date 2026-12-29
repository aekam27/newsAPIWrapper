// Command roundtrip checks the query a Go receiver would read, entirely offline.
package main

import (
	"fmt"
	"log"
	"net/url"

	news "github.com/aekam27/newsAPIWrapper"
)

func main() {
	const term = "C++ & Go"
	const start = "2026-12-29T09:30:00+05:30"
	raw, err := news.ConstructQueryURL("everything", map[string]any{
		"q": term, "from": start, "page": 2,
	})
	if err != nil {
		log.Fatal(err)
	}
	u, err := url.Parse(raw)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(u.RawQuery)
	got, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		log.Fatal(err)
	}
	for _, key := range []string{"q", "from", "page"} {
		fmt.Printf("%s = %q\n", key, got.Get(key))
	}
	if got.Get("q") != term || got.Get("from") != start || got.Get("page") != "2" {
		log.Fatal("the decoded query changed")
	}
}
