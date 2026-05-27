//go:build !linux && !windows

package api

import "fmt"

func getWindowsCPUUsage() (float64, error) {
	return 0, fmt.Errorf("not supported on this platform")
}

func getLinuxCPUUsage() (float64, error) {
	return 0, fmt.Errorf("not supported on this platform")
}

func readLinuxMemInfo() (interface{}, error) {
	return nil, fmt.Errorf("not supported on this platform")
}
