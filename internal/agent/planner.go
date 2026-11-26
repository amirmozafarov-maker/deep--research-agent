package agent

import (
	"context"

	"deep-research-agent/internal/harness"
	"deep-research-agent/internal/llm"
	"deep-research-agent/internal/models"
)

const plannerSystemPrompt = `
Ты — модуль планирования исследовательского AI-агента.
Разбей запрос пользователя на 3-4 точных поисковых подзапроса.
Верни ответ СТРОГО в формате JSON:
{
  "original_query": "...",
  "queries": [
    {"query": "поисковый запрос", "target": "цель поиска"}
  ]
}
`

type Planner struct {
	llm    *llm.Client
	tracer *harness.Tracer
}

func NewPlanner(llmClient *llm.Client, tracer *harness.Tracer) *Planner {
	return &Planner{llm: llmClient, tracer: tracer}
}

func (p *Planner) CreatePlan(ctx context.Context, query string) (models.ResearchPlan, error) {
	return harness.GenerateStructured[models.ResearchPlan](
		ctx,
		p.llm,
		p.tracer,
		"planner_decomposition",
		plannerSystemPrompt,
		query,
		3, // До 3 попыток с обратной связью при ошибке JSON
	)
}
