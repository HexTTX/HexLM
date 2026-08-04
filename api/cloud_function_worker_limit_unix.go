//go:build linux || darwin

package api

import (
	"os"

	"golang.org/x/sys/unix"
)

func configureCloudFunctionWorkerMemoryLimit(limitBytes int) error {
	// RLIMIT_DATA limits the worker's data and anonymous allocations without
	// counting the Go runtime's shared libraries and virtual address mappings.
	return unix.Setrlimit(unix.RLIMIT_DATA, &unix.Rlimit{
		Cur: uint64(limitBytes), // #nosec G115 -- caller selects one of the fixed positive worker memory limits.
		Max: uint64(limitBytes), // #nosec G115 -- caller selects one of the fixed positive worker memory limits.
	})
}

func limitCloudFunctionWorkerProcess(_ *os.Process, _ int) (func(), error) {
	return func() {
		// RLIMIT_DATA is applied in the worker process; the parent owns no limiter resource to release.
	}, nil
}
