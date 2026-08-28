//go:build !linux && !windows

/******************************************************************************
 *  File: api/system_other.go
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
	"time"

	"github.com/shirou/gopsutil/v3/cpu"
)

func updateSystemMetrics() {
	if cpuPercent, err := cpu.Percent(time.Second, false); err == nil && len(cpuPercent) > 0 {
		cacheCPUPercent(cpuPercent[0])
	}
	time.Sleep(time.Second)
}

func getWindowsCPUUsage() (float64, error) {
	return 0, fmt.Errorf("not supported on this platform")
}

func getLinuxCPUUsage() (float64, error) {
	return 0, fmt.Errorf("not supported on this platform")
}

func readLinuxMemInfo() (*LinuxMemInfo, error) {
	return nil, fmt.Errorf("not supported on this platform")
}
