/******************************************************************************
 *  File: api/system_cgroup_test.go
 *  Description: Unit tests for system_cgroup module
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
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestReadLinuxMemInfoFromPathsUsesCgroupV2Limit(t *testing.T) {
	root := t.TempDir()
	meminfoPath := filepath.Join(root, "meminfo")
	cgroupRoot := filepath.Join(root, "cgroup")
	require.NoError(t, os.MkdirAll(cgroupRoot, 0o755))
	require.NoError(t, os.WriteFile(meminfoPath, []byte("MemTotal:        2097152 kB\nMemAvailable:    1572864 kB\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(cgroupRoot, "memory.max"), []byte("1073741824\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(cgroupRoot, "memory.current"), []byte("268435456\n"), 0o644))

	info, err := readLinuxMemInfoFromPaths(meminfoPath, cgroupRoot)

	require.NoError(t, err)
	require.Equal(t, uint64(1073741824), info.MemTotal)
	require.Equal(t, uint64(268435456), info.MemUsed)
	require.Equal(t, uint64(805306368), info.MemAvailable)
	require.Equal(t, 25.0, info.UsedPercent)
}

func TestReadLinuxMemInfoFromPathsUsesCgroupV1Limit(t *testing.T) {
	root := t.TempDir()
	meminfoPath := filepath.Join(root, "meminfo")
	cgroupMemoryRoot := filepath.Join(root, "cgroup", "memory")
	require.NoError(t, os.MkdirAll(cgroupMemoryRoot, 0o755))
	require.NoError(t, os.WriteFile(meminfoPath, []byte("MemTotal:        2097152 kB\nMemAvailable:    1572864 kB\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(cgroupMemoryRoot, "memory.limit_in_bytes"), []byte("1073741824\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(cgroupMemoryRoot, "memory.usage_in_bytes"), []byte("536870912\n"), 0o644))

	info, err := readLinuxMemInfoFromPaths(meminfoPath, filepath.Join(root, "cgroup"))

	require.NoError(t, err)
	require.Equal(t, uint64(1073741824), info.MemTotal)
	require.Equal(t, uint64(536870912), info.MemUsed)
	require.Equal(t, uint64(536870912), info.MemAvailable)
	require.Equal(t, 50.0, info.UsedPercent)
}

func TestReadLinuxMemInfoFromPathsFallsBackWhenCgroupIsUnlimited(t *testing.T) {
	root := t.TempDir()
	meminfoPath := filepath.Join(root, "meminfo")
	cgroupRoot := filepath.Join(root, "cgroup")
	require.NoError(t, os.MkdirAll(cgroupRoot, 0o755))
	require.NoError(t, os.WriteFile(meminfoPath, []byte("MemTotal:        2097152 kB\nMemAvailable:    1572864 kB\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(cgroupRoot, "memory.max"), []byte("max\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(cgroupRoot, "memory.current"), []byte("268435456\n"), 0o644))

	info, err := readLinuxMemInfoFromPaths(meminfoPath, cgroupRoot)

	require.NoError(t, err)
	require.Equal(t, uint64(2147483648), info.MemTotal)
	require.Equal(t, uint64(536870912), info.MemUsed)
	require.Equal(t, uint64(1610612736), info.MemAvailable)
	require.Equal(t, 25.0, info.UsedPercent)
}

func TestReadLinuxMemInfoFromPathsRejectsMalformedCounters(t *testing.T) {
	root := t.TempDir()
	meminfoPath := filepath.Join(root, "meminfo")
	cgroupRoot := filepath.Join(root, "cgroup")
	require.NoError(t, os.MkdirAll(cgroupRoot, 0o755))
	require.NoError(t, os.WriteFile(meminfoPath, []byte("MemTotal: malformed kB\nMemAvailable: 1 kB\n"), 0o644))

	_, err := readLinuxMemInfoFromPaths(meminfoPath, cgroupRoot)
	require.Error(t, err)
}

func TestReadLinuxMemInfoFromPathsClampsAvailableMemory(t *testing.T) {
	root := t.TempDir()
	meminfoPath := filepath.Join(root, "meminfo")
	cgroupRoot := filepath.Join(root, "cgroup")
	require.NoError(t, os.MkdirAll(cgroupRoot, 0o755))
	require.NoError(t, os.WriteFile(meminfoPath, []byte("MemTotal: 1 kB\nMemAvailable: 2 kB\n"), 0o644))

	info, err := readLinuxMemInfoFromPaths(meminfoPath, cgroupRoot)
	require.NoError(t, err)
	require.Equal(t, uint64(1024), info.MemTotal)
	require.Equal(t, uint64(0), info.MemUsed)
	require.Equal(t, uint64(1024), info.MemAvailable)
}

func TestReadLinuxMemInfoFromPathsRejectsByteConversionOverflow(t *testing.T) {
	root := t.TempDir()
	meminfoPath := filepath.Join(root, "meminfo")
	cgroupRoot := filepath.Join(root, "cgroup")
	require.NoError(t, os.MkdirAll(cgroupRoot, 0o755))
	require.NoError(t, os.WriteFile(meminfoPath, []byte("MemTotal: 18446744073709551615 kB\nMemAvailable: 1 kB\n"), 0o644))

	_, err := readLinuxMemInfoFromPaths(meminfoPath, cgroupRoot)
	require.Error(t, err)
}

func TestLinuxMemoryMetricUsesCgroupSnapshot(t *testing.T) {
	metrics := appendLinuxMemoryMetric([]SystemMetric{{ID: "cpu"}}, true, &LinuxMemInfo{
		MemTotal:     1073741824,
		MemUsed:      268435456,
		MemAvailable: 805306368,
		UsedPercent:  25,
	}, 12.5)

	require.Len(t, metrics, 2)
	memoryMetric := metrics[1]
	require.Equal(t, "memory", memoryMetric.ID)
	require.Equal(t, "1GB", memoryMetric.Total)
	require.Equal(t, "256.0MB", memoryMetric.Used)
	require.Equal(t, 25.0, memoryMetric.Value)
	require.Equal(t, 12.5, memoryMetric.ProcessValue)
}

func TestLinuxMemoryMetricSkipsNonLinuxOrMissingSnapshot(t *testing.T) {
	metrics := []SystemMetric{{ID: "cpu"}}

	require.Equal(t, metrics, appendLinuxMemoryMetric(metrics, false, &LinuxMemInfo{}, 0))
	require.Equal(t, metrics, appendLinuxMemoryMetric(metrics, true, nil, 0))
}
