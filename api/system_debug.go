/******************************************************************************
 *  File: api/system_debug.go
 *  Description: HTTP API handlers for system / debugging, exposing GetSystemDebug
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
	"math"
	"net/http"
	"os"
	"runtime"

	"github.com/gin-gonic/gin"
	"github.com/shirou/gopsutil/v3/disk"
	"github.com/shirou/gopsutil/v3/mem"
	"github.com/shirou/gopsutil/v3/process"
)

func GetSystemDebug(c *gin.Context) {
	pid, validPID := normalizeProcessID(os.Getpid())
	var proc *process.Process
	if validPID {
		proc, _ = process.NewProcess(pid)
	}

	metricsMutex.RLock()
	result := gin.H{
		"platform":  runtime.GOOS,
		"arch":      runtime.GOARCH,
		"isWindows": isWindows,
		"pid":       pid,
		"numCPU":    runtime.NumCPU(),
		"cachedCPU": round2(cachedCPUPercent),
		"goroutine": runtime.NumGoroutine(),
	}
	metricsMutex.RUnlock()

	// 内存信息（Windows 下使用 VirtualMemory 获取物理内存）
	if memInfo, err := mem.VirtualMemory(); err == nil {
		result["memory"] = gin.H{
			"total_bytes":  memInfo.Total,                  // 物理内存总量（字节）
			"used_bytes":   memInfo.Used,                   // 已用内存（字节）
			"available":    formatBytes(memInfo.Available), // 可用内存
			"used_gb":      round2(float64(memInfo.Used) / 1024 / 1024 / 1024),
			"total_gb":     round2(float64(memInfo.Total) / 1024 / 1024 / 1024),
			"percent":      round2(memInfo.UsedPercent),
			"used_percent": round2(float64(memInfo.Used) / float64(memInfo.Total) * 100), // 手动计算百分比
		}
	}

	// 磁盘信息
	diskPath := getDiskPath()
	if diskInfo, err := disk.Usage(diskPath); err == nil {
		result["disk"] = gin.H{
			"path":     diskPath,
			"used_gb":  round2(float64(diskInfo.Used) / 1024 / 1024 / 1024),
			"total_gb": round2(float64(diskInfo.Total) / 1024 / 1024 / 1024),
			"percent":  round2(diskInfo.UsedPercent),
		}
	}

	// 进程内存
	if proc != nil {
		if memInfo, err := proc.MemoryInfo(); err == nil {
			result["process_memory_mb"] = round2(float64(memInfo.RSS) / 1024 / 1024)
		}
	}

	c.JSON(http.StatusOK, result)
}

func normalizeProcessID(pid int) (int32, bool) {
	if pid < 0 || int64(pid) > math.MaxInt32 {
		return 0, false
	}
	return int32(pid), true
}
