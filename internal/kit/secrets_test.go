package kit

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"hexlm/config"

	"github.com/stretchr/testify/require"
)

func TestGenerateServerSecretsReturnsThreeDistinctKeys(t *testing.T) {
	secrets, err := GenerateServerSecrets()
	require.NoError(t, err)
	require.Len(t, secrets.PasswordPepper, 32)
	require.Len(t, secrets.StorageKey, 32)
	require.Len(t, secrets.CardDeriveKey, 32)
	require.NoError(t, secrets.validate())
}

func TestServerSecretsFileRoundTripAndNeverOverwrites(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "hexlm-secrets.json")
	original, err := GenerateServerSecrets()
	require.NoError(t, err)
	require.NoError(t, WriteServerSecretsFile(path, original))

	loaded, err := ReadServerSecretsFile(path)
	require.NoError(t, err)
	require.Equal(t, original, loaded)
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		require.NoError(t, err)
		require.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	}

	replacement, err := GenerateServerSecrets()
	require.NoError(t, err)
	err = WriteServerSecretsFile(path, replacement)
	require.ErrorIs(t, err, ErrServerSecretsFileExists)
	still, err := ReadServerSecretsFile(path)
	require.NoError(t, err)
	require.Equal(t, original, still, "a refused write must leave the existing secrets intact")
}

func TestReadServerSecretsFileRejectsIncompleteOrForeignContent(t *testing.T) {
	good, err := GenerateServerSecrets()
	require.NoError(t, err)
	encode := func(value []byte) string { return base64.StdEncoding.EncodeToString(value) }
	valid := map[string]any{
		"version":         1,
		"password_pepper": encode(good.PasswordPepper),
		"storage_key":     encode(good.StorageKey),
		"card_derive_key": encode(good.CardDeriveKey),
	}
	cases := map[string]func(map[string]any){
		"missing key":     func(m map[string]any) { delete(m, "storage_key") },
		"short key":       func(m map[string]any) { m["card_derive_key"] = encode(make([]byte, 16)) },
		"not base64":      func(m map[string]any) { m["password_pepper"] = "!!!" },
		"unknown field":   func(m map[string]any) { m["master_salt"] = "x" },
		"future version":  func(m map[string]any) { m["version"] = 2 },
		"duplicated keys": func(m map[string]any) { m["card_derive_key"] = m["storage_key"] },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			content := map[string]any{}
			for key, value := range valid {
				content[key] = value
			}
			mutate(content)
			raw, err := json.Marshal(content)
			require.NoError(t, err)
			path := filepath.Join(t.TempDir(), "hexlm-secrets.json")
			require.NoError(t, os.WriteFile(path, raw, 0o600))
			_, err = ReadServerSecretsFile(path)
			require.Error(t, err)
		})
	}
}

func TestLoadServerSecretsRefusesMissingFileInsteadOfGenerating(t *testing.T) {
	restoreServerSecretsAfter(t)
	ClearServerSecrets()
	path := filepath.Join(t.TempDir(), "hexlm-secrets.json")
	t.Setenv(config.SecretsFileEnv, path)

	err := LoadServerSecrets()
	require.ErrorIs(t, err, os.ErrNotExist)
	require.Contains(t, err.Error(), path)
	require.False(t, ServerSecretsLoaded())
	_, statErr := os.Stat(path)
	require.True(t, errors.Is(statErr, os.ErrNotExist), "loading must never create the file")
}

func TestEnsureServerSecretsCreatesOnceAndReusesAfterwards(t *testing.T) {
	restoreServerSecretsAfter(t)
	ClearServerSecrets()
	path := filepath.Join(t.TempDir(), "hexlm-secrets.json")
	t.Setenv(config.SecretsFileEnv, path)

	require.NoError(t, EnsureServerSecrets())
	first, err := currentServerSecrets()
	require.NoError(t, err)

	ClearServerSecrets()
	require.NoError(t, EnsureServerSecrets())
	second, err := currentServerSecrets()
	require.NoError(t, err)
	require.True(t, bytes.Equal(first.StorageKey, second.StorageKey), "an existing file must be reused")

	ClearServerSecrets()
	require.NoError(t, LoadServerSecrets())
	require.True(t, ServerSecretsLoaded())
}

func TestInstallServerSecretsKeepsItsOwnCopy(t *testing.T) {
	secrets := useFreshServerSecrets(t)
	original := append([]byte(nil), secrets.StorageKey...)
	key, err := storageKey()
	require.NoError(t, err)

	// Neither the caller's struct nor a zeroed working copy may reach the active key.
	secrets.StorageKey[0] ^= 0xff
	zeroBytes(key)
	again, err := storageKey()
	require.NoError(t, err)
	require.Equal(t, original, again)
}
