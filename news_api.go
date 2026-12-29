// Package news_api builds queries and fetches articles and sources from NewsAPI v2.
package news_api

// NewsAPIDAO is the original interface for fetching articles and sources.
type NewsAPIDAO interface {
	GetNews(apiURL string) (NewsResp, error)
	GetSources(apiURL string) (SourcesResp, error)
}

// Articles represents one article returned by NewsAPI.
type Articles struct {
	Source      interface{} `json:"source,omitempty"`
	Author      string      `json:"author,omitempty"`
	Title       string      `json:"title,omitempty"`
	Description string      `json:"description,omitempty"`
	Url         string      `json:"url,omitempty"`
	UrlToImage  string      `json:"urlToImage,omitempty"`
	PublishedAt string      `json:"publishedAt,omitempty"`
	Content     string      `json:"content,omitempty"`
}

// Sources represents one publisher returned by NewsAPI.
type Sources struct {
	Id          string `json:"id,omitempty"`
	Name        string `json:"name,omitempty"`
	Description string `json:"description,omitempty"`
	Url         string `json:"url,omitempty"`
	Category    string `json:"category,omitempty"`
	Language    string `json:"language,omitempty"`
	Country     string `json:"country,omitempty"`
}

// NewsResp contains an article page and the total number of matches.
type NewsResp struct {
	Status       string     `json:"status,omitempty"`
	TotalResults int        `json:"totalResults,omitempty"`
	Articles     []Articles `json:"articles,omitempty"`
	Code         string     `json:"code,omitempty"`
	Message      string     `json:"message,omitempty"`
}

// SourcesResp contains the publishers that match a source query.
type SourcesResp struct {
	Status  string    `json:"status,omitempty"`
	Sources []Sources `json:"sources,omitempty"`
	Code    string    `json:"code,omitempty"`
	Message string    `json:"message,omitempty"`
}
