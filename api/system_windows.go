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
	"syscall"
	"time"
	"unsafe"
)

const (
	PDH_FMT_DOUBLE = 0x00000200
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

// PDH 查询句柄
var (
	pdhQuery   uintptr
	pdhCounter uintptr
	pdhInited  bool
)

// initPDH 初始化 PDH 查询
func initPDH() error {
	if pdhInited {
		return nil
	}

	// 打开查询
	ret, _, _ := pdhOpenQuery.Call(0, 0, uintptr(unsafe.Pointer(&pdhQuery))) // #nosec G103 -- Windows PDH API requires a pointer to receive the query handle
	if ret != 0 {
		return fmt.Errorf("PdhOpenQuery failed: %x", ret)
	}

	// 添加计数器：\Processor Information(_Total)\% Processor Utility
	// 这是与任务管理器对齐的关键路径，考虑了睿频等频率变化
	counterPath, _ := syscall.UTF16PtrFromString(`\Processor Information(_Total)\% Processor Utility`)
	ret, _, _ = pdhAddCounterW.Call(pdhQuery, uintptr(unsafe.Pointer(counterPath)), 0, uintptr(unsafe.Pointer(&pdhCounter))) // #nosec G103 -- Windows PDH API requires UTF-16 and counter-handle pointers
	if ret != 0 {
		closeRet, _, _ := pdhCloseQuery.Call(pdhQuery)
		if closeRet != 0 {
			return fmt.Errorf("PdhAddCounterW failed: %x; PdhCloseQuery failed: %x", ret, closeRet)
		}
		return fmt.Errorf("PdhAddCounterW failed: %x", ret)
	}

	// 首次采集建立基线（PDH 需要两次采集才能计算差值）
	ret, _, _ = pdhCollectQueryData.Call(pdhQuery)
	if ret != 0 {
		return fmt.Errorf("PdhCollectQueryData failed: %x", ret)
	}

	pdhInited = true
	return nil
}

// getWindowsCPUUsage 获取 CPU 使用率（与任务管理器对齐）
func getWindowsCPUUsage() (float64, error) {
	if !pdhInited {
		if err := initPDH(); err != nil {
			return 0, err
		}
		// 首次初始化后等待 1 秒再采集
		time.Sleep(time.Second)
	}

	// 采集数据
	ret, _, _ := pdhCollectQueryData.Call(pdhQuery)
	if ret != 0 {
		return 0, fmt.Errorf("PdhCollectQueryData failed: %x", ret)
	}

	// 获取格式化的双精度浮点数值
	var value PDH_FMT_COUNTERVALUE
	ret, _, _ = pdhGetFormattedCounterValue.Call(pdhCounter, PDH_FMT_DOUBLE, 0, uintptr(unsafe.Pointer(&value))) // #nosec G103 -- Windows PDH API writes the documented counter value struct
	if ret != 0 {
		return 0, fmt.Errorf("PdhGetFormattedCounterValue failed: %x", ret)
	}

	cpuPercent := value.DoubleValue

	// 限制在 0-100 范围内
	if cpuPercent < 0 {
		cpuPercent = 0
	}
	if cpuPercent > 100 {
		cpuPercent = 100
	}

	return cpuPercent, nil
}

// getLinuxCPUUsage 占位函数（Windows 平台）
func getLinuxCPUUsage() (float64, error) {
	return 0, fmt.Errorf("not supported on Windows platform")
}

// readLinuxMemInfo 占位函数（Windows 平台）
func readLinuxMemInfo() (*LinuxMemInfo, error) {
	return nil, nil
}
