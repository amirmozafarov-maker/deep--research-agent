package search

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"deep-research-agent/internal/models"

	"github.com/PuerkitoBio/goquery"
)

type Client struct {
	httpClient *http.Client
}

func NewClient() *Client {
	return &Client{
		httpClient: &http.Client{
			Timeout: 12 * time.Second,
		},
	}
}

// Search парсит выдачу DuckDuckGo HTML и возвращает список найденных веб-страниц
func (c *Client) Search(ctx context.Context, query string) ([]models.SearchResult, error) {
	endpoint := "https://html.duckduckgo.com/html/"

	// DuckDuckGo HTML принимает POST-запрос с формой
	data := url.Values{}
	data.Set("q", query)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(data.Encode()))
	if err != nil {
		return nil, fmt.Errorf("failed to create search request: %w", err)
	}

	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/122.0.0.0 Safari/537.36")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("search request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("search engine returned status code: %d", resp.StatusCode)
	}

	doc, err := goquery.NewDocumentFromReader(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to parse html response: %w", err)
	}

	var results []models.SearchResult

	// Ищем блоки результатов поиска по CSS-классам DuckDuckGo HTML
	doc.Find(".result").Each(func(i int, s *goquery.Selection) {
		if len(results) >= 2 { // Ограничиваемся топ-2 источниками на каждый подзапрос
			return
		}

		titleLink := s.Find(".result__title a.result__url")
		if titleLink.Length() == 0 {
			titleLink = s.Find(".result__a")
		}

		rawHref, exists := titleLink.Attr("href")
		if !exists {
			return
		}

		// Декодируем редирект DuckDuckGo (вид /l/?uddg=https%3A%2F%2F...)
		actualURL := extractActualURL(rawHref)
		if actualURL == "" || strings.Contains(actualURL, "duckduckgo.com") {
			return
		}

		title := strings.TrimSpace(titleLink.Text())
		snippet := strings.TrimSpace(s.Find(".result__snippet").Text())

		if title != "" && snippet != "" {
			results = append(results, models.SearchResult{
				Title:   title,
				URL:     actualURL,
				Snippet: snippet,
			})
		}
	})

	return results, nil
}

// extractActualURL извлекает реальный URL из редиректа DuckDuckGo
func extractActualURL(rawHref string) string {
	if strings.HasPrefix(rawHref, "//") {
		rawHref = "https:" + rawHref
	}
	parsed, err := url.Parse(rawHref)
	if err != nil {
		return ""
	}

	uddg := parsed.Query().Get("uddg")
	if uddg != "" {
		return uddg
	}

	if strings.HasPrefix(rawHref, "http") {
		return rawHref
	}
	return ""
}
