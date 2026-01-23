package worker

import (
	"context"
	"log"
	"sync"

	"shieldly/internal/observability"
	sqlc "shieldly/internal/store/sqlc"
)

type Pool struct {
	size      int
	jobs      chan sqlc.ScanJob
	processor *Processor
	logger    *log.Logger
	metrics   *observability.Metrics
	wg        sync.WaitGroup
}

func NewPool(size int, processor *Processor, logger *log.Logger, metrics *observability.Metrics) *Pool {
	if size <= 0 {
		size = 4
	}

	return &Pool{
		size:      size,
		jobs:      make(chan sqlc.ScanJob, size),
		processor: processor,
		logger:    logger,
		metrics:   metrics,
	}
}

func (p *Pool) Start(ctx context.Context) {
	for i := 0; i < p.size; i++ {
		p.wg.Add(1)
		go func() {
			defer p.wg.Done()
			for {
				select {
				case <-ctx.Done():
					return
				case job, ok := <-p.jobs:
					if !ok {
						return
					}
					p.updateQueueDepth()
					if err := p.processor.Process(ctx, job); err != nil && p.logger != nil {
						p.logger.Printf("job %s failed: %v", uuidString(job.ID), err)
					}
				}
			}
		}()
	}
	p.updateQueueDepth()
}

func (p *Pool) Stop() {
	close(p.jobs)
	p.wg.Wait()
}

func (p *Pool) Submit(job sqlc.ScanJob) bool {
	select {
	case p.jobs <- job:
		p.updateQueueDepth()
		return true
	default:
		return false
	}
}

func (p *Pool) Available() int {
	return cap(p.jobs) - len(p.jobs)
}

func (p *Pool) updateQueueDepth() {
	if p.metrics == nil {
		return
	}
	p.metrics.SetQueueDepth(len(p.jobs))
}
