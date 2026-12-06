package hexlm

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Store keeps the device chain between runs. Load returns nil and no error when nothing is stored.
// The client calls it only while it holds the instance lock, so implementations need no locking
// of their own.
type Store interface {
	Load() ([]byte, error)
	Save(data []byte) error
	Delete() error
}

// chainRecord is what the store keeps: the reissue key that rebuilds the session, what kind of
// identity owns it, the offline grace anchors, and the last entitlement snapshot for display.
// Session keys are never part of it.
type chainRecord struct {
	KeyID string `json:"key_id"`
	Key   []byte `json:"key"`
	// Kind is the identity mode the chain was opened with: account, one_card, hard_key or oauth.
	Kind string `json:"kind"`
	// GraceMs is the offline window the server granted; zero allows no offline use.
	GraceMs uint64 `json:"grace_ms"`
	// AnchorMs is the server time of the last verified response, and LocalMs the local clock read
	// at the last check; both in Unix milliseconds.
	AnchorMs int64 `json:"anchor_ms"`
	LocalMs  int64 `json:"local_ms"`
	// OffsetMs is the server time minus the local time when the anchor was taken.
	OffsetMs int64 `json:"offset_ms"`
	// Rights is the last entitlement snapshot, marshaled.
	Rights []byte `json:"rights,omitempty"`
	// RolledBack latches once offline clock rollback is detected and clears on the next verified bootstrap.
	RolledBack bool `json:"rolled_back,omitempty"`
}

func loadChain(s Store) (*chainRecord, error) {
	raw, err := s.Load()
	if err != nil || raw == nil {
		return nil, err
	}
	defer clear(raw)
	var record chainRecord
	if err := json.Unmarshal(raw, &record); err != nil {
		return nil, err
	}
	if record.KeyID == "" || len(record.Key) == 0 {
		return nil, nil
	}
	return &record, nil
}

func saveChain(s Store, record *chainRecord) error {
	raw, err := json.Marshal(record)
	if err != nil {
		return err
	}
	defer clear(raw)
	return s.Save(raw)
}

// fileStore keeps the chain in one file, sealed by the platform before it is written. seal and
// open are the platform's protection; on platforms without one they pass the bytes through.
type fileStore struct {
	path string
	seal func([]byte) ([]byte, error)
	open func([]byte) ([]byte, error)
}

func (f *fileStore) Load() ([]byte, error) {
	sealed, err := os.ReadFile(f.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return f.open(sealed)
}

// createExclusiveTemp allocates a uniquely named sibling file with O_CREATE|O_EXCL so a
// pre-planted symlink or fixed temp filename cannot hijack the write target.
func createExclusiveTemp(prefix string) (*os.File, string, error) {
	var suffix [8]byte
	for range 16 {
		if _, err := rand.Read(suffix[:]); err != nil {
			return nil, "", err
		}
		name := prefix + hex.EncodeToString(suffix[:])
		file, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) // #nosec G304 -- caller controls target directory
		if err == nil {
			return file, name, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return nil, "", err
		}
	}
	return nil, "", fmt.Errorf("hexlm: could not allocate temporary file for %s", prefix)
}

// Save writes beside the file and renames over it, so a crash never leaves half a chain.
func (f *fileStore) Save(data []byte) error {
	sealed, err := f.seal(data)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(f.path), 0o700); err != nil {
		return err
	}
	file, temp, err := createExclusiveTemp(f.path + ".tmp.")
	if err != nil {
		return err
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(temp)
		}
	}()
	if _, err := file.Write(sealed); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := os.Rename(temp, f.path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func (f *fileStore) Delete() error {
	err := os.Remove(f.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}
