//go:build linux || darwin

package api

import (
	"os"

	"golang.org/x/sys/unix"
)

func configureCloudFunctionWorkerMemoryLimit(limitBytes int) error {
	// RLIMIT_AS includes the Go runtime, shared libraries, and virtual mappings
	// required by goja. Leave address-space headroom while the Go heap limit
	// remains enforced by debug.SetMemoryLimit in the worker.
	const addressSpaceHeadroom = 128 * 1024 * 1024
	return unix.Setrlimit(unix.RLIMIT_AS, &unix.Rlimit{
		Cur: uint64(limitBytes + addressSpaceHeadroom),
		Max: uint64(limitBytes + addressSpaceHeadroom),
	})
}

func limitCloudFunctionWorkerProcess(_ *os.Process, _ int) (func(), error) {
	return func() {}, nil
}
