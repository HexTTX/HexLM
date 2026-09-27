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
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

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
