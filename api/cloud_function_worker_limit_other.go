//go:build !windows && !linux && !darwin

package api

import "os"

func configureCloudFunctionWorkerMemoryLimit(_ int) error {
	return nil
}

func limitCloudFunctionWorkerProcess(_ *os.Process, _ int) (func(), error) {
	return func() {}, nil
}
