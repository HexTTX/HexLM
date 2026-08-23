/******************************************************************************
 *  File: internal/services/scheduler_lifecycle.go
 *  Description: Business service for scheduler, providing schedulerWaitEntry and related types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-20
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package services

import (
	"context"
	"sync"
)

type schedulerWaitEntry struct {
	done     chan struct{}
	stopOnce sync.Once
	stop     func()
	err      error
}

type schedulerWaitRegistry struct {
	mu       sync.Mutex
	entries  map[string]*schedulerWaitEntry
	terminal map[string]error
}

func newSchedulerWaitRegistry() *schedulerWaitRegistry {
	return &schedulerWaitRegistry{entries: make(map[string]*schedulerWaitEntry), terminal: make(map[string]error)}
}

func (r *schedulerWaitRegistry) begin(name string, stop func()) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.terminal == nil {
		r.terminal = make(map[string]error)
	}
	if _, exists := r.entries[name]; exists {
		return false
	}
	delete(r.terminal, name)
	r.entries[name] = &schedulerWaitEntry{done: make(chan struct{}), stop: stop}
	return true
}

func (r *schedulerWaitRegistry) finish(name string) {
	r.finishWithError(name, nil)
}

func (r *schedulerWaitRegistry) finishWithError(name string, runErr error) {
	r.mu.Lock()
	if r.terminal == nil {
		r.terminal = make(map[string]error)
	}
	entry := r.entries[name]
	if entry != nil {
		entry.err = runErr
		close(entry.done)
		delete(r.entries, name)
	}
	if runErr != nil {
		r.terminal[name] = runErr
	}
	r.mu.Unlock()
}

func (r *schedulerWaitRegistry) stop(name string) {
	r.mu.Lock()
	entry := r.entries[name]
	r.mu.Unlock()
	if entry != nil && entry.stop != nil {
		entry.stopOnce.Do(entry.stop)
	}
}

func (r *schedulerWaitRegistry) wait(name string, ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	r.mu.Lock()
	entry := r.entries[name]
	terminalErr := r.terminal[name]
	if entry == nil && terminalErr != nil {
		delete(r.terminal, name)
	}
	r.mu.Unlock()
	if entry == nil {
		return terminalErr
	}
	select {
	case <-entry.done:
		return entry.err
	case <-ctx.Done():
		return ctx.Err()
	}
}

var serviceSchedulerWaits = newSchedulerWaitRegistry()
