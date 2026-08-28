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
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const cloudFunctionWorkerProtocolChildEnv = "HEXML_CLOUD_FUNCTION_WORKER_PROTOCOL_CHILD"

type cloudFunctionWorkerFailingWriter struct{}

func (cloudFunctionWorkerFailingWriter) Write([]byte) (int, error) {
	return 0, errors.New("write failed")
}

func TestWriteCloudFunctionWorkerPayloadHonorsCancellation(t *testing.T) {
	reader, writer := io.Pipe()
	defer func() { _ = reader.Close() }()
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

func TestCloudFunctionWorkerProtocolProcess(t *testing.T) {
	if os.Getenv(cloudFunctionWorkerProtocolChildEnv) != "1" {
		return
	}
	os.Exit(RunCloudFunctionWorker(os.Stdin, os.Stdout))
}

func TestRunCloudFunctionWorkerReturnsProtocolResponses(t *testing.T) {
	testCases := []struct {
		name      string
		input     []byte
		wantError string
		wantValue interface{}
	}{
		{
			name:      "rejects invalid request",
			input:     []byte(`{"code":`),
			wantError: "云函数运行器请求无效",
		},
		{
			name: "caps timeout while preserving successful response",
			input: mustMarshalCloudFunctionWorkerRequest(t, cloudFunctionWorkerRequest{
				Code:                `function main(params) { return { value: params.value }; }`,
				Params:              map[string]interface{}{"value": "ok"},
				TimeoutMilliseconds: int64(maxCloudFunctionTimeoutSeconds)*1000 + 1,
			}),
			wantValue: map[string]interface{}{"value": "ok"},
		},
		{
			name: "returns runtime errors",
			input: mustMarshalCloudFunctionWorkerRequest(t, cloudFunctionWorkerRequest{
				Code: `function main() { throw new Error("boom"); }`,
			}),
			wantError: "执行错误",
		},
		{
			name: "rejects oversized result",
			input: mustMarshalCloudFunctionWorkerRequest(t, cloudFunctionWorkerRequest{
				Code:   fmt.Sprintf(`function main() { return "x".repeat(%d); }`, maxCloudFunctionResultBytes),
				Params: map[string]interface{}{},
			}),
			wantError: "云函数结果体积超限",
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			response := runCloudFunctionWorkerProtocol(t, testCase.input)
			if testCase.wantError != "" {
				require.Contains(t, response.Error, testCase.wantError)
				require.Empty(t, response.Result)
				return
			}

			require.Empty(t, response.Error)
			var value interface{}
			require.NoError(t, json.Unmarshal(response.Result, &value))
			require.Equal(t, testCase.wantValue, value)
		})
	}
}

func TestCloudFunctionWorkerResponseAndDecodeBoundaries(t *testing.T) {
	var output bytes.Buffer
	require.Equal(t, 0, writeCloudFunctionWorkerResponse(&output, cloudFunctionWorkerResponse{Result: json.RawMessage(`{"ok":true}`)}))
	value, err := decodeCloudFunctionWorkerResponse(&cloudFunctionLimitedBuffer{Buffer: output})
	require.NoError(t, err)
	require.Equal(t, map[string]interface{}{"ok": true}, value)

	require.Equal(t, 1, writeCloudFunctionWorkerResponse(cloudFunctionWorkerFailingWriter{}, cloudFunctionWorkerResponse{Result: json.RawMessage(`true`)}))
	require.Equal(t, 1, writeCloudFunctionWorkerResponse(io.Discard, cloudFunctionWorkerResponse{Result: json.RawMessage(`"` + strings.Repeat("x", maxCloudFunctionResultBytes+1024) + `"`)}))

	for _, testCase := range []struct {
		name     string
		response cloudFunctionLimitedBuffer
		want     string
	}{
		{name: "invalid JSON", response: cloudFunctionLimitedBuffer{Buffer: *bytes.NewBufferString(`{`)}, want: "未返回有效结果"},
		{name: "worker error", response: cloudFunctionLimitedBuffer{Buffer: *bytes.NewBufferString(`{"error":"worker failed"}`)}, want: "worker failed"},
		{name: "missing result", response: cloudFunctionLimitedBuffer{Buffer: *bytes.NewBufferString(`{}`)}, want: "未返回结果"},
		{name: "malformed response", response: cloudFunctionLimitedBuffer{Buffer: *bytes.NewBufferString(`{"result":{}`)}, want: "未返回有效结果"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			value, err := decodeCloudFunctionWorkerResponse(&testCase.response)
			require.Nil(t, value)
			require.ErrorContains(t, err, testCase.want)
		})
	}
}

func TestCloudFunctionWorkerContextErrors(t *testing.T) {
	timedOut, cancelTimeout := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancelTimeout()
	require.ErrorContains(t, cloudFunctionWorkerContextError(timedOut), "执行超时")

	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	require.ErrorContains(t, cloudFunctionWorkerContextError(canceled), "请求已取消")
	require.ErrorContains(t, cloudFunctionWorkerContextError(context.Background()), "请求已取消")
}

func TestCloudFunctionWorkerRequestAndDeadlineBoundaries(t *testing.T) {
	timeoutMilliseconds, err := cloudFunctionWorkerTimeoutMilliseconds(context.Background())
	require.NoError(t, err)
	require.Zero(t, timeoutMilliseconds)

	deadlineContext, cancelDeadline := context.WithTimeout(context.Background(), time.Second)
	defer cancelDeadline()
	timeoutMilliseconds, err = cloudFunctionWorkerTimeoutMilliseconds(deadlineContext)
	require.NoError(t, err)
	require.Positive(t, timeoutMilliseconds)
	require.LessOrEqual(t, timeoutMilliseconds, int64(time.Second/time.Millisecond))

	expiredContext, cancelExpired := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancelExpired()
	_, err = cloudFunctionWorkerTimeoutMilliseconds(expiredContext)
	require.ErrorContains(t, err, "执行超时")

	payload, err := marshalCloudFunctionWorkerRequest(deadlineContext, `function main() { return params.value; }`, map[string]interface{}{"value": "ok"})
	require.NoError(t, err)
	var request cloudFunctionWorkerRequest
	require.NoError(t, json.Unmarshal(payload, &request))
	require.Equal(t, `function main() { return params.value; }`, request.Code)
	require.Equal(t, map[string]interface{}{"value": "ok"}, request.Params)
	require.Positive(t, request.TimeoutMilliseconds)

	_, err = marshalCloudFunctionWorkerRequest(context.Background(), `function main() { return null; }`, map[string]interface{}{"value": math.NaN()})
	require.ErrorContains(t, err, "编码云函数运行器请求")
}

func TestWriteCloudFunctionWorkerPayloadCompletesForActiveWorker(t *testing.T) {
	reader, writer := io.Pipe()
	readDone := make(chan []byte, 1)
	readErr := make(chan error, 1)
	go func() {
		payload, err := io.ReadAll(reader)
		if err != nil {
			readErr <- err
			return
		}
		readDone <- payload
	}()

	require.NoError(t, writeCloudFunctionWorkerPayload(context.Background(), writer, []byte("payload")))
	select {
	case err := <-readErr:
		require.NoError(t, err)
	case payload := <-readDone:
		require.Equal(t, []byte("payload"), payload)
	case <-time.After(time.Second):
		t.Fatal("worker did not receive payload")
	}
}

func TestCloudFunctionLimitedBufferPreservesBoundary(t *testing.T) {
	buffer := &cloudFunctionLimitedBuffer{limit: 4}
	written, err := buffer.Write([]byte("test"))
	require.NoError(t, err)
	require.Equal(t, 4, written)
	require.False(t, buffer.exceeded)

	written, err = buffer.Write([]byte("!"))
	require.Zero(t, written)
	require.ErrorContains(t, err, "output limit exceeded")
	require.True(t, buffer.exceeded)
	require.Equal(t, "test", buffer.String())
}

func TestCloudFunctionWorkerInProcessExecutionBoundaries(t *testing.T) {
	successContext, cancelSuccess := context.WithCancel(context.Background())
	result, err := executeJavaScriptInProcess(successContext, `function main(params) { console.log(params.value); return { value: params.value }; }`, map[string]interface{}{"value": "ok"})
	cancelSuccess()
	require.NoError(t, err)
	require.Equal(t, map[string]interface{}{"value": "ok"}, result)

	errorContext, cancelError := context.WithCancel(context.Background())
	_, err = executeJavaScriptInProcess(errorContext, `function main() { throw new Error("boom"); }`, map[string]interface{}{})
	cancelError()
	require.ErrorContains(t, err, "执行错误")

	timeoutContext, cancelTimeout := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancelTimeout()
	startedAt := time.Now()
	_, err = executeJavaScriptInProcess(timeoutContext, `function main() { while (true) {} }`, map[string]interface{}{})
	require.ErrorContains(t, err, "执行错误")
	require.Less(t, time.Since(startedAt), time.Second)
}

func TestCloudFunctionWorkerUsesCurrentTestExecutable(t *testing.T) {
	release, err := acquireCloudFunctionTestWorker(context.Background())
	require.NoError(t, err)
	defer release()

	command, err := newCloudFunctionWorkerCommand(context.Background())
	require.NoError(t, err)
	require.Contains(t, command.Args, "-test.run=^TestCloudFunctionWorkerProcess$")
	require.Contains(t, command.Env, cloudFunctionWorkerTestEnv+"=1")
}

func mustMarshalCloudFunctionWorkerRequest(t *testing.T, request cloudFunctionWorkerRequest) []byte {
	t.Helper()
	payload, err := json.Marshal(request)
	require.NoError(t, err)
	return payload
}

func runCloudFunctionWorkerProtocol(t *testing.T, input []byte) cloudFunctionWorkerResponse {
	t.Helper()
	command := exec.Command(os.Args[0], "-test.run=^TestCloudFunctionWorkerProtocolProcess$")
	command.Env = append(
		os.Environ(),
		cloudFunctionWorkerProtocolChildEnv+"=1",
		cloudFunctionWorkerTestEnv+"=1",
		cloudFunctionWorkerCoverageEnv+"=1",
	)
	command.Stdin = bytes.NewReader(input)
	var output bytes.Buffer
	command.Stdout = &output
	command.Stderr = io.Discard
	require.NoError(t, command.Run())

	var response cloudFunctionWorkerResponse
	require.NoError(t, json.Unmarshal(output.Bytes(), &response), "worker output: %s", output.String())
	return response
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
