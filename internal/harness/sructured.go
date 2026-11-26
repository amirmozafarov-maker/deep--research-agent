package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"deep-research-agent/internal/llm"
)

func GenerateStructured[T any](
	ctx context.Context,
	client *llm.Client,
	tracer *Tracer,
	stepName string,
	systemPrompt string,
	userPrompt string,
	maxRetries int,
) (T, error) {
	var result T
	start := time.Now()
	currentPrompt := userPrompt
	var lastErr error

	for attempt := 1; attempt <= maxRetries; attempt++ {
		rawResp, err := client.Complete(ctx, systemPrompt, currentPrompt)
		if err != nil {
			lastErr = fmt.Errorf("llm call failed: %w", err)
			// Exponential Backoff при сетевых ошибках и 429 Rate Limit
			if attempt < maxRetries {
				backoff := time.Duration(attempt*2) * time.Second
				select {
				case <-time.After(backoff):
					continue
				case <-ctx.Done():
					return result, ctx.Err()
				}
			}
			continue
		}

		cleaned := sanitizeJSON(rawResp)
		if err := json.Unmarshal([]byte(cleaned), &result); err == nil {
			tracer.RecordStep(StepTrace{
				StepName:   stepName,
				Status:     "success",
				Attempts:   attempt,
				DurationMs: time.Since(start).Milliseconds(),
			})
			return result, nil
		} else {
			lastErr = err
			// Self-Correction срабатывает только если модель ответила, но JSON битый
			currentPrompt = fmt.Sprintf(
				"Твой предыдущий ответ вызвал ошибку парсинга JSON: %v.\n"+
					"Невалидный ответ:\n%s\n\n"+
					"Исправь синтаксис и верни ТОЛЬКО валидный JSON без markdown-обёрток.",
				err, rawResp,
			)
		}
	}

	tracer.RecordStep(StepTrace{
		StepName:   stepName,
		Status:     "failed",
		Attempts:   maxRetries,
		DurationMs: time.Since(start).Milliseconds(),
		Error:      lastErr.Error(),
	})

	return result, fmt.Errorf("exceeded %d retries for %s: %w", maxRetries, stepName, lastErr)
}

func sanitizeJSON(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "```json")
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimSuffix(s, "```")
	return strings.TrimSpace(s)
}
