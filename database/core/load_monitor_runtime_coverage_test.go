/******************************************************************************
 *  File: database/core/load_monitor_runtime_coverage_test.go
 *  Description: Supplementary coverage tests for load_monitor_runtime
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-26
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
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func setLoadMonitorLevelForRuntimeCoverage(t *testing.T, level LoadLevel) {
	t.Helper()
	oldMonitor := globalLoadMonitor
	loadMonitorOnce = sync.Once{}
	loadMonitorOnce.Do(func() {})
	globalLoadMonitor = NewLoadMonitor(DefaultLoadMonitorConfig())
	globalLoadMonitor.currentLevel = level
	t.Cleanup(func() {
		globalLoadMonitor = oldMonitor
		loadMonitorOnce = sync.Once{}
	})
}

func TestHeartbeatManagerRuntimeIntervalsFollowLoadAndBounds(t *testing.T) {
	for _, testCase := range []struct {
		name          string
		level         LoadLevel
		wantRatio     float64
		wantInterval  int
		wantIntervals map[uint]int
	}{
		{
			name:          "low load",
			level:         LoadLevelLow,
			wantRatio:     1,
			wantInterval:  60,
			wantIntervals: map[uint]int{1: 60, 2: 30, 3: 200},
		},
		{
			name:          "medium load",
			level:         LoadLevelMedium,
			wantRatio:     1.5,
			wantInterval:  90,
			wantIntervals: map[uint]int{1: 90, 2: 30, 3: 200},
		},
		{
			name:          "high load",
			level:         LoadLevelHigh,
			wantRatio:     2,
			wantInterval:  120,
			wantIntervals: map[uint]int{1: 120, 2: 30, 3: 200},
		},
		{
			name:          "critical load",
			level:         LoadLevelCritical,
			wantRatio:     3,
			wantInterval:  180,
			wantIntervals: map[uint]int{1: 180, 2: 30, 3: 200},
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			setLoadMonitorLevelForRuntimeCoverage(t, testCase.level)
			manager := NewHeartbeatManager(HeartbeatConfig{
				MinInterval:   30,
				MaxInterval:   200,
				MediumRatio:   1.5,
				HighRatio:     2,
				CriticalRatio: 3,
			})
			manager.baseIntervals = map[uint]int{1: 60, 2: 5, 3: 500}

			require.Equal(t, testCase.wantRatio, manager.GetLoadRatio())
			require.Equal(t, testCase.wantInterval, manager.GetDynamicIntervalWithConfig(60, true, 0, 0))
			require.Equal(t, 60, manager.GetDynamicIntervalWithConfig(60, false, 30, 200))
			require.Equal(t, 30, manager.GetDynamicIntervalWithConfig(0, true, 30, 30))

			manager.UpdateAllIntervals()
			require.Equal(t, testCase.wantIntervals, manager.appIntervals)
		})
	}
}

func TestLoadMonitorTaskWaitsForStopAndContext(t *testing.T) {
	loadMonitorTaskMu.Lock()
	oldTask := loadMonitorTask
	loadMonitorTask = nil
	loadMonitorTaskMu.Unlock()
	t.Cleanup(func() {
		StopLoadMonitorTask()
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		require.NoError(t, WaitLoadMonitorTask(ctx))

		loadMonitorTaskMu.Lock()
		loadMonitorTask = oldTask
		loadMonitorTaskMu.Unlock()
	})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	require.NoError(t, WaitLoadMonitorTask(ctx))

	StartLoadMonitorTask()
	require.ErrorIs(t, WaitLoadMonitorTask(ctx), context.Canceled)
	StopLoadMonitorTask()
	completed, completedCancel := context.WithTimeout(context.Background(), time.Second)
	defer completedCancel()
	require.NoError(t, WaitLoadMonitorTask(completed))
}
