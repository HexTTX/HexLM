//go:build !windows

package hexlm

import (
	"os"
	"path/filepath"
)

// defaultDir is the user configuration directory, then hexlm and the software line.
func defaultDir(softwareID string) (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "hexlm", softwareID), nil
}

// newFileStore keeps the chain in a file only its owner can read; these platforms get no extra
// sealing.
func newFileStore(dir, _ string) Store {
	pass := func(b []byte) ([]byte, error) { return b, nil }
	return &fileStore{path: filepath.Join(dir, "chain.bin"), seal: pass, open: pass}
}
