package scraper

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
)

type Scraper struct {
	client *http.Client
}

func NewScraper() *Scraper {
	return &Scraper{
		client: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

// FetchAndExtract скачивает веб-страницу по URL, удаляет мусор и возвращает текст статьи
func (s *Scraper) FetchAndExtract(ctx context.Context, targetURL string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return "", fmt.Errorf("failed to create page request: %w", err)
	}

	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/122.0.0.0 Safari/537.36")

	resp, err := s.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to fetch page: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("page returned HTTP %d", resp.StatusCode)
	}

	doc, err := goquery.NewDocumentFromReader(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to parse page html: %w", err)
	}

	// Удаляем лишние теги, не содержащие полезного контекста
	doc.Find("script, style, nav, footer, header, noscript, iframe, svg").Remove()

	var paragraphs []string

	// Собираем текст из основных текстовых тегов статьи
	doc.Find("article, main, p, li").Each(func(i int, sel *goquery.Selection) {
		text := strings.TrimSpace(sel.Text())
		// Игнорируем слишком короткие строки и элементы меню
		if len([]rune(text)) > 40 {
			paragraphs = append(paragraphs, text)
		}
	})

	fullText := strings.Join(paragraphs, "\n")

	// Ограничиваем размер контекста (максимум ~2500 символов на одну страницу),
	// чтобы не переполнять контекстное окно LLM
	runes := []rune(fullText)
	if len(runes) > 2500 {
		fullText = string(runes[:2500]) + "..."
	}

	return fullText, nil
}
