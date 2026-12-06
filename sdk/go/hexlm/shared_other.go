//go:build !windows && !darwin && !dragonfly && !freebsd && !linux && !netbsd && !openbsd

package hexlm

import (
	"context"
	"sync"
)

// procArea keeps the shared state in this process; these platforms have no lock that reaches
// other processes, so only one instance may run.
type procArea struct {
	mu     sync.Mutex
	bytes  []byte
	ipcKey []byte
}

func openArea(_, _ string) (sharedArea, error) {
	ipcKey, err := randomIPCKey()
	if err != nil {
		return nil, err
	}
	a := &procArea{bytes: make([]byte, sharedSize), ipcKey: ipcKey}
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
	return nil
}
