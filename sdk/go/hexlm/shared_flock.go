//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package hexlm

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"syscall"
)

// procArea keeps the shared state in this process. A lock file held for the client's life keeps a
// second instance from opening the same device chain: two instances rotating one reissue key would
// trip the server's copy detection and lose the chain.
type procArea struct {
	mu     sync.Mutex
	bytes  []byte
	ipcKey []byte
	file   *os.File
}

func openArea(_ string, dir string) (sharedArea, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(filepath.Join(dir, "instance.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil { // #nosec G115 -- a descriptor
		_ = file.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, ErrAlreadyRunning
		}
		return nil, err
	}
	ipcKey, err := randomIPCKey()
	if err != nil {
		_ = file.Close()
		return nil, err
	}
	a := &procArea{bytes: make([]byte, sharedSize), ipcKey: ipcKey, file: file}
	a.state().init()
	return a, nil
}

func (a *procArea) lock(ctx context.Context) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	a.mu.Lock()
	return a.mu.Unlock, nil
}

func (a *procArea) state() sharedState {
	return sharedState{b: a.bytes, ipcKey: a.ipcKey}
}

func (a *procArea) close() error {
	clear(a.bytes)
	clear(a.ipcKey)
	return a.file.Close()
}
