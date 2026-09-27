package kit

import (
	"os"
	"testing"
)

// TestMain activates random server secrets, as an installed deployment would have loaded them.
func TestMain(m *testing.M) {
	secrets, err := GenerateServerSecrets()
	if err != nil {
		panic(err)
	}
	if err := InstallServerSecrets(secrets); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

// useFreshServerSecrets swaps in new random secrets for one test and restores the previous ones.
func useFreshServerSecrets(t *testing.T) *ServerSecrets {
	t.Helper()
	restoreServerSecretsAfter(t)
	secrets, err := GenerateServerSecrets()
	if err != nil {
		t.Fatal(err)
	}
	if err := InstallServerSecrets(secrets); err != nil {
		t.Fatal(err)
	}
	return secrets
}

// withoutServerSecrets deactivates the secrets for one test and restores them afterwards.
func withoutServerSecrets(t *testing.T) {
	t.Helper()
	restoreServerSecretsAfter(t)
	ClearServerSecrets()
}

func restoreServerSecretsAfter(t *testing.T) {
	previous := activeServerSecrets.Load()
	t.Cleanup(func() { activeServerSecrets.Store(previous) })
}
