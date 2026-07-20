package services

import (
	"context"
	"sync"
)

type schedulerWaitEntry struct {
	done     chan struct{}
	stopOnce sync.Once
	stop     func()
}

type schedulerWaitRegistry struct {
	mu      sync.Mutex
	entries map[string]*schedulerWaitEntry
}

func newSchedulerWaitRegistry() *schedulerWaitRegistry {
	return &schedulerWaitRegistry{entries: make(map[string]*schedulerWaitEntry)}
}

func (r *schedulerWaitRegistry) begin(name string, stop func()) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.entries[name]; exists {
		return false
	}
	r.entries[name] = &schedulerWaitEntry{done: make(chan struct{}), stop: stop}
	return true
}

func (r *schedulerWaitRegistry) finish(name string) {
	r.mu.Lock()
	entry := r.entries[name]
	if entry != nil {
		close(entry.done)
		delete(r.entries, name)
	}
	r.mu.Unlock()
}

func (r *schedulerWaitRegistry) stop(name string) {
	r.mu.Lock()
	entry := r.entries[name]
	r.mu.Unlock()
	if entry != nil {
		entry.stopOnce.Do(entry.stop)
	}
}

func (r *schedulerWaitRegistry) wait(name string, ctx context.Context) error {
	r.mu.Lock()
	entry := r.entries[name]
	r.mu.Unlock()
	if entry == nil {
		return nil
	}
	select {
	case <-entry.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

var serviceSchedulerWaits = newSchedulerWaitRegistry()
