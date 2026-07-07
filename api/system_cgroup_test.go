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

func TestGetSystemMetricsUsesCachedLinuxMemInfoPointer(t *testing.T) {
	oldIsLinux := isLinux
	oldCachedCPU := cachedCPUPercent
	var oldCachedMem interface{}
	metricsMutex.RLock()
	oldCachedMem = cachedMemInfo
	metricsMutex.RUnlock()
	t.Cleanup(func() {
		isLinux = oldIsLinux
		metricsMutex.Lock()
		cachedCPUPercent = oldCachedCPU
		cachedMemInfo = oldCachedMem
		metricsMutex.Unlock()
	})

	isLinux = true
	metricsMutex.Lock()
	cachedCPUPercent = 12
	cachedMemInfo = &LinuxMemInfo{
		MemTotal:     1073741824,
		MemUsed:      268435456,
		MemAvailable: 805306368,
		UsedPercent:  25,
	}
	metricsMutex.Unlock()

	metrics := getSystemMetrics()

	var memoryMetric *SystemMetric
	for i := range metrics {
		if metrics[i].ID == "memory" {
			memoryMetric = &metrics[i]
			break
		}
	}
	require.NotNil(t, memoryMetric)
	require.Equal(t, "1GB", memoryMetric.Total)
	require.Equal(t, "256.0MB", memoryMetric.Used)
	require.Equal(t, 25.0, memoryMetric.Value)
}
