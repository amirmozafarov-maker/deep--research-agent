package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"sync"
	"time"

	"deep-research-agent/internal/agent"
	"deep-research-agent/internal/harness"
	"deep-research-agent/internal/llm"
	"deep-research-agent/internal/models"
	"deep-research-agent/internal/scraper"
	"deep-research-agent/internal/search"

	"github.com/joho/godotenv"
	"golang.org/x/sync/errgroup"
)

func main() {
	_ = godotenv.Load()

	queryFlag := flag.String("query", "Сравни плюсы и минусы покупки MacBook Air M2 16GB б/у: частые поломки, адекватные цены и чек-лист проверки", "Исследовательский запрос")
	outFlag := flag.String("out", "report.md", "Файл для сохранения отчета")
	concurrencyFlag := flag.Int("workers", 3, "Максимум параллельных HTTP-воркеров")
	flag.Parse()

	apiKey := os.Getenv("LLM_API_KEY")
	baseURL := os.Getenv("LLM_BASE_URL")
	modelName := os.Getenv("LLM_MODEL")
	if apiKey == "" {
		log.Fatal("LLM_API_KEY не задан в .env")
	}

	// Инициализация AI Harness и компонентов агента
	tracer := harness.NewTracer(*queryFlag)
	pool := harness.NewSemaphorePool(*concurrencyFlag)

	client := llm.NewClient(apiKey, baseURL, modelName)
	planner := agent.NewPlanner(client, tracer)
	searchClient := search.NewClient()
	pageScraper := scraper.NewScraper()
	synthesizer := agent.NewSynthesizer(client)

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	// 1. Декомпозиция с Self-Healing JSON парсером
	plan, err := planner.CreatePlan(ctx, *queryFlag)
	if err != nil {
		_ = tracer.SaveToFile("trace.json")
		log.Fatalf("Критическая ошибка планировщика: %v", err)
	}

	// 2. Ограниченный конкурентный сбор с Graceful Degradation
	g, gCtx := errgroup.WithContext(ctx)
	var mu sync.Mutex
	collectedResults := make([]models.QueryResearchResult, 0, len(plan.Queries))

	for _, subQuery := range plan.Queries {
		q := subQuery
		g.Go(func() error {
			return pool.Execute(gCtx, func(workerCtx context.Context) error {
				stepStart := time.Now()
				results, err := searchClient.Search(workerCtx, q.Query)
				if err != nil {
					// Graceful Degradation: не роняем весь пайплайн из-за сбоя одного поискового запроса
					tracer.RecordStep(harness.StepTrace{
						StepName:   "search_tool:" + q.Query,
						Status:     "degraded",
						Attempts:   1,
						DurationMs: time.Since(stepStart).Milliseconds(),
						Error:      err.Error(),
					})
					return nil
				}

				scrapedCount := 0
				for idx := range results {
					text, err := pageScraper.FetchAndExtract(workerCtx, results[idx].URL)
					if err == nil && text != "" {
						results[idx].Content = text
						scrapedCount++
					}
				}

				mu.Lock()
				collectedResults = append(collectedResults, models.QueryResearchResult{
					Query:   q,
					Results: results,
				})
				mu.Unlock()

				tracer.RecordStep(harness.StepTrace{
					StepName:   "search_and_scrape",
					Status:     "success",
					Attempts:   1,
					DurationMs: time.Since(stepStart).Milliseconds(),
					Metadata: map[string]string{
						"query":         q.Query,
						"urls_found":    fmt.Sprintf("%d", len(results)),
						"pages_scraped": fmt.Sprintf("%d", scrapedCount),
					},
				})
				return nil
			})
		})
	}

	_ = g.Wait()

	// 3. Финальный синтез отчета
	synthStart := time.Now()
	report, err := synthesizer.Synthesize(ctx, *queryFlag, collectedResults)
	if err != nil {
		tracer.RecordStep(harness.StepTrace{
			StepName:   "synthesizer",
			Status:     "failed",
			Attempts:   1,
			DurationMs: time.Since(synthStart).Milliseconds(),
			Error:      err.Error(),
		})
		_ = tracer.SaveToFile("trace.json")
		log.Fatalf("Ошибка синтеза отчета: %v", err)
	}

	tracer.RecordStep(harness.StepTrace{
		StepName:   "synthesizer",
		Status:     "success",
		Attempts:   1,
		DurationMs: time.Since(synthStart).Milliseconds(),
	})

	if err := os.WriteFile(*outFlag, []byte(report), 0644); err != nil {
		log.Fatalf("Ошибка записи отчета: %v", err)
	}
	if err := tracer.SaveToFile("trace.json"); err != nil {
		log.Printf("Не удалось сохранить trace.json: %v", err)
	}

	fmt.Printf("\nГотово! Отчет: %s | Телеметрия выполнения: trace.json\n", *outFlag)
}
