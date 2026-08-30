/******************************************************************************
 *  File: api/cloud_function_worker_memory_monitor.go
 *  Description: Runtime memory monitor for cloud function worker processes
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-24
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package api

import (
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	processpkg "github.com/shirou/gopsutil/v3/process"
)

const cloudFunctionWorkerMemoryPollInterval = 25 * time.Millisecond

// startCloudFunctionWorkerMemoryMonitor adds a portable RSS guard around the
// platform-specific limiter. RSS covers committed Go heap and mapped pages;
// the platform limiter remains a supplemental hard boundary where available.
func startCloudFunctionWorkerMemoryMonitor(process *os.Process, limitBytes int) (func(), <-chan struct{}, <-chan error, error) {
	monitor, err := newCloudFunctionWorkerMemoryMonitor(process, limitBytes)
	if err != nil {
		return nil, nil, nil, err
	}
	go monitor.run()
	return monitor.stop, monitor.exceededCh, monitor.errorCh, nil
}

type cloudFunctionWorkerMemoryMonitor struct {
	process    *os.Process
	worker     *processpkg.Process
	limitBytes int
	stopCh     chan struct{}
	doneCh     chan struct{}
	exceededCh chan struct{}
	errorCh    chan error
	stopOnce   sync.Once
}

func newCloudFunctionWorkerMemoryMonitor(process *os.Process, limitBytes int) (*cloudFunctionWorkerMemoryMonitor, error) {
	if process == nil || process.Pid <= 0 {
		return nil, errors.New("云函数运行器进程无效")
	}
	if limitBytes <= 0 {
		return nil, errors.New("云函数运行器内存限制无效")
	}
	if process.Pid > int(^uint32(0)>>1) {
		return nil, errors.New("云函数运行器进程号超出支持范围")
	}
	// gopsutil uses a signed 32-bit process identifier on all supported platforms.
	worker, err := processpkg.NewProcess(int32(process.Pid)) // #nosec G115 -- bounded by the check above
	if err != nil {
		return nil, fmt.Errorf("初始化云函数运行器内存监控: %w", err)
	}

	return &cloudFunctionWorkerMemoryMonitor{
		process:    process,
		worker:     worker,
		limitBytes: limitBytes,
		stopCh:     make(chan struct{}),
		doneCh:     make(chan struct{}),
		exceededCh: make(chan struct{}, 1),
		errorCh:    make(chan error, 1),
	}, nil
}

func (m *cloudFunctionWorkerMemoryMonitor) stop() {
	m.stopOnce.Do(func() {
		close(m.stopCh)
		<-m.doneCh
	})
}

func (m *cloudFunctionWorkerMemoryMonitor) run() {
	defer close(m.doneCh)
	ticker := time.NewTicker(cloudFunctionWorkerMemoryPollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-m.stopCh:
			return
		case <-ticker.C:
			if !m.checkMemory() {
				return
			}
		}
	}
}

func (m *cloudFunctionWorkerMemoryMonitor) checkMemory() bool {
	memory, err := m.worker.MemoryInfo()
	if err != nil {
		return m.handleMemoryReadError(err)
	}
	if !cloudFunctionWorkerMemoryExceeded(memory.RSS, m.limitBytes) {
		return true
	}
	m.notifyExceeded()
	_ = m.process.Kill()
	return false
}

func (m *cloudFunctionWorkerMemoryMonitor) handleMemoryReadError(err error) bool {
	running, runningErr := m.worker.IsRunning()
	if runningErr == nil && !running {
		return false
	}
	select {
	case m.errorCh <- fmt.Errorf("读取云函数运行器内存: %w", err):
	default:
	}
	_ = m.process.Kill()
	return false
}

func (m *cloudFunctionWorkerMemoryMonitor) notifyExceeded() {
	select {
	case m.exceededCh <- struct{}{}:
	default:
	}
}

func cloudFunctionWorkerMemoryExceeded(rss uint64, limitBytes int) bool {
	return limitBytes > 0 && rss > uint64(limitBytes)
}
