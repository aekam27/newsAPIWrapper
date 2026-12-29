package news_api

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	everything = "/v2/everything"
	headlines  = "/v2/top-headlines"
	sources    = "/v2/top-headlines/sources"
)

var (
	allowedSortBys    = []string{"publishedAt", "popularity", "relevancy"}
	allowedLanguage   = []string{"ar", "de", "en", "es", "fr", "he", "it", "nl", "no", "pt", "ru", "sv", "ud", "zh"}
	allowedCountries  = []string{"ae", "ar", "at", "au", "be", "bg", "br", "ca", "ch", "cn", "co", "cu", "cz", "de", "eg", "fr", "gb", "gr", "hk", "hu", "id", "ie", "il", "in", "it", "jp", "kr", "lt", "lv", "ma", "mx", "my", "ng", "nl", "no", "nz", "ph", "pl", "pt", "ro", "rs", "ru", "sa", "se", "sg", "si", "sk", "th", "tr", "tw", "ua", "us", "ve", "za"}
	allowedCategories = []string{"business", "entertainment", "general", "health", "science", "sports", "technology"}
	allowedSearchIn   = []string{"title", "description", "content"}
)

// ConstructQueryURL builds an everything, top-headlines or sources URL.
// Pass unescaped values. Fields outside the chosen endpoint are ignored.
// No credentials are included.
func ConstructQueryURL(queryType string, params map[string]any) (string, error) {
	var path string
	var filters []string
	switch strings.ToLower(strings.TrimSpace(queryType)) {
	case "everything":
		path = everything
		filters = []string{"q", "searchIn", "sources", "domains", "excludeDomains", "from", "to", "language", "sortBy", "pageSize", "page"}
	case "top-headlines":
		path = headlines
		filters = []string{"q", "sources", "country", "category", "pageSize", "page"}
	case "sources":
		path = sources
		filters = []string{"country", "category", "language"}
	default:
		return "", errors.New("invalid query type")
	}

	values := url.Values{}
	for _, key := range filters {
		raw, ok := params[key]
		if !ok {
			continue
		}
		value, err := queryValue(key, raw)
		if err != nil {
			return "", fmt.Errorf("%s: %w", key, err)
		}
		if value != "" {
			values.Set(key, value)
		}
	}
	if path == everything {
		if !values.Has("q") && !values.Has("sources") && !values.Has("domains") {
			return "", errors.New("everything requires q, sources or domains")
		}
		if values.Has("sources") && strings.Count(values.Get("sources"), ",") >= 20 {
			return "", errors.New("everything accepts at most 20 sources")
		}
		if err := checkDates(values); err != nil {
			return "", err
		}
	}
	if path == headlines {
		local := values.Has("country") || values.Has("category")
		if local && values.Has("sources") {
			return "", errors.New("top-headlines cannot combine sources with country or category")
		}
		if !local && !values.Has("sources") && !values.Has("q") {
			return "", errors.New("top-headlines requires q, sources, country or category")
		}
	}
	u := url.URL{Scheme: "https", Host: "newsapi.org", Path: path, RawQuery: values.Encode()}
	return u.String(), nil
}

func queryValue(key string, raw any) (string, error) {
	switch key {
	case "page", "pageSize":
		var n int64
		switch v := raw.(type) {
		case int:
			n = int64(v)
		case int64:
			n = v
		default:
			return "", errors.New("expected int or int64")
		}
		// Preserve the original defaults for out-of-range values.
		if key == "pageSize" && (n < 1 || n > 100) {
			n = 100
		}
		return strconv.FormatInt(max(1, n), 10), nil
	case "q", "from", "to", "sortBy":
		v, ok := raw.(string)
		v = strings.TrimSpace(v)
		if !ok || v == "" || !utf8.ValidString(v) {
			return "", errors.New("expected a nonempty UTF-8 string")
		}
		if key == "q" && utf8.RuneCountInString(v) > 500 {
			return "", errors.New("query exceeds 500 characters")
		}
		if key == "sortBy" {
			for _, order := range allowedSortBys {
				if strings.EqualFold(order, v) {
					return order, nil
				}
			}
			return "", errors.New("unknown sort order")
		}
		return v, nil
	}
	return filterValues(key, raw)
}

// Normalize comma-separated strings and v1 string slices without mutating either.
func filterValues(key string, raw any) (string, error) {
	var joined string
	switch v := raw.(type) {
	case []string:
		if len(v) == 0 {
			return "", nil
		}
		joined = strings.Join(v, ",")
	case string:
		joined = v
	default:
		return "", errors.New("expected string or []string")
	}
	parts := strings.Split(joined, ",")
	var allowed []string
	switch key {
	case "language":
		allowed = allowedLanguage
	case "country":
		allowed = allowedCountries
	case "category":
		allowed = allowedCategories
	case "searchIn":
		allowed = allowedSearchIn
	}
	if len(parts) > 1 && allowed != nil && key != "searchIn" {
		return "", errors.New("expected a single value")
	}
	for i, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" || !utf8.ValidString(part) {
			return "", errors.New("empty or invalid value")
		}
		if allowed != nil {
			part = strings.ToLower(part)
			if !slices.Contains(allowed, part) {
				return "", errors.New("unsupported value")
			}
		}
		parts[i] = part
	}
	return strings.Join(parts, ","), nil
}

func checkDates(values url.Values) error {
	var from time.Time
	for _, key := range []string{"from", "to"} {
		if !values.Has(key) {
			continue
		}
		raw := values.Get(key)
		var parsed time.Time
		var err error
		for _, layout := range []string{time.RFC3339, time.DateOnly, "2006-01-02T15:04:05"} {
			parsed, err = time.Parse(layout, raw)
			if err == nil {
				break
			}
		}
		if err != nil {
			return fmt.Errorf("%s: expected a date or ISO 8601 timestamp", key)
		}
		if key == "from" {
			from = parsed
		} else if values.Has("from") && parsed.Before(from) {
			return errors.New("to precedes from")
		}
	}
	return nil
}
