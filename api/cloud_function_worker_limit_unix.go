//go:build linux || darwin

package api

import (
	"os"

	"golang.org/x/sys/unix"
)

func configureCloudFunctionWorkerMemoryLimit(limitBytes int) error {
	// RLIMIT_DATA limits the worker's data and anonymous allocations without
	// counting the Go runtime's shared libraries and virtual address mappings.
	// Coverage-instrumented test binaries need a small startup allowance; the
	// Go runtime's 64 MiB limit below remains the logical cloud-function cap.
	const dataSegmentHeadroom = 32 * 1024 * 1024
	return unix.Setrlimit(unix.RLIMIT_DATA, &unix.Rlimit{
		Cur: uint64(limitBytes + dataSegmentHeadroom),
		Max: uint64(limitBytes + dataSegmentHeadroom),
	})
}

func limitCloudFunctionWorkerProcess(_ *os.Process, _ int) (func(), error) {
	return func() {}, nil
}
