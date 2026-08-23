/******************************************************************************
 *  File: internal/services/app_file_cleanup_scheduler.go
 *  Description: Business service for application / scheduler, providing appFileCleanupScheduler
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-22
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
	"fmt"
	"sync"
	"time"

	"hexlm/internal/kit"
	"hexlm/internal/kit/alert"

	"go.uber.org/zap"
)

const (
	AppFileCleanupCheckInterval = time.Minute
	AppFileCleanupBatchSize     = 50
	appFileCleanupSchedulerName = "app_file_cleanup"
)

type appFileCleanupScheduler struct {
	service    *AppFileCleanupService
	interval   time.Duration
	ticker     *time.Ticker
	stopChan   chan struct{}
	done       chan struct{}
	stopOnce   sync.Once
	processing chan struct{}
}

func newAppFileCleanupScheduler(service *AppFileCleanupService, interval time.Duration) *appFileCleanupScheduler {
	if interval <= 0 {
		interval = AppFileCleanupCheckInterval
	}
	return &appFileCleanupScheduler{
		service:    service,
		interval:   interval,
		stopChan:   make(chan struct{}),
		done:       make(chan struct{}),
		processing: make(chan struct{}, 1),
	}
}

// StartAppFileCleanupScheduler starts durable cleanup retry processing.
func StartAppFileCleanupScheduler() {
	scheduler := newAppFileCleanupScheduler(NewProvider(nil).AppFileCleanup(), AppFileCleanupCheckInterval)
	if !serviceSchedulerWaits.begin(appFileCleanupSchedulerName, scheduler.stop) {
		if kit.Logger != nil {
			kit.Logger.Warn("application file cleanup scheduler already running")
		}
		return
	}
	go func() {
		defer serviceSchedulerWaits.finish(appFileCleanupSchedulerName)
		scheduler.run()
	}()
}

// StopAppFileCleanupScheduler requests graceful scheduler shutdown.
func StopAppFileCleanupScheduler() {
	serviceSchedulerWaits.stop(appFileCleanupSchedulerName)
}

// WaitAppFileCleanupScheduler waits until the cleanup scheduler exits.
func WaitAppFileCleanupScheduler(ctx context.Context) error {
	return serviceSchedulerWaits.wait(appFileCleanupSchedulerName, ctx)
}

func (s *appFileCleanupScheduler) run() {
	defer close(s.done)
	ticker := time.NewTicker(s.interval)
	s.ticker = ticker
	defer ticker.Stop()
	defer func() {
		if recovered := recover(); recovered != nil {
			if kit.Logger != nil {
				kit.Logger.Error("application file cleanup scheduler panicked", zap.Any("panic", recovered))
			}
			alert.SendEvent("system.scheduler_panic", alert.LevelCritical,
				"scheduler_panic:"+appFileCleanupSchedulerName,
				"application file cleanup scheduler panic",
				fmt.Sprintf("应用文件清理调度器异常停止，残留文件不会自动重试: %v", recovered),
				alert.Field{Key: "scheduler", Value: appFileCleanupSchedulerName},
				alert.Field{Key: "panic", Value: fmt.Sprint(recovered)},
			)
		}
	}()

	s.startProcessing()
	for {
		select {
		case <-s.stopChan:
			s.waitProcessing()
			return
		case <-ticker.C:
			s.startProcessing()
		}
	}
}

func (s *appFileCleanupScheduler) waitProcessing() {
	select {
	case s.processing <- struct{}{}:
		<-s.processing
	case <-s.done:
	}
}

func (s *appFileCleanupScheduler) stop() {
	s.stopOnce.Do(func() { close(s.stopChan) })
}

func (s *appFileCleanupScheduler) wait(ctx context.Context) error {
	select {
	case <-s.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *appFileCleanupScheduler) processDueTasks() {
	result, err := s.service.ProcessDueTasks(AppFileCleanupBatchSize)
	if err != nil {
		if kit.Logger != nil {
			kit.Logger.Error("application file cleanup scheduler run failed", zap.Error(err))
		}
		return
	}
	if result.Claimed > 0 && kit.Logger != nil {
		kit.Logger.Info("application file cleanup tasks processed",
			zap.Int("claimed", result.Claimed),
			zap.Int("completed", result.Completed),
			zap.Int("failed", result.Failed),
		)
	}
}

// startProcessing keeps a slow cleanup pass from blocking scheduler shutdown
// or allowing overlapping passes to claim work concurrently.
func (s *appFileCleanupScheduler) startProcessing() {
	select {
	case s.processing <- struct{}{}:
		go func() {
			defer func() { <-s.processing }()
			s.processDueTasks()
		}()
	default:
	}
}
