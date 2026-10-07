package hexlm

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
)

// deviceID derives this machine's identifier for one software line: the first 16 bytes of
// SHA-256 over a label, the machine's own identifier and the line, in hex. Lines see different
// identifiers for the same machine, and reinstalling the software keeps it. A machine whose
// identifier cannot be read gets a random one, kept beside the device chain.
func deviceID(softwareID, dir string) (string, error) {
	machine := strings.TrimSpace(machineID())
	if machine == "" {
		var err error
		if machine, err = localMachineID(dir); err != nil {
			return "", err
		}
	}
	sum := sha256.Sum256([]byte("hexlm/device/v1\x00" + machine + "\x00" + softwareID))
	return hex.EncodeToString(sum[:16]), nil
}

// localMachineID reads, or makes and keeps, a random identifier in dir.
func localMachineID(dir string) (string, error) {
	path := filepath.Join(dir, "device.id")
	if raw, err := os.ReadFile(path); err == nil && len(strings.TrimSpace(string(raw))) > 0 {
		return strings.TrimSpace(string(raw)), nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	id := rand.Text()
	return id, os.WriteFile(path, []byte(id), 0o600)
}
