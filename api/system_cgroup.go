/******************************************************************************
 *  File: api/system_cgroup.go
 *  Description: HTTP API handlers for system, with helper functions
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-08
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
	"path/filepath"
	"strconv"
	"strings"
)

func readLinuxMemInfoFromPaths(meminfoPath, cgroupRoot string) (*LinuxMemInfo, error) {
	info, err := readProcMemInfo(meminfoPath)
	if err != nil {
		return nil, err
	}

	if limit, used, ok := readCgroupMemoryLimit(cgroupRoot, info.MemTotal); ok {
		info.MemTotal = limit
		info.MemUsed = used
		if info.MemUsed > info.MemTotal {
			info.MemUsed = info.MemTotal
		}
		info.MemAvailable = info.MemTotal - info.MemUsed
		info.UsedPercent = calculateMemoryUsedPercent(info.MemUsed, info.MemTotal)
	}

	return info, nil
}

func readProcMemInfo(path string) (*LinuxMemInfo, error) {
	data, err := os.ReadFile(path) // #nosec G304 -- caller supplies fixed procfs/cgroup paths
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

		value, _ := strconv.ParseUint(fields[1], 10, 64)
		valueBytes := value * 1024

		switch fields[0] {
		case "MemTotal:":
			info.MemTotal = valueBytes
		case "MemAvailable:":
			info.MemAvailable = valueBytes
		}
	}

	info.MemUsed = info.MemTotal - info.MemAvailable
	info.UsedPercent = calculateMemoryUsedPercent(info.MemUsed, info.MemTotal)
	return info, nil
}

func readCgroupMemoryLimit(root string, hostTotal uint64) (uint64, uint64, bool) {
	for _, candidate := range []struct {
		limitPath string
		usedPath  string
	}{
		{
			limitPath: filepath.Join(root, "memory.max"),
			usedPath:  filepath.Join(root, "memory.current"),
		},
		{
			limitPath: filepath.Join(root, "memory", "memory.limit_in_bytes"),
			usedPath:  filepath.Join(root, "memory", "memory.usage_in_bytes"),
		},
		{
			limitPath: filepath.Join(root, "memory.limit_in_bytes"),
			usedPath:  filepath.Join(root, "memory.usage_in_bytes"),
		},
	} {
		limit, err := readCgroupUint(candidate.limitPath)
		if err != nil || !isEffectiveCgroupLimit(limit, hostTotal) {
			continue
		}
		used, err := readCgroupUint(candidate.usedPath)
		if err != nil {
			continue
		}
		return limit, used, true
	}

	return 0, 0, false
}

func readCgroupUint(path string) (uint64, error) {
	data, err := os.ReadFile(path) // #nosec G304 -- caller supplies fixed procfs/cgroup paths
	if err != nil {
		return 0, err
	}

	raw := strings.TrimSpace(string(data))
	if raw == "" || raw == "max" {
		return 0, fmt.Errorf("unlimited cgroup value")
	}

	return strconv.ParseUint(raw, 10, 64)
}

func isEffectiveCgroupLimit(limit, hostTotal uint64) bool {
	if limit == 0 {
		return false
	}
	if hostTotal == 0 {
		return true
	}
	return limit <= hostTotal
}

func calculateMemoryUsedPercent(used, total uint64) float64 {
	if total == 0 {
		return 0
	}
	return float64(used) / float64(total) * 100
}
