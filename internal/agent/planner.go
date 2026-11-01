package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"deep-research-agent/internal/llm"
	"deep-research-agent/internal/models"
)

const plannerSystemPrompt = `
Ты — планировщик аналитических исследований. Твоя задача:
1. Принять сложный запрос пользователя.
2. Декомпозировать его на 3-4 точных поисковых запроса для поисковика.
3. Ответить ИСКЛЮЧИТЕЛЬНО валидным JSON-объектом следующего формата (без markdown-тегов и обратных кавычек):
{
  "queries": [
    {"query": "текст поискового запроса", "target": "какой факт мы проверяем"}
  ]
}
`

type Planner struct {
	llm *llm.Client
}

func NewPlanner(llmClient *llm.Client) *Planner {
	return &Planner{llm: llmClient}
}

func (p *Planner) CreatePlan(ctx context.Context, userQuery string) (*models.ResearchPlan, error) {
	rawJSON, err := p.llm.Complete(ctx, plannerSystemPrompt, userQuery)
	if err != nil {
		return nil, fmt.Errorf("planner failed: %w", err)
	}

	cleanedJSON := strings.TrimSpace(rawJSON)
	cleanedJSON = strings.TrimPrefix(cleanedJSON, "```json")
	cleanedJSON = strings.TrimPrefix(cleanedJSON, "```")
	cleanedJSON = strings.TrimSuffix(cleanedJSON, "```")
	cleanedJSON = strings.TrimSpace(cleanedJSON)

	var plan models.ResearchPlan
	if err := json.Unmarshal([]byte(cleanedJSON), &plan); err != nil {
		return nil, fmt.Errorf("failed to parse JSON (%s): %w", cleanedJSON, err)
	}

	plan.OriginalQuery = userQuery
	return &plan, nil
}
