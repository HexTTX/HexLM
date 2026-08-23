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
	if process == nil || process.Pid <= 0 {
		return nil, nil, nil, errors.New("云函数运行器进程无效")
	}
	if limitBytes <= 0 {
		return nil, nil, nil, errors.New("云函数运行器内存限制无效")
	}
	worker, err := processpkg.NewProcess(int32(process.Pid))
	if err != nil {
		return nil, nil, nil, fmt.Errorf("初始化云函数运行器内存监控: %w", err)
	}

	stopCh := make(chan struct{})
	doneCh := make(chan struct{})
	exceededCh := make(chan struct{}, 1)
	errorCh := make(chan error, 1)
	var stopOnce sync.Once
	stop := func() {
		stopOnce.Do(func() {
			close(stopCh)
			<-doneCh
		})
	}

	go func() {
		defer close(doneCh)
		ticker := time.NewTicker(cloudFunctionWorkerMemoryPollInterval)
		defer ticker.Stop()
		for {
			select {
			case <-stopCh:
				return
			case <-ticker.C:
				memory, err := worker.MemoryInfo()
				if err != nil {
					running, runningErr := worker.IsRunning()
					if runningErr == nil && !running {
						return
					}
					select {
					case errorCh <- fmt.Errorf("读取云函数运行器内存: %w", err):
					default:
					}
					_ = process.Kill()
					return
				}
				if !cloudFunctionWorkerMemoryExceeded(memory.RSS, limitBytes) {
					continue
				}
				select {
				case exceededCh <- struct{}{}:
				default:
				}
				_ = process.Kill()
				return
			}
		}
	}()
	return stop, exceededCh, errorCh, nil
}

func cloudFunctionWorkerMemoryExceeded(rss uint64, limitBytes int) bool {
	return limitBytes > 0 && rss > uint64(limitBytes)
}
