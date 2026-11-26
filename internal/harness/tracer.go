package harness

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"time"
)

// StepTrace описывает телеметрию одного шага агента
type StepTrace struct {
	StepName   string            `json:"step_name"`
	Status     string            `json:"status"` // "success", "retrying", "degraded", "failed"
	Attempts   int               `json:"attempts"`
	DurationMs int64             `json:"duration_ms"`
	Metadata   map[string]string `json:"metadata,omitempty"`
	Error      string            `json:"error,omitempty"`
	Timestamp  time.Time         `json:"timestamp"`
}

// RunTrace хранит полную трассировку сессии исследования
type RunTrace struct {
	RunID         string      `json:"run_id"`
	OriginalQuery string      `json:"original_query"`
	StartedAt     time.Time   `json:"started_at"`
	TotalMs       int64       `json:"total_ms"`
	Steps         []StepTrace `json:"steps"`
}

// Tracer обеспечивает потокобезопасный сбор телеметрии и структурированное логирование
type Tracer struct {
	mu     sync.Mutex
	trace  RunTrace
	logger *slog.Logger
}

func NewTracer(query string) *Tracer {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))

	return &Tracer{
		logger: logger,
		trace: RunTrace{
			RunID:         fmt.Sprintf("run-%d", time.Now().Unix()),
			OriginalQuery: query,
			StartedAt:     time.Now(),
			Steps:         make([]StepTrace, 0),
		},
	}
}

func (t *Tracer) RecordStep(step StepTrace) {
	t.mu.Lock()
	defer t.mu.Unlock()

	step.Timestamp = time.Now()
	t.trace.Steps = append(t.trace.Steps, step)

	attrs := []any{
		slog.String("run_id", t.trace.RunID),
		slog.String("step", step.StepName),
		slog.String("status", step.Status),
		slog.Int("attempts", step.Attempts),
		slog.Int64("duration_ms", step.DurationMs),
	}
	if step.Error != "" {
		attrs = append(attrs, slog.String("error", step.Error))
		t.logger.Warn("agent step finished with issue", attrs...)
		return
	}
	t.logger.Info("agent step completed", attrs...)
}

func (t *Tracer) SaveToFile(path string) error {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.trace.TotalMs = time.Since(t.trace.StartedAt).Milliseconds()

	data, err := json.MarshalIndent(t.trace, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal trace: %w", err)
	}
	return os.WriteFile(path, data, 0644)
}
