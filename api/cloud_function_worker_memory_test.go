/******************************************************************************
 *  File: api/cloud_function_worker_memory_test.go
 *  Description: Unit tests for cloud_function_worker_memory module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-01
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
	"os"
	"os/exec"
	"testing"
	"time"

	processpkg "github.com/shirou/gopsutil/v3/process"
	"github.com/stretchr/testify/require"
)

func TestCloudFunctionWorkerMemoryMonitorChildProcess(t *testing.T) {
	if os.Getenv("HEXLM_MEMORY_MONITOR_CHILD") != "1" {
		return
	}
	time.Sleep(10 * time.Second)
}

func TestCloudFunctionWorkerMemoryLimitMatchesExecutionTier(t *testing.T) {
	for _, test := range []struct {
		name     string
		coverage string
		worker   string
		want     int
	}{
		{name: "production", want: maxCloudFunctionMemoryBytes},
		{name: "test worker", worker: "1", want: 160 * 1024 * 1024},
		{name: "coverage test worker", coverage: "1", worker: "1", want: 192 * 1024 * 1024},
	} {
		t.Run(test.name, func(t *testing.T) {
			if test.coverage == "" {
				t.Setenv(cloudFunctionWorkerCoverageEnv, "")
			} else {
				t.Setenv(cloudFunctionWorkerCoverageEnv, test.coverage)
			}
			if test.worker == "" {
				t.Setenv(cloudFunctionWorkerTestEnv, "")
			} else {
				t.Setenv(cloudFunctionWorkerTestEnv, test.worker)
			}

			if got := cloudFunctionWorkerMemoryLimit(); got != test.want {
				t.Fatalf("cloudFunctionWorkerMemoryLimit() = %d, want %d (coverage=%q worker=%q)", got, test.want, os.Getenv(cloudFunctionWorkerCoverageEnv), os.Getenv(cloudFunctionWorkerTestEnv))
			}
		})
	}
}

func TestCloudFunctionWorkerMemoryExceededUsesRSSBudget(t *testing.T) {
	if !cloudFunctionWorkerMemoryExceeded(64*1024*1024+1, 64*1024*1024) {
		t.Fatal("RSS above the worker budget must be rejected")
	}
	if cloudFunctionWorkerMemoryExceeded(64*1024*1024, 64*1024*1024) {
		t.Fatal("RSS at the worker budget must remain allowed")
	}
	if cloudFunctionWorkerMemoryExceeded(1, 0) {
		t.Fatal("non-positive limits must not claim an enforceable budget")
	}
}

func TestStartCloudFunctionWorkerMemoryMonitorRejectsInvalidInput(t *testing.T) {
	stop, exceeded, monitorErr, err := startCloudFunctionWorkerMemoryMonitor(nil, 1)
	require.Error(t, err)
	require.Nil(t, stop)
	require.Nil(t, exceeded)
	require.Nil(t, monitorErr)

	process, findErr := os.FindProcess(os.Getpid())
	require.NoError(t, findErr)
	stop, exceeded, monitorErr, err = startCloudFunctionWorkerMemoryMonitor(process, 0)
	require.Error(t, err)
	require.Nil(t, stop)
	require.Nil(t, exceeded)
	require.Nil(t, monitorErr)
}

func TestCloudFunctionWorkerMemoryMonitorReportsReadFailures(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=TestCloudFunctionWorkerMemoryMonitorChildProcess")
	cmd.Env = append(os.Environ(), "HEXLM_MEMORY_MONITOR_CHILD=1")
	require.NoError(t, cmd.Start())

	worker, err := processpkg.NewProcess(int32(cmd.Process.Pid))
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		running, runningErr := worker.IsRunning()
		return runningErr == nil && running
	}, time.Second, 10*time.Millisecond)

	monitor := &cloudFunctionWorkerMemoryMonitor{
		process:    cmd.Process,
		worker:     worker,
		errorCh:    make(chan error, 1),
		exceededCh: make(chan struct{}, 1),
	}
	require.False(t, monitor.handleMemoryReadError(errors.New("memory read failed")))
	require.ErrorContains(t, <-monitor.errorCh, "读取云函数运行器内存: memory read failed")
	_ = cmd.Wait()
}

func TestCloudFunctionWorkerMemoryMonitorNotifiesOnlyOnce(t *testing.T) {
	monitor := &cloudFunctionWorkerMemoryMonitor{exceededCh: make(chan struct{}, 1)}
	monitor.notifyExceeded()
	monitor.notifyExceeded()

	select {
	case <-monitor.exceededCh:
	default:
		t.Fatal("memory limit notification was not delivered")
	}
	select {
	case <-monitor.exceededCh:
		t.Fatal("memory limit notification should be delivered only once")
	default:
	}
}

func TestCloudFunctionWorkerMemoryMonitorStopsWhenLimitIsExceeded(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=TestCloudFunctionWorkerMemoryMonitorChildProcess")
	cmd.Env = append(os.Environ(), "HEXLM_MEMORY_MONITOR_CHILD=1")
	require.NoError(t, cmd.Start())

	worker, err := processpkg.NewProcess(int32(cmd.Process.Pid))
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		running, runningErr := worker.IsRunning()
		return runningErr == nil && running
	}, time.Second, 10*time.Millisecond)

	monitor := &cloudFunctionWorkerMemoryMonitor{
		process:    cmd.Process,
		worker:     worker,
		limitBytes: 1,
		exceededCh: make(chan struct{}, 1),
		errorCh:    make(chan error, 1),
	}
	require.False(t, monitor.checkMemory())
	select {
	case <-monitor.exceededCh:
	case <-time.After(time.Second):
		t.Fatal("memory limit notification was not delivered")
	}
	_ = cmd.Wait()
}
