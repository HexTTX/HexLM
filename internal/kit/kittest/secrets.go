// Package kittest holds test helpers for code that depends on the server secrets. Only test
// files import it, so it never reaches the production binary.
package kittest

import (
	"path/filepath"
	"sync"
	"testing"

	"hexlm/config"
	"hexlm/internal/kit"
)

var (
	installedMu sync.Mutex
	installed   *kit.ServerSecrets
)

// InstallServerSecrets activates fresh random server secrets, the state an installed deployment
// reaches at startup, and remembers them for RestoreServerSecrets. Call it from TestMain.
func InstallServerSecrets() {
	secrets, err := kit.GenerateServerSecrets()
	if err != nil {
		panic(err)
	}
	if err := kit.InstallServerSecrets(secrets); err != nil {
		panic(err)
	}
	installedMu.Lock()
	installed = secrets
	installedMu.Unlock()
}

// RestoreServerSecrets reactivates the secrets InstallServerSecrets chose. Anything sealed
// earlier in the run, such as the RSA key file, only opens again under those same secrets.
func RestoreServerSecrets() {
	installedMu.Lock()
	secrets := installed
	installedMu.Unlock()
	if secrets == nil {
		panic("kittest: InstallServerSecrets was not called from TestMain")
	}
	if err := kit.InstallServerSecrets(secrets); err != nil {
		panic(err)
	}
}

// IsolateServerSecrets points the secrets file at a fresh temporary path for one test and
// restores the run's secrets afterwards, so installer tests can create files freely.
func IsolateServerSecrets(tb testing.TB) string {
	tb.Helper()
	path := filepath.Join(tb.TempDir(), "hexlm-secrets.json")
	tb.Setenv(config.SecretsFileEnv, path)
	tb.Cleanup(RestoreServerSecrets)
	return path
}
