//go:build linux

/******************************************************************************
 *  File: api/system_linux.go
 *  Description: HTTP API handlers for system, with helper functions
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
	"os"
	"strconv"
	"strings"
	"time"
)

// readLinuxCPUTimes 从 /proc/stat 读取 CPU 时间片
func readLinuxCPUTimes() (*LinuxCPUTimes, error) {
	data, err := os.ReadFile("/proc/stat")
	if err != nil {
		return nil, err
	}
	return parseLinuxCPUTimes(data)
}

func parseLinuxCPUTimes(data []byte) (*LinuxCPUTimes, error) {
	lines := strings.Split(string(data), "\n")
	for _, line := range lines {
		if strings.HasPrefix(line, "cpu ") {
			fields := strings.Fields(line)
			if len(fields) < 8 {
				return nil, fmt.Errorf("invalid /proc/stat format")
			}

			times := &LinuxCPUTimes{}
			values := []*uint64{&times.User, &times.Nice, &times.System, &times.Idle, &times.IOWait, &times.IRQ, &times.SoftIRQ}
			labels := []string{"user", "nice", "system", "idle", "iowait", "irq", "softirq"}
			for i, target := range values {
				value, err := strconv.ParseUint(fields[i+1], 10, 64)
				if err != nil {
					return nil, fmt.Errorf("parse /proc/stat %s counter: %w", labels[i], err)
				}
				*target = value
			}
			if len(fields) >= 9 {
				steal, err := strconv.ParseUint(fields[8], 10, 64)
				if err != nil {
					return nil, fmt.Errorf("parse /proc/stat steal counter: %w", err)
				}
				times.Steal = steal
			}
			times.Total = times.User + times.Nice + times.System + times.Idle + times.IOWait + times.IRQ + times.SoftIRQ + times.Steal

			return times, nil
		}
	}

	return nil, fmt.Errorf("cpu line not found in /proc/stat")
}

// getLinuxCPUUsage 计算 Linux CPU 使用率（1秒采样间隔）
// 公式: CPU% = 100 * ((Total_t2 - Total_t1) - (Idle_t2 - Idle_t1)) / (Total_t2 - Total_t1)
func getLinuxCPUUsage() (float64, error) {
	// 第一次采样
	t1, err := readLinuxCPUTimes()
	if err != nil {
		return 0, err
	}

	// 等待 1 秒
	time.Sleep(time.Second)

	// 第二次采样
	t2, err := readLinuxCPUTimes()
	if err != nil {
		return 0, err
	}

	// 计算差值
	return calculateLinuxCPUUsage(t1, t2)
}

func calculateLinuxCPUUsage(t1, t2 *LinuxCPUTimes) (float64, error) {
	if t2.Total < t1.Total || t2.Idle < t1.Idle {
		return 0, fmt.Errorf("/proc/stat counters regressed")
	}

	totalDelta := float64(t2.Total - t1.Total)
	idleDelta := float64(t2.Idle - t1.Idle)

	if totalDelta <= 0 {
		return 0, nil
	}

	// CPU% = 100 * (Total变化 - Idle变化) / Total变化
	cpuPercent := 100.0 * (totalDelta - idleDelta) / totalDelta

	if cpuPercent < 0 {
		cpuPercent = 0
	}
	if cpuPercent > 100 {
		cpuPercent = 100
	}

	return cpuPercent, nil
}

// readLinuxMemInfo 从 /proc/meminfo 读取内存信息，并在容器内优先套用 cgroup 内存限额
func readLinuxMemInfo() (*LinuxMemInfo, error) {
	return readLinuxMemInfoFromPaths("/proc/meminfo", "/sys/fs/cgroup")
}

// getWindowsCPUUsage 占位函数（Linux 平台）
func getWindowsCPUUsage() (float64, error) {
	return 0, fmt.Errorf("not supported on Linux platform")
}
