/******************************************************************************
 *  File: database/core/load_monitor_test.go
 *  Description: Unit tests for load_monitor module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-30
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package core

import (
	"context"
	"math"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestSaturatingUint64ToInt64(t *testing.T) {
	require.Equal(t, int64(0), saturatingUint64ToInt64(0))
	require.Equal(t, int64(math.MaxInt64), saturatingUint64ToInt64(math.MaxInt64))
	require.Equal(t, int64(math.MaxInt64), saturatingUint64ToInt64(math.MaxInt64+1))
}

func TestNewLoadMonitorFallsBackForNonPositiveCheckInterval(t *testing.T) {
	for _, configured := range []time.Duration{0, -time.Second} {
		monitor := NewLoadMonitor(LoadMonitorConfig{CheckInterval: configured})
		require.Equal(t, defaultLoadMonitorCheckInterval, monitor.config.CheckInterval)
	}
}

func TestStartLoadMonitorTaskDoesNotPanicForInvalidCheckInterval(t *testing.T) {
	loadMonitorTaskMu.Lock()
	oldTask := loadMonitorTask
	loadMonitorTaskMu.Unlock()
	require.Nil(t, oldTask)

	oldMonitor := globalLoadMonitor
	globalLoadMonitor = NewLoadMonitor(DefaultLoadMonitorConfig())
	globalLoadMonitor.config.CheckInterval = 0
	t.Cleanup(func() {
		loadMonitorTaskMu.Lock()
		loadMonitorTask = oldTask
		loadMonitorTaskMu.Unlock()
		globalLoadMonitor = oldMonitor
	})

	StartLoadMonitorTask()
	StopLoadMonitorTask()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	require.NoError(t, WaitLoadMonitorTask(ctx))
}

func TestLoadLevelStringValues(t *testing.T) {
	require.Equal(t, "low", LoadLevelLow.String())
	require.Equal(t, "medium", LoadLevelMedium.String())
	require.Equal(t, "high", LoadLevelHigh.String())
	require.Equal(t, "critical", LoadLevelCritical.String())
	require.Equal(t, "unknown", LoadLevel(99).String())
}

func TestLoadMonitorCalculatesHighestLoadLevel(t *testing.T) {
	monitor := NewLoadMonitor(LoadMonitorConfig{
		MediumRequestThreshold:   2,
		HighRequestThreshold:     4,
		CriticalRequestThreshold: 6,
		MediumSessionThreshold:   10,
		HighSessionThreshold:     20,
		CriticalSessionThreshold: 30,
		MediumMemoryThreshold:    1 << 60,
		HighMemoryThreshold:      1 << 61,
		CriticalMemoryThreshold:  1 << 62,
		CheckInterval:            time.Second,
	})

	monitor.IncrementActiveRequests()
	monitor.IncrementActiveRequests()
	monitor.RecordRequest()
	monitor.RecordRequest()
	monitor.SetOnlineSessions(35)
	monitor.RecordResponseTime(100)
	monitor.Calculate()

	stats := monitor.GetStats()
	require.Equal(t, LoadLevelCritical, stats.Level)
	require.Equal(t, int64(2), stats.ActiveRequests)
	require.Equal(t, int64(35), stats.OnlineSessions)
	require.Greater(t, stats.AvgResponseTime, int64(0))
	require.NotZero(t, stats.LastCalculation)

	monitor.DecrementActiveRequests()
	require.Equal(t, int64(1), monitor.GetStats().ActiveRequests)
}

func TestHeartbeatManagerUsesLoadLevelAndBounds(t *testing.T) {
	oldGlobal := globalLoadMonitor
	globalLoadMonitor = NewLoadMonitor(LoadMonitorConfig{
		MediumRequestThreshold:   1,
		HighRequestThreshold:     2,
		CriticalRequestThreshold: 3,
		MediumSessionThreshold:   100,
		HighSessionThreshold:     200,
		CriticalSessionThreshold: 300,
		MediumMemoryThreshold:    1 << 60,
		HighMemoryThreshold:      1 << 61,
		CriticalMemoryThreshold:  1 << 62,
		CheckInterval:            time.Second,
	})
	loadMonitorOnce = sync.Once{}
	_ = GetLoadMonitor()
	globalLoadMonitor = NewLoadMonitor(LoadMonitorConfig{
		MediumRequestThreshold:   1,
		HighRequestThreshold:     2,
		CriticalRequestThreshold: 3,
		MediumSessionThreshold:   100,
		HighSessionThreshold:     200,
		CriticalSessionThreshold: 300,
		MediumMemoryThreshold:    1 << 60,
		HighMemoryThreshold:      1 << 61,
		CriticalMemoryThreshold:  1 << 62,
		CheckInterval:            time.Second,
	})
	t.Cleanup(func() {
		globalLoadMonitor = oldGlobal
		// 不保存/恢复 sync.Once 值（含 noCopy，拷贝触发 vet 警告并破坏互斥语义）；
		// 重置为新的 Once，让后续测试可重新初始化。
		loadMonitorOnce = sync.Once{}
	})

	GetLoadMonitor().IncrementActiveRequests()
	GetLoadMonitor().IncrementActiveRequests()
	GetLoadMonitor().Calculate()

	manager := NewHeartbeatManager(HeartbeatConfig{
		MinInterval:   30,
		MaxInterval:   300,
		MediumRatio:   1.5,
		HighRatio:     2,
		CriticalRatio: 3,
	})

	require.Equal(t, 120, manager.GetDynamicIntervalWithConfig(60, true, 30, 300))
	require.Equal(t, 60, manager.GetDynamicIntervalWithConfig(60, false, 30, 300))
	require.Equal(t, 90, manager.GetDynamicIntervalWithConfig(60, true, 30, 90))
	require.Equal(t, 2.0, manager.GetLoadRatio())
}
