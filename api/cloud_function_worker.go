/******************************************************************************
 *  File: api/cloud_function_worker.go
 *  Description: HTTP API handlers for cloud / worker, providing cloudFunctionWorkerRequest and related types
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-30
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
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"

	"github.com/dop251/goja"
)

const (
	cloudFunctionWorkerFlag        = "--cloud-function-worker"
	cloudFunctionWorkerTestEnv     = "HEXML_CLOUD_FUNCTION_WORKER"
	cloudFunctionWorkerCoverageEnv = "HEXML_CLOUD_FUNCTION_WORKER_COVERAGE"
	// Test subprocesses need headroom for the Go test runtime in addition to the production allocation budget.
	cloudFunctionWorkerTestBytes     = 96 * 1024 * 1024
	cloudFunctionWorkerCoverageBytes = 32 * 1024 * 1024
)

var cloudFunctionTestWorkerGate = make(chan struct{}, maxCloudFunctionConcurrency)

type cloudFunctionWorkerRequest struct {
	Code                string                 `json:"code"`
	Params              map[string]interface{} `json:"params"`
	TimeoutMilliseconds int64                  `json:"timeout_ms,omitempty"`
}

type cloudFunctionWorkerResponse struct {
	Result json.RawMessage `json:"result,omitempty"`
	Error  string          `json:"error,omitempty"`
}

// RunCloudFunctionWorker executes exactly one JavaScript invocation in an isolated process.
func RunCloudFunctionWorker(input io.Reader, output io.Writer) int {
	memoryLimit := cloudFunctionWorkerMemoryLimit()
	debug.SetMemoryLimit(int64(memoryLimit))
	if err := configureCloudFunctionWorkerMemoryLimit(memoryLimit); err != nil {
		return writeCloudFunctionWorkerResponse(output, cloudFunctionWorkerResponse{Error: "云函数运行器内存限制初始化失败"})
	}

	var request cloudFunctionWorkerRequest
	decoder := json.NewDecoder(io.LimitReader(input, int64(maxCloudFunctionCodeBytes+maxCloudFunctionParamsBytes+1024)))
	if err := decoder.Decode(&request); err != nil {
		return writeCloudFunctionWorkerResponse(output, cloudFunctionWorkerResponse{Error: "云函数运行器请求无效"})
	}

	workerContext, cancelWorker := context.WithCancel(context.Background())
	defer cancelWorker()
	if request.TimeoutMilliseconds > 0 {
		timeoutMilliseconds := request.TimeoutMilliseconds
		maxTimeoutMilliseconds := int64(maxCloudFunctionTimeoutSeconds) * 1000
		if timeoutMilliseconds > maxTimeoutMilliseconds {
			timeoutMilliseconds = maxTimeoutMilliseconds
		}
		var cancelTimeout context.CancelFunc
		workerContext, cancelTimeout = context.WithTimeout(workerContext, time.Duration(timeoutMilliseconds)*time.Millisecond)
		defer cancelTimeout()
	}
	result, err := executeJavaScriptInProcess(workerContext, request.Code, request.Params)
	if err != nil {
		return writeCloudFunctionWorkerResponse(output, cloudFunctionWorkerResponse{Error: err.Error()})
	}
	encodedResult, err := json.Marshal(result)
	if err != nil || len(encodedResult) > maxCloudFunctionResultBytes {
		return writeCloudFunctionWorkerResponse(output, cloudFunctionWorkerResponse{Error: "云函数结果体积超限"})
	}
	return writeCloudFunctionWorkerResponse(output, cloudFunctionWorkerResponse{Result: encodedResult})
}

func cloudFunctionWorkerMemoryLimit() int {
	memoryLimit := maxCloudFunctionMemoryBytes
	if os.Getenv(cloudFunctionWorkerTestEnv) == "1" {
		memoryLimit += cloudFunctionWorkerTestBytes
	}
	if os.Getenv(cloudFunctionWorkerCoverageEnv) == "1" {
		// Coverage workers are test subprocesses, so account for both runtimes.
		memoryLimit += cloudFunctionWorkerCoverageBytes
	}
	return memoryLimit
}

func writeCloudFunctionWorkerResponse(output io.Writer, response cloudFunctionWorkerResponse) int {
	encoded, err := json.Marshal(response)
	if err != nil || len(encoded) > maxCloudFunctionResultBytes+1024 {
		return 1
	}
	if _, err := output.Write(encoded); err != nil {
		return 1
	}
	return 0
}

// executeJavaScript executes user code outside the API process so one run cannot exhaust its heap.
func executeJavaScript(ctx context.Context, code string, params map[string]interface{}) (interface{}, error) {
	releaseTestWorker, err := acquireCloudFunctionTestWorker(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseTestWorker()

	payload, err := marshalCloudFunctionWorkerRequest(ctx, code, params)
	if err != nil {
		return nil, err
	}

	stdout, err := runCloudFunctionWorker(ctx, payload)
	if err != nil {
		return nil, err
	}
	return decodeCloudFunctionWorkerResponse(stdout)
}

func marshalCloudFunctionWorkerRequest(ctx context.Context, code string, params map[string]interface{}) ([]byte, error) {
	timeoutMilliseconds, err := cloudFunctionWorkerTimeoutMilliseconds(ctx)
	if err != nil {
		return nil, err
	}
	payload, err := json.Marshal(cloudFunctionWorkerRequest{
		Code:                code,
		Params:              params,
		TimeoutMilliseconds: timeoutMilliseconds,
	})
	if err != nil {
		return nil, fmt.Errorf("编码云函数运行器请求: %w", err)
	}
	return payload, nil
}

func cloudFunctionWorkerTimeoutMilliseconds(ctx context.Context) (int64, error) {
	deadline, ok := ctx.Deadline()
	if !ok {
		return 0, nil
	}
	remaining := time.Until(deadline)
	if remaining <= 0 {
		return 0, fmt.Errorf("执行错误: 执行超时")
	}
	timeoutMilliseconds := remaining.Milliseconds()
	if timeoutMilliseconds < 1 {
		return 1, nil
	}
	return timeoutMilliseconds, nil
}

func runCloudFunctionWorker(ctx context.Context, payload []byte) (*cloudFunctionLimitedBuffer, error) {
	command, err := newCloudFunctionWorkerCommand(ctx)
	if err != nil {
		return nil, err
	}
	stdinReader, stdinWriter := io.Pipe()
	defer func() { _ = stdinWriter.Close() }()
	command.Stdin = stdinReader
	stdout := &cloudFunctionLimitedBuffer{limit: maxCloudFunctionResultBytes + 1024}
	command.Stdout = stdout
	command.Stderr = io.Discard
	if err := command.Start(); err != nil {
		return nil, fmt.Errorf("启动云函数运行器: %w", err)
	}
	cleanup, err := limitCloudFunctionWorkerProcess(command.Process, maxCloudFunctionMemoryBytes)
	if err != nil {
		stopCloudFunctionWorker(command)
		return nil, fmt.Errorf("启动受限云函数运行器: %w", err)
	}
	defer cleanup()
	stopMemoryMonitor, memoryExceeded, memoryMonitorErr, err := startCloudFunctionWorkerMemoryMonitor(command.Process, maxCloudFunctionMemoryBytes)
	if err != nil {
		stopCloudFunctionWorker(command)
		return nil, fmt.Errorf("启动云函数运行器内存监控: %w", err)
	}
	defer stopMemoryMonitor()
	if err := writeCloudFunctionWorkerPayload(ctx, stdinWriter, payload); err != nil {
		stopCloudFunctionWorker(command)
		if ctx.Err() != nil {
			return nil, cloudFunctionWorkerContextError(ctx)
		}
		return nil, fmt.Errorf("发送云函数运行器请求: %w", err)
	}

	err = command.Wait()
	select {
	case <-memoryExceeded:
		return nil, newCloudFunctionResourceError("CLOUD_FUNCTION_MEMORY_EXCEEDED", "云函数内存超限")
	case monitorErr := <-memoryMonitorErr:
		return nil, newCloudFunctionResourceError("CLOUD_FUNCTION_MEMORY_LIMIT_UNAVAILABLE", monitorErr.Error())
	default:
	}
	if ctx.Err() != nil {
		return nil, cloudFunctionWorkerContextError(ctx)
	}
	if err != nil || stdout.exceeded {
		return nil, newCloudFunctionResourceError("CLOUD_FUNCTION_MEMORY_EXCEEDED", "云函数内存超限")
	}
	return stdout, nil
}

// writeCloudFunctionWorkerPayload writes through the pipe without allowing a
// blocked worker stdin to outlive the request context. Closing the writer on
// cancellation also unblocks the producer goroutine when the worker stopped
// reading before consuming the complete payload.
func writeCloudFunctionWorkerPayload(ctx context.Context, writer *io.PipeWriter, payload []byte) error {
	if writer == nil {
		return errors.New("云函数运行器输入管道无效")
	}
	writeDone := make(chan error, 1)
	go func() {
		_, err := writer.Write(payload)
		if err == nil {
			err = writer.Close()
		} else {
			_ = writer.CloseWithError(err)
		}
		writeDone <- err
	}()

	select {
	case err := <-writeDone:
		return err
	case <-ctx.Done():
		_ = writer.CloseWithError(ctx.Err())
		// io.Pipe guarantees that CloseWithError unblocks an in-flight Write.
		<-writeDone
		return ctx.Err()
	}
}

func cloudFunctionWorkerContextError(ctx context.Context) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return fmt.Errorf("执行错误: 执行超时")
	}
	if errors.Is(ctx.Err(), context.Canceled) {
		return fmt.Errorf("执行错误: 请求已取消")
	}
	return fmt.Errorf("执行错误: 请求已取消")
}

func stopCloudFunctionWorker(command *exec.Cmd) {
	_ = command.Process.Kill()
	_ = command.Wait()
}

func decodeCloudFunctionWorkerResponse(stdout *cloudFunctionLimitedBuffer) (interface{}, error) {
	var response cloudFunctionWorkerResponse
	if err := json.Unmarshal(stdout.Bytes(), &response); err != nil {
		return nil, newCloudFunctionResourceError("CLOUD_FUNCTION_MEMORY_EXCEEDED", "云函数运行器未返回有效结果")
	}
	if response.Error != "" {
		return nil, errors.New(response.Error)
	}
	if len(response.Result) == 0 {
		return nil, errors.New("云函数运行器未返回结果")
	}
	var result interface{}
	if err := json.Unmarshal(response.Result, &result); err != nil {
		return nil, errors.New("云函数运行器返回结果无效")
	}
	return result, nil
}

func acquireCloudFunctionTestWorker(ctx context.Context) (func(), error) {
	executable, err := os.Executable()
	if err != nil {
		return func() {
			// Executable lookup failed before the test gate was acquired, so there is no token to release.
		}, nil
	}
	base := strings.ToLower(filepath.Base(executable))
	if !strings.HasSuffix(base, ".test") && !strings.HasSuffix(base, ".test.exe") {
		return func() {
			// Production workers bypass the test-only gate, so this callback has no token to release.
		}, nil
	}
	select {
	case cloudFunctionTestWorkerGate <- struct{}{}:
		return func() { <-cloudFunctionTestWorkerGate }, nil
	case <-ctx.Done():
		return nil, fmt.Errorf("执行错误: 执行超时")
	}
}

func newCloudFunctionWorkerCommand(ctx context.Context) (*exec.Cmd, error) {
	executable, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("定位云函数运行器: %w", err)
	}
	base := strings.ToLower(filepath.Base(executable))
	if strings.HasSuffix(base, ".test") || strings.HasSuffix(base, ".test.exe") {
		command := exec.CommandContext(ctx, executable, "-test.run=^TestCloudFunctionWorkerProcess$") // #nosec G204 -- executable is the current test process from os.Executable, never user input.
		command.Env = append(os.Environ(), cloudFunctionWorkerTestEnv+"=1")
		return command, nil
	}
	return exec.CommandContext(ctx, executable, cloudFunctionWorkerFlag), nil // #nosec G204 -- executable is the current service process from os.Executable, never user input.
}

type cloudFunctionLimitedBuffer struct {
	bytes.Buffer
	limit    int
	exceeded bool
}

func (buffer *cloudFunctionLimitedBuffer) Write(data []byte) (int, error) {
	if buffer.Len()+len(data) > buffer.limit {
		buffer.exceeded = true
		return 0, errors.New("cloud function worker output limit exceeded")
	}
	return buffer.Buffer.Write(data)
}

func executeJavaScriptInProcess(ctx context.Context, code string, params map[string]interface{}) (interface{}, error) {
	vm := goja.New()

	go func() {
		<-ctx.Done()
		vm.Interrupt("执行超时")
	}()

	if params != nil {
		if err := vm.Set("params", params); err != nil {
			return nil, fmt.Errorf("set JavaScript params: %w", err)
		}
	}

	console := vm.NewObject()
	if err := console.Set("log", func(call goja.FunctionCall) goja.Value {
		return goja.Undefined()
	}); err != nil {
		return nil, fmt.Errorf("set JavaScript console log: %w", err)
	}
	if err := vm.Set("console", console); err != nil {
		return nil, fmt.Errorf("set JavaScript console: %w", err)
	}

	wrappedCode := fmt.Sprintf(`
		(function() {
			%s
			if (typeof main === 'function') {
				return main(params);
			}
			return null;
		})()
	`, code)
	val, err := vm.RunString(wrappedCode)
	if err != nil {
		return nil, fmt.Errorf("执行错误: %v", err)
	}
	return val.Export(), nil
}
