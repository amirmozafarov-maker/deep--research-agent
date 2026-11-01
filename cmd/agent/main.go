package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"sync"
	"time"

	"deep-research-agent/internal/agent"
	"deep-research-agent/internal/llm"
	"deep-research-agent/internal/models"
	"deep-research-agent/internal/scraper"
	"deep-research-agent/internal/search"

	"github.com/joho/godotenv"
	"golang.org/x/sync/errgroup"
)

func main() {
	_ = godotenv.Load()

	apiKey := os.Getenv("LLM_API_KEY")
	baseURL := os.Getenv("LLM_BASE_URL")
	modelName := os.Getenv("LLM_MODEL")

	if apiKey == "" {
		log.Fatal("Ошибка: LLM_API_KEY не задан в .env")
	}

	client := llm.NewClient(apiKey, baseURL, modelName)
	planner := agent.NewPlanner(client)
	searchClient := search.NewClient()
	pageScraper := scraper.NewScraper()
	synthesizer := agent.NewSynthesizer(client)

	query := "Сравни плюсы и минусы покупки MacBook Air M2 16GB б/у: частые поломки, адекватные цены и чек-лист проверки"

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	fmt.Printf("Исходный запрос: %s\n\n", query)
	fmt.Println("Этап 1: Генерация плана исследования...")

	plan, err := planner.CreatePlan(ctx, query)
	if err != nil {
		log.Fatalf("Ошибка при создании плана: %v", err)
	}

	fmt.Printf("План успешно сформирован. Подзапросов: %d\n", len(plan.Queries))
	for i, q := range plan.Queries {
		fmt.Printf("  [%d] %s (%s)\n", i+1, q.Query, q.Target)
	}

	fmt.Println("\nЭтап 2: Параллельный поиск и скрапинг страниц...")

	g, gCtx := errgroup.WithContext(ctx)
	var mu sync.Mutex
	collectedResults := make([]models.QueryResearchResult, 0, len(plan.Queries))

	startTime := time.Now()

	for _, subQuery := range plan.Queries {
		q := subQuery
		g.Go(func() error {
			// 1. Поиск ссылок
			searchResults, err := searchClient.Search(gCtx, q.Query)
			if err != nil {
				log.Printf("Предупреждение: ошибка поиска для %q: %v", q.Query, err)
				return nil
			}

			// 2. Скрапинг страниц по найденным ссылкам
			for idx := range searchResults {
				pageText, err := pageScraper.FetchAndExtract(gCtx, searchResults[idx].URL)
				if err != nil {
					// Если сайт заблокировал или упал по таймауту, оставляем сниппет
					continue
				}
				searchResults[idx].Content = pageText
			}

			mu.Lock()
			collectedResults = append(collectedResults, models.QueryResearchResult{
				Query:   q,
				Results: searchResults,
			})
			mu.Unlock()

			fmt.Printf("  ✓ Собрано и распарсено: %s (найдено страниц: %d)\n", q.Query, len(searchResults))
			return nil
		})
	}

	if err := g.Wait(); err != nil {
		log.Fatalf("Ошибка воркеров сбора: %v", err)
	}

	fmt.Printf("Сбор завершен за %v. Всего блоков с реальным контентом: %d\n", time.Since(startTime), len(collectedResults))

	fmt.Println("\nЭтап 3: Синтез аналитического отчета на основе выкачанных веб-страниц...")
	report, err := synthesizer.Synthesize(ctx, query, collectedResults)
	if err != nil {
		log.Fatalf("Ошибка при генерации отчета: %v", err)
	}

	fileName := "report.md"
	if err := os.WriteFile(fileName, []byte(report), 0644); err != nil {
		log.Fatalf("Не удалось сохранить отчет: %v", err)
	}

	fmt.Printf("✓ Актуальный отчет сохранен в %s\n", fileName)
}
