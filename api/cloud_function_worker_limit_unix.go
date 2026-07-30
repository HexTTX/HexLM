//go:build linux || darwin

package api

import (
	"os"

	"golang.org/x/sys/unix"
)

func configureCloudFunctionWorkerMemoryLimit(limitBytes int) error {
	return unix.Setrlimit(unix.RLIMIT_AS, &unix.Rlimit{Cur: uint64(limitBytes), Max: uint64(limitBytes)})
}

func limitCloudFunctionWorkerProcess(_ *os.Process, _ int) (func(), error) {
	return func() {}, nil
}
