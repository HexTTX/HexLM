//go:build linux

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

	lines := strings.Split(string(data), "\n")
	for _, line := range lines {
		if strings.HasPrefix(line, "cpu ") {
			fields := strings.Fields(line)
			if len(fields) < 8 {
				return nil, fmt.Errorf("invalid /proc/stat format")
			}

			times := &LinuxCPUTimes{}
			times.User, _ = strconv.ParseUint(fields[1], 10, 64)
			times.Nice, _ = strconv.ParseUint(fields[2], 10, 64)
			times.System, _ = strconv.ParseUint(fields[3], 10, 64)
			times.Idle, _ = strconv.ParseUint(fields[4], 10, 64)
			times.IOWait, _ = strconv.ParseUint(fields[5], 10, 64)
			times.IRQ, _ = strconv.ParseUint(fields[6], 10, 64)
			times.SoftIRQ, _ = strconv.ParseUint(fields[7], 10, 64)
			times.Total = times.User + times.Nice + times.System + times.Idle + times.IOWait + times.IRQ + times.SoftIRQ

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

// readLinuxMemInfo 从 /proc/meminfo 读取内存信息
func readLinuxMemInfo() (*LinuxMemInfo, error) {
	data, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return nil, err
	}

	info := &LinuxMemInfo{}
	lines := strings.Split(string(data), "\n")

	for _, line := range lines {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}

		// 值通常以 kB 为单位
		value, _ := strconv.ParseUint(fields[1], 10, 64)
		valueBytes := value * 1024 // 转换为字节

		switch fields[0] {
		case "MemTotal:":
			info.MemTotal = valueBytes
		case "MemAvailable:":
			info.MemAvailable = valueBytes
		}
	}

	// 计算已用内存
	info.MemUsed = info.MemTotal - info.MemAvailable
	if info.MemTotal > 0 {
		info.UsedPercent = float64(info.MemUsed) / float64(info.MemTotal) * 100
	}

	return info, nil
}

// getWindowsCPUUsage 占位函数（Linux 平台）
func getWindowsCPUUsage() (float64, error) {
	return 0, fmt.Errorf("not supported on Linux platform")
}
