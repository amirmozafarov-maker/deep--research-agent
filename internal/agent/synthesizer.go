package agent

import (
	"context"
	"fmt"
	"strings"

	"deep-research-agent/internal/llm"
	"deep-research-agent/internal/models"
)

const synthesizerSystemPrompt = `
Ты — старший аналитик по технологическим исследованиям.
Твоя задача — принять исходный запрос пользователя и набор данных, собранных из внешних источников по поисковым подзапросам.
На основе этих данных составь исчерпывающий, структурированный аналитический отчет в формате Markdown.

Требования к отчету:
- Четкая структура с заголовками (##, ###).
- Выделение конкретных фактов, рисков, цифр и рекомендаций.
- Чек-лист проверки (если запрос требует проверки/покупки).
- Объективный финальный вердикт без общих фраз.
`

type Synthesizer struct {
	llm *llm.Client
}

func NewSynthesizer(llmClient *llm.Client) *Synthesizer {
	return &Synthesizer{llm: llmClient}
}

// Synthesize объединяет результаты поисков и запрашивает у модели финальный отчет
func (s *Synthesizer) Synthesize(ctx context.Context, originalQuery string, results []models.QueryResearchResult) (string, error) {
	var sb strings.Builder

	sb.WriteString(fmt.Sprintf("Исходный запрос пользователя: %s\n\n", originalQuery))
	sb.WriteString("Собранные данные из реальных веб-источников:\n")

	for i, r := range results {
		sb.WriteString(fmt.Sprintf("\n=== Направление исследования [%d] ===\n", i+1))
		sb.WriteString(fmt.Sprintf("Цель: %s\n", r.Query.Target))
		sb.WriteString(fmt.Sprintf("Запрос: %s\n", r.Query.Query))
		for _, item := range r.Results {
			sb.WriteString(fmt.Sprintf("\n- URL: %s\n  Заголовок: %s\n", item.URL, item.Title))
			if item.Content != "" {
				sb.WriteString(fmt.Sprintf("  Текст статьи:\n%s\n", item.Content))
			} else {
				sb.WriteString(fmt.Sprintf("  Сниппет: %s\n", item.Snippet))
			}
		}
	}

	userPrompt := sb.String()

	report, err := s.llm.Complete(ctx, synthesizerSystemPrompt, userPrompt)
	if err != nil {
		return "", fmt.Errorf("failed to synthesize report: %w", err)
	}

	return report, nil
}
