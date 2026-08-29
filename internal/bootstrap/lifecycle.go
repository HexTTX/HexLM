/******************************************************************************
 *  File: internal/bootstrap/lifecycle.go
 *  Description: Startup bootstrap for lifecycle, providing AppLifecycle and related types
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

package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"
)

// AppLifecycle is the ownership contract for application background work.
type AppLifecycle interface {
	Name() string
	Start()
	Stop()
	Wait(context.Context) error
}

// contextAwareStopper lets lifecycle implementations propagate the shutdown
// deadline without changing the compatibility contract of AppLifecycle.
type contextAwareStopper interface {
	stopWithContext(context.Context)
}

type functionLifecycle struct {
	name  string
	start func()
	stop  func()
	wait  func(context.Context) error
}

func newFunctionLifecycle(name string, start, stop func(), wait func(context.Context) error) AppLifecycle {
	return &functionLifecycle{name: name, start: start, stop: stop, wait: wait}
}

func (l *functionLifecycle) Name() string { return l.name }
func (l *functionLifecycle) Start() {
	if l.start != nil {
		l.start()
	}
}
func (l *functionLifecycle) Stop() {
	if l.stop != nil {
		l.stop()
	}
}
func (l *functionLifecycle) Wait(ctx context.Context) error {
	if l.wait == nil {
		return nil
	}
	return l.wait(ctx)
}

// AppLifecycleRegistry owns the application lifecycle handles and shuts them
// down in registration order after requesting every handle to stop.
type AppLifecycleRegistry struct {
	mu         sync.Mutex
	lifecycles []AppLifecycle
	names      map[string]struct{}
	started    bool
	stopped    bool
}

func NewAppLifecycleRegistry() *AppLifecycleRegistry {
	return &AppLifecycleRegistry{names: make(map[string]struct{})}
}

func (r *AppLifecycleRegistry) Register(lifecycle AppLifecycle) {
	if r == nil || lifecycle == nil {
		return
	}
	r.mu.Lock()
	if r.stopped {
		r.mu.Unlock()
		return
	}
	if _, exists := r.names[lifecycle.Name()]; exists {
		r.mu.Unlock()
		return
	}
	r.lifecycles = append(r.lifecycles, lifecycle)
	r.names[lifecycle.Name()] = struct{}{}
	started := r.started
	r.mu.Unlock()
	if started {
		lifecycle.Start()
	}
}

func (r *AppLifecycleRegistry) Start() {
	if r == nil {
		return
	}
	r.mu.Lock()
	if r.started || r.stopped {
		r.mu.Unlock()
		return
	}
	r.started = true
	lifecycles := append([]AppLifecycle(nil), r.lifecycles...)
	r.mu.Unlock()
	for _, lifecycle := range lifecycles {
		lifecycle.Start()
	}
}

func (r *AppLifecycleRegistry) StopAndWait(ctx context.Context) error {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	if r.stopped {
		lifecycles := append([]AppLifecycle(nil), r.lifecycles...)
		r.mu.Unlock()
		return r.waitAll(ctx, lifecycles)
	}
	r.stopped = true
	lifecycles := append([]AppLifecycle(nil), r.lifecycles...)
	r.mu.Unlock()
	for _, lifecycle := range lifecycles {
		stopLifecycle(lifecycle, ctx)
	}
	return r.waitAll(ctx, lifecycles)
}

func stopLifecycle(lifecycle AppLifecycle, ctx context.Context) {
	if contextAware, ok := lifecycle.(contextAwareStopper); ok {
		contextAware.stopWithContext(ctx)
		return
	}
	lifecycle.Stop()
}

func (r *AppLifecycleRegistry) waitAll(ctx context.Context, lifecycles []AppLifecycle) error {
	var errs []error
	for _, lifecycle := range lifecycles {
		if err := lifecycle.Wait(ctx); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", lifecycle.Name(), err))
		}
	}
	return errors.Join(errs...)
}

type tickerSchedulerLifecycle struct {
	name     string
	interval time.Duration
	work     func()
	mu       sync.Mutex
	started  bool
	stopped  bool
	stop     chan struct{}
	done     chan struct{}
}

func newTickerSchedulerLifecycle(name string, interval time.Duration, work func()) *tickerSchedulerLifecycle {
	if interval <= 0 {
		interval = time.Second
	}
	if work == nil {
		// A nil callback is an intentional disabled scheduler; keep its lifecycle cancellable.
		work = func() {
			// Disabled schedulers still need a cancellable lifecycle without doing work.
		}
	}
	return &tickerSchedulerLifecycle{
		name: name, interval: interval, work: work,
		stop: make(chan struct{}), done: make(chan struct{}),
	}
}

func (s *tickerSchedulerLifecycle) Name() string { return s.name }

func (s *tickerSchedulerLifecycle) Start() {
	if s == nil {
		return
	}
	s.mu.Lock()
	if s.started || s.stopped {
		s.mu.Unlock()
		return
	}
	s.started = true
	s.mu.Unlock()
	go s.run()
}

func (s *tickerSchedulerLifecycle) Stop() {
	if s == nil {
		return
	}
	s.mu.Lock()
	if s.stopped {
		s.mu.Unlock()
		return
	}
	s.stopped = true
	close(s.stop)
	started := s.started
	s.mu.Unlock()
	if !started {
		close(s.done)
	}
}

func (s *tickerSchedulerLifecycle) Wait(ctx context.Context) error {
	if s == nil {
		return nil
	}
	select {
	case <-s.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *tickerSchedulerLifecycle) run() {
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()
	defer close(s.done)
	for {
		select {
		case <-s.stop:
			return
		case <-ticker.C:
			select {
			case <-s.stop:
				return
			default:
			}
			s.work()
		}
	}
}

type httpServerLifecycle struct {
	name      string
	server    *http.Server
	startOnce sync.Once
	stopOnce  sync.Once
	done      chan struct{}
	stopErr   error
	mu        sync.Mutex
}

func NewHTTPServerLifecycle(name string, server *http.Server) AppLifecycle {
	return &httpServerLifecycle{name: name, server: server, done: make(chan struct{})}
}

func (s *httpServerLifecycle) Name() string { return s.name }
func (s *httpServerLifecycle) Start() {
	// The HTTP server is started by the bootstrap listener; this lifecycle only owns shutdown.
	s.startOnce.Do(func() {
		// Keep Start idempotent while leaving listener ownership with bootstrap.
	})
}

func (s *httpServerLifecycle) Stop() {
	s.stopWithContext(context.Background())
}

func (s *httpServerLifecycle) stopWithContext(ctx context.Context) {
	if s == nil {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	s.stopOnce.Do(func() {
		go s.shutdownServer(ctx)
	})
}

// shutdownServer 执行一次 HTTP 服务器平滑关闭并记录停止错误。
func (s *httpServerLifecycle) shutdownServer(ctx context.Context) {
	defer close(s.done)
	if s.server == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	shutdownErr := s.server.Shutdown(ctx)
	if shutdownErr != nil && ctx.Err() != nil {
		if closeErr := s.server.Close(); closeErr != nil && !errors.Is(closeErr, http.ErrServerClosed) {
			shutdownErr = errors.Join(shutdownErr, closeErr)
		}
	}
	s.stopErr = shutdownErr
}

func (s *httpServerLifecycle) Wait(ctx context.Context) error {
	if s == nil {
		return nil
	}
	select {
	case <-s.done:
		s.mu.Lock()
		err := s.stopErr
		s.mu.Unlock()
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}
