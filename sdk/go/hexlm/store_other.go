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

// newFileStore seals chain.bin with AES-256-GCM keyed via HKDF-SHA256 over a per-user 0600
// random key stored in .chain.key mixed with deviceID, transparently reading legacy JSON chains.
func newFileStore(dir, softwareID, deviceID string) Store {
	return &fileStore{
		path: filepath.Join(dir, "chain.bin"),
		seal: func(plain []byte) ([]byte, error) {
			return sealChainGCM(dir, softwareID, deviceID, plain)
		},
		open: func(sealed []byte) ([]byte, error) {
			return openChainGCM(dir, softwareID, deviceID, sealed)
		},
	}
}
