//go:build !linux && !windows

package api

import "fmt"

func getWindowsCPUUsage() (float64, error) {
	return 0, fmt.Errorf("not supported on this platform")
}

func getLinuxCPUUsage() (float64, error) {
	return 0, fmt.Errorf("not supported on this platform")
}

func readLinuxMemInfo() (*LinuxMemInfo, error) {
	return nil, nil
}
