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
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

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
