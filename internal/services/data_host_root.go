package services

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"hexlm/internal/kit"

	"github.com/google/uuid"
)

// With several instances every one of them must see the same data hosting directory, or a file
// uploaded through one is missing on the next. The first instance leaves a marker with a random id
// in the directory and the same id in Redis; an instance whose directory carries another id, or
// none, is looking at a directory of its own and keeps away from hosted files.

// ErrDataHostStopped means this instance does not see the directory the other instances share, so
// it neither signs addresses nor touches hosted files.
var ErrDataHostStopped = errors.New("data hosting is stopped on this instance")

const dataHostRootMarker = ".hexlm-root"

var dataHostRootSplit atomic.Bool

func dataHostStopped() error {
	if dataHostRootSplit.Load() {
		return ErrDataHostStopped
	}
	return nil
}

// DataHostRootCheck is the outcome of one check: Split when this instance's directory is not the
// shared one, with the two ids for the alert.
type DataHostRootCheck struct {
	Split    bool
	LocalID  string
	SharedID string
}

// CheckDataHostRoot compares the marker in root with the id kept in Redis, seeding whichever is
// missing, and stops data hosting on this instance on a mismatch. Without Redis there is nothing to
// compare with and data hosting runs. A Redis failure leaves the last outcome in place.
func CheckDataHostRoot(ctx context.Context, backend *kit.SharedBackend, root string) (DataHostRootCheck, error) {
	client, err := backend.Client()
	if err != nil {
		return DataHostRootCheck{}, err
	}
	if client == nil {
		dataHostRootSplit.Store(false)
		return DataHostRootCheck{}, nil
	}
	local, err := dataHostRootID(root)
	if err != nil {
		return DataHostRootCheck{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	key := kit.SharedKeyPrefix + "dh:root"
	if err := backend.Report(client.SetNX(ctx, key, local, 0).Err()); err != nil {
		return DataHostRootCheck{}, err
	}
	shared, err := client.Get(ctx, key).Result()
	if err := backend.Report(err); err != nil {
		return DataHostRootCheck{}, err
	}
	check := DataHostRootCheck{Split: shared != local, LocalID: local, SharedID: shared}
	dataHostRootSplit.Store(check.Split)
	return check, nil
}

// dataHostRootID reads the marker in root, writing a new one when the directory has none.
func dataHostRootID(root string) (string, error) {
	if err := os.MkdirAll(root, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(root, dataHostRootMarker)
	for range 5 {
		data, err := os.ReadFile(path)
		if err == nil {
			if id := strings.TrimSpace(string(data)); id != "" {
				return id, nil
			}
			// Another instance created it and is still writing.
			time.Sleep(100 * time.Millisecond)
			continue
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, fs.ErrExist) {
			// Another instance on the same directory wrote it first.
			continue
		}
		if err != nil {
			return "", err
		}
		id := uuid.NewString()
		_, err = file.WriteString(id + "\n")
		if closeErr := file.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			_ = os.Remove(path)
			return "", err
		}
		return id, nil
	}
	return "", errors.New("data hosting directory marker could not be read")
}
