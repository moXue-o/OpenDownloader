package core

import (
	"context"
	"sync"
)

type Pool struct {
	workers int
	tasks   chan func()
	wg      sync.WaitGroup
	running bool
	mu      sync.Mutex
}

func NewPool(workers int) *Pool {
	return &Pool{
		workers: workers,
		tasks:   make(chan func(), workers*10),
		running: true,
	}
}

func (p *Pool) Start(ctx context.Context) {
	p.mu.Lock()
	if !p.running {
		p.mu.Unlock()
		return
	}
	p.mu.Unlock()

	for i := 0; i < p.workers; i++ {
		p.wg.Add(1)
		go p.worker(ctx, i)
	}
}

func (p *Pool) worker(ctx context.Context, id int) {
	defer p.wg.Done()

	for {
		select {
		case <-ctx.Done():
			return
		case task, ok := <-p.tasks:
			if !ok {
				return
			}
			task()
		}
	}
}

func (p *Pool) Submit(task func()) bool {
	p.mu.Lock()
	if !p.running {
		p.mu.Unlock()
		return false
	}
	p.mu.Unlock()

	select {
	case p.tasks <- task:
		return true
	default:
		return false
	}
}

func (p *Pool) StopAll() {
	p.mu.Lock()
	p.running = false
	close(p.tasks)
	p.mu.Unlock()

	p.wg.Wait()
}