package harness

import (
	"context"
)

// SemaphorePool контролирует максимальное число одновременно работающих инструментов
type SemaphorePool struct {
	sem chan struct{}
}

func NewSemaphorePool(maxConcurrency int) *SemaphorePool {
	if maxConcurrency <= 0 {
		maxConcurrency = 3
	}
	return &SemaphorePool{
		sem: make(chan struct{}, maxConcurrency),
	}
}

func (p *SemaphorePool) Execute(ctx context.Context, fn func(ctx context.Context) error) error {
	select {
	case p.sem <- struct{}{}:
		defer func() { <-p.sem }()
		return fn(ctx)
	case <-ctx.Done():
		return ctx.Err()
	}
}
