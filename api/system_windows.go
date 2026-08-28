//go:build windows

/******************************************************************************
 *  File: api/system_windows.go
 *  Description: HTTP API handlers for system, providing PDH_FMT_COUNTERVALUE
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
	"fmt"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

func updateSystemMetrics() {
	// Windows: 使用 GetSystemTimes API（与 gopsutil/任务管理器一致）。
	if cpuVal, err := getWindowsCPUUsage(); err == nil {
		cacheCPUPercent(cpuVal)
	}
	time.Sleep(time.Second)
}

// readLinuxMemInfo is kept for cross-platform tests that exercise the
// unsupported-platform fallback explicitly.
func readLinuxMemInfo() (*LinuxMemInfo, error) {
	return nil, fmt.Errorf("not supported on Windows platform")
}

const (
	PDH_FMT_DOUBLE         = 0x00000200
	PDH_CSTATUS_VALID_DATA = 0x00000000
	PDH_CSTATUS_NEW_DATA   = 0x00000001
)

// PDH_FMT_COUNTERVALUE 结构
type PDH_FMT_COUNTERVALUE struct {
	CStatus     uint32
	_           [4]byte // padding
	DoubleValue float64
}

// Windows PDH DLL
var (
	pdh                         = syscall.NewLazyDLL("pdh.dll")
	pdhOpenQuery                = pdh.NewProc("PdhOpenQueryW")
	pdhAddCounterW              = pdh.NewProc("PdhAddCounterW") // 使用本地化版本，与 Python win32pdh.AddCounter 一致
	pdhCollectQueryData         = pdh.NewProc("PdhCollectQueryData")
	pdhGetFormattedCounterValue = pdh.NewProc("PdhGetFormattedCounterValue")
	pdhCloseQuery               = pdh.NewProc("PdhCloseQuery")
)

type pdhCall func(...uintptr) (uintptr, uintptr, error)
type pdhOpenQueryCall func(dataSource, userData uintptr, query *uintptr) (uintptr, uintptr, error)
type pdhAddCounterCall func(query uintptr, path *uint16, userData uintptr, counter *uintptr) (uintptr, uintptr, error)
type pdhFormattedValueCall func(counter, format, userData uintptr, value *PDH_FMT_COUNTERVALUE) (uintptr, uintptr, error)

type windowsPDHCalls struct {
	openQuery      pdhOpenQueryCall
	addCounter     pdhAddCounterCall
	collectData    pdhCall
	formattedValue pdhFormattedValueCall
	closeQuery     pdhCall
}

type windowsPDHClient struct {
	calls   windowsPDHCalls
	query   uintptr
	counter uintptr
	inited  bool
}

func newWindowsPDHClient(calls windowsPDHCalls) *windowsPDHClient {
	return &windowsPDHClient{calls: calls}
}

var (
	defaultWindowsPDH = newWindowsPDHClient(windowsPDHCalls{
		openQuery: func(dataSource, userData uintptr, query *uintptr) (uintptr, uintptr, error) {
			return pdhOpenQuery.Call(dataSource, userData, uintptr(unsafe.Pointer(query))) // #nosec G103 -- Windows PDH API requires a pointer to receive the query handle
		},
		addCounter: func(query uintptr, path *uint16, userData uintptr, counter *uintptr) (uintptr, uintptr, error) {
			return pdhAddCounterW.Call(query, uintptr(unsafe.Pointer(path)), userData, uintptr(unsafe.Pointer(counter))) // #nosec G103 -- Windows PDH API requires UTF-16 and counter-handle pointers
		},
		collectData: pdhCollectQueryData.Call,
		formattedValue: func(counter, format, userData uintptr, value *PDH_FMT_COUNTERVALUE) (uintptr, uintptr, error) {
			return pdhGetFormattedCounterValue.Call(counter, format, userData, uintptr(unsafe.Pointer(value))) // #nosec G103 -- Windows PDH writes the documented counter value struct
		},
		closeQuery: pdhCloseQuery.Call,
	})
	windowsPDHMu sync.Mutex
)

// initPDH initializes the shared PDH query.
func initPDH() error {
	windowsPDHMu.Lock()
	defer windowsPDHMu.Unlock()
	return defaultWindowsPDH.init()
}

func (client *windowsPDHClient) init() error {
	if client.inited {
		return nil
	}

	ret, _, _ := client.calls.openQuery(0, 0, &client.query)
	if ret != 0 {
		client.reset()
		return fmt.Errorf("PdhOpenQuery failed: %x", ret)
	}

	// 添加计数器：\Processor Information(_Total)\% Processor Utility
	// 这是与任务管理器对齐的关键路径，考虑了睿频等频率变化
	counterPath, _ := syscall.UTF16PtrFromString(`\Processor Information(_Total)\% Processor Utility`)
	ret, _, _ = client.calls.addCounter(client.query, counterPath, 0, &client.counter)
	if ret != 0 {
		return client.closeAfterInitFailure("PdhAddCounterW", ret)
	}

	// 首次采集建立基线（PDH 需要两次采集才能计算差值）
	ret, _, _ = client.calls.collectData(client.query)
	if ret != 0 {
		return client.closeAfterInitFailure("PdhCollectQueryData", ret)
	}

	client.inited = true
	return nil
}

func (client *windowsPDHClient) closeAfterInitFailure(operation string, operationResult uintptr) error {
	closeErr := client.close()
	if closeErr != nil {
		return fmt.Errorf("%s failed: %x; %w", operation, operationResult, closeErr)
	}
	return fmt.Errorf("%s failed: %x", operation, operationResult)
}

func (client *windowsPDHClient) close() error {
	query := client.query
	client.reset()
	if query == 0 {
		return nil
	}
	ret, _, _ := client.calls.closeQuery(query)
	if ret != 0 {
		return fmt.Errorf("PdhCloseQuery failed: %x", ret)
	}
	return nil
}

func (client *windowsPDHClient) reset() {
	client.query = 0
	client.counter = 0
	client.inited = false
}

func (client *windowsPDHClient) collectCPUUsage() (float64, error) {
	ret, _, _ := client.calls.collectData(client.query)
	if ret != 0 {
		return 0, fmt.Errorf("PdhCollectQueryData failed: %x", ret)
	}

	var value PDH_FMT_COUNTERVALUE
	ret, _, _ = client.calls.formattedValue(client.counter, PDH_FMT_DOUBLE, 0, &value)
	if ret != 0 {
		return 0, fmt.Errorf("PdhGetFormattedCounterValue failed: %x", ret)
	}
	if !isValidPDHCounterStatus(value.CStatus) {
		return 0, fmt.Errorf("PdhGetFormattedCounterValue returned invalid counter status: %x", value.CStatus)
	}

	cpuPercent := value.DoubleValue
	if cpuPercent < 0 {
		cpuPercent = 0
	}
	if cpuPercent > 100 {
		cpuPercent = 100
	}
	return cpuPercent, nil
}

func isValidPDHCounterStatus(status uint32) bool {
	return status == PDH_CSTATUS_VALID_DATA || status == PDH_CSTATUS_NEW_DATA
}

// getWindowsCPUUsage 获取 CPU 使用率（与任务管理器对齐）
func getWindowsCPUUsage() (float64, error) {
	windowsPDHMu.Lock()
	initialized := false
	if !defaultWindowsPDH.inited {
		if err := defaultWindowsPDH.init(); err != nil {
			windowsPDHMu.Unlock()
			return 0, err
		}
		initialized = true
	}
	windowsPDHMu.Unlock()

	if initialized {
		// 首次初始化后等待 1 秒再采集。
		time.Sleep(time.Second)
	}

	windowsPDHMu.Lock()
	defer windowsPDHMu.Unlock()
	return defaultWindowsPDH.collectCPUUsage()
}
