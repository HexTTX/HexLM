/******************************************************************************
 *  File: api/cloud_function_sandbox_test.go
 *  Description: Unit tests for cloud_function_sandbox module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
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
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestWriteCloudFunctionWorkerPayloadHonorsCancellation(t *testing.T) {
	reader, writer := io.Pipe()
	defer reader.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)
	go func() {
		done <- writeCloudFunctionWorkerPayload(ctx, writer, []byte("payload"))
	}()
	cancel()

	select {
	case err := <-done:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(time.Second):
		t.Fatal("canceled worker payload write did not return")
	}
}

func TestWriteCloudFunctionWorkerPayloadUnblocksWhenWorkerClosesInput(t *testing.T) {
	reader, writer := io.Pipe()
	require.NoError(t, reader.Close())

	done := make(chan error, 1)
	go func() {
		done <- writeCloudFunctionWorkerPayload(context.Background(), writer, []byte("payload"))
	}()

	select {
	case err := <-done:
		require.Error(t, err)
	case <-time.After(time.Second):
		t.Fatal("worker payload write remained blocked after reader exit")
	}
}

func TestCloudFunctionWorkerProcess(t *testing.T) {
	if os.Getenv(cloudFunctionWorkerTestEnv) != "1" {
		return
	}
	os.Exit(RunCloudFunctionWorker(os.Stdin, os.Stdout))
}

// Worker processes share the CI job's memory budget, so these tests run serially.
func TestExecuteCloudFunctionReturnsMainResult(t *testing.T) {
	result, err := executeCloudFunction(
		context.Background(),
		`function main(params) { return { ok: true, value: params.value }; }`,
		"javascript",
		map[string]interface{}{"value": "dragon"},
		1,
	)

	require.NoError(t, err)
	require.Equal(t, map[string]interface{}{"ok": true, "value": "dragon"}, result)
}

func TestExecuteCloudFunctionInterruptsInfiniteLoopOnTimeout(t *testing.T) {
	startedAt := time.Now()
	result, err := executeCloudFunction(
		context.Background(),
		`function main() { while (true) {} }`,
		"javascript",
		map[string]interface{}{},
		1,
	)

	require.Nil(t, result)
	require.Error(t, err)
	require.Contains(t, err.Error(), "执行超时")
	require.Less(t, time.Since(startedAt), 3*time.Second)
}

func TestExecuteCloudFunctionHonorsCanceledParentContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	startedAt := time.Now()

	result, err := executeCloudFunction(
		ctx,
		`function main() { while (true) {} }`,
		"javascript",
		map[string]interface{}{},
		30,
	)

	require.Nil(t, result)
	require.Error(t, err)
	require.Less(t, time.Since(startedAt), time.Second)
}

func TestExecuteCloudFunctionDoesNotExposeHostCapabilities(t *testing.T) {
	result, err := executeCloudFunction(
		context.Background(),
		`function main() {
			return {
				fetch: typeof fetch,
				require: typeof require,
				process: typeof process,
				Deno: typeof Deno,
				params: typeof params,
				console: typeof console
			};
		}`,
		"javascript",
		map[string]interface{}{},
		1,
	)

	require.NoError(t, err)
	require.Equal(t, map[string]interface{}{
		"fetch":   "undefined",
		"require": "undefined",
		"process": "undefined",
		"Deno":    "undefined",
		"params":  "object",
		"console": "object",
	}, result)
}

func TestExecuteCloudFunctionRejectsResourceLimitViolations(t *testing.T) {
	t.Parallel()

	largeCode := strings.Repeat("a", maxCloudFunctionCodeBytes+1)
	result, err := executeCloudFunction(context.Background(), largeCode, "javascript", nil, 1)
	require.Nil(t, result)
	require.Error(t, err)
	require.Contains(t, err.Error(), "代码体积超限")
	var resourceErr cloudFunctionResourceError
	require.True(t, errors.As(err, &resourceErr))
	require.Equal(t, "CLOUD_FUNCTION_CODE_SIZE_EXCEEDED", resourceErr.Code)

	result, err = executeCloudFunction(context.Background(), `function main() { return true; }`, "javascript", map[string]interface{}{
		"payload": strings.Repeat("x", maxCloudFunctionParamsBytes+1),
	}, 1)
	require.Nil(t, result)
	require.Error(t, err)
	require.Contains(t, err.Error(), "参数体积超限")
	require.True(t, errors.As(err, &resourceErr))
	require.Equal(t, "CLOUD_FUNCTION_PARAMS_SIZE_EXCEEDED", resourceErr.Code)

	result, err = executeCloudFunction(context.Background(), `function main() { return true; }`, "javascript", nil, maxCloudFunctionTimeoutSeconds+1)
	require.Nil(t, result)
	require.Error(t, err)
	require.Contains(t, err.Error(), "超时时间超限")
	require.True(t, errors.As(err, &resourceErr))
	require.Equal(t, "CLOUD_FUNCTION_TIMEOUT_EXCEEDED", resourceErr.Code)
}

func TestReviewCLD024CloudFunctionMemoryLimitRejectsLargeAllocation(t *testing.T) {
	result, err := executeCloudFunction(
		context.Background(),
		// Commit pages so the process limit is exercised instead of only reserving virtual address space.
		`function main() { const bytes = new Uint8Array(256 * 1024 * 1024); bytes.fill(1); return bytes.byteLength; }`,
		"javascript",
		map[string]interface{}{},
		5,
	)

	require.Nil(t, result)
	require.Error(t, err)
	var resourceErr cloudFunctionResourceError
	require.ErrorAs(t, err, &resourceErr)
	require.Equal(t, "CLOUD_FUNCTION_MEMORY_EXCEEDED", resourceErr.Code)
}

func TestCloudFunctionRunLimiterRejectsConcurrencyAndReleases(t *testing.T) {
	t.Parallel()

	limiter := newCloudFunctionRunLimiter()
	releaseOne, err := limiter.acquire("app-1", "fn-1")
	require.NoError(t, err)
	releaseTwo, err := limiter.acquire("app-1", "fn-1")
	require.NoError(t, err)

	releaseRejected, err := limiter.acquire("app-1", "fn-1")
	require.Nil(t, releaseRejected)
	require.Error(t, err)
	require.Contains(t, err.Error(), "云函数并发执行已达上限")
	var resourceErr cloudFunctionResourceError
	require.True(t, errors.As(err, &resourceErr))
	require.Equal(t, "CLOUD_FUNCTION_CONCURRENCY_EXCEEDED", resourceErr.Code)

	releaseOne()
	releaseThree, err := limiter.acquire("app-1", "fn-1")
	require.NoError(t, err)

	releaseTwo()
	releaseThree()
}

func TestCloudFunctionRunLimiterRejectsAppConcurrency(t *testing.T) {
	t.Parallel()

	limiter := newCloudFunctionRunLimiter()
	releases := make([]func(), 0, maxCloudAppConcurrency)
	for i := range maxCloudAppConcurrency {
		release, err := limiter.acquire("app-1", "fn-"+string(rune('a'+i)))
		require.NoError(t, err)
		releases = append(releases, release)
	}

	releaseRejected, err := limiter.acquire("app-1", "fn-overflow")
	require.Nil(t, releaseRejected)
	require.Error(t, err)
	require.Contains(t, err.Error(), "应用云函数并发执行已达上限")
	var resourceErr cloudFunctionResourceError
	require.True(t, errors.As(err, &resourceErr))
	require.Equal(t, "CLOUD_FUNCTION_APP_CONCURRENCY_EXCEEDED", resourceErr.Code)

	for _, release := range releases {
		release()
	}
	release, err := limiter.acquire("app-1", "fn-overflow")
	require.NoError(t, err)
	release()
}
