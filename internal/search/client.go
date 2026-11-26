package search

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"deep-research-agent/internal/models"
)

type Client struct {
	httpClient *http.Client
	apiKey     string
}

func NewClient() *Client {
	return &Client{
		httpClient: &http.Client{Timeout: 15 * time.Second},
		apiKey:     strings.TrimSpace(os.Getenv("SEARCH_API_KEY")),
	}
}

// Search использует Tavily API при наличии ключа или переключается на Wikipedia Fallback
func (c *Client) Search(ctx context.Context, query string) ([]models.SearchResult, error) {
	if c.apiKey != "" {
		return c.searchTavily(ctx, query)
	}
	return c.searchWikipediaFallback(ctx, query)
}

func (c *Client) searchTavily(ctx context.Context, query string) ([]models.SearchResult, error) {
	payload := map[string]any{
		"api_key":             c.apiKey,
		"query":               query,
		"search_depth":        "basic",
		"max_results":         3,
		"include_raw_content": false,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal tavily payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.tavily.com/search", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create tavily request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("tavily request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("tavily API returned HTTP %d", resp.StatusCode)
	}

	var parsed struct {
		Results []struct {
			Title   string `json:"title"`
			URL     string `json:"url"`
			Content string `json:"content"`
		} `json:"results"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("decode tavily response: %w", err)
	}

	if len(parsed.Results) == 0 {
		return nil, fmt.Errorf("tavily returned 0 results for query: %s", query)
	}

	results := make([]models.SearchResult, 0, len(parsed.Results))
	for _, r := range parsed.Results {
		results = append(results, models.SearchResult{
			Title:   r.Title,
			URL:     r.URL,
			Snippet: r.Content,
			Content: r.Content,
		})
	}

	return results, nil
}

func (c *Client) searchWikipediaFallback(ctx context.Context, query string) ([]models.SearchResult, error) {
	endpoint := fmt.Sprintf(
		"https://en.wikipedia.org/w/api.php?action=query&list=search&srsearch=%s&format=json&srlimit=2",
		url.QueryEscape(query),
	)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("create wikipedia request: %w", err)
	}
	req.Header.Set("User-Agent", "DeepResearchAgent/1.0 (Go)")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("wikipedia request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("wikipedia API returned HTTP %d", resp.StatusCode)
	}

	var parsed struct {
		Query struct {
			Search []struct {
				Title   string `json:"title"`
				Snippet string `json:"snippet"`
			} `json:"search"`
		} `json:"query"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("decode wikipedia response: %w", err)
	}

	results := make([]models.SearchResult, 0, len(parsed.Query.Search))
	for _, item := range parsed.Query.Search {
		slug := strings.ReplaceAll(item.Title, " ", "_")
		results = append(results, models.SearchResult{
			Title:   item.Title,
			URL:     fmt.Sprintf("https://en.wikipedia.org/wiki/%s", url.PathEscape(slug)),
			Snippet: item.Snippet,
			// Content оставляем пустым, чтобы его выкачал pageScraper через goquery
		})
	}

	return results, nil
}
