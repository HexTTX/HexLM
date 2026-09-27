package config

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGetSecretsFilePathSitsBesideConfigAndOutsideTheDataDirectory(t *testing.T) {
	previousPath := ConfigPath
	previousConfig := ConfigData
	t.Cleanup(func() {
		ConfigPath = previousPath
		ConfigData = previousConfig
	})
	t.Setenv(SecretsFileEnv, "")
	root := t.TempDir()
	ConfigPath = filepath.Join(root, "config.yaml")
	ConfigData = DefaultConfig()
	ConfigData.Database.Path = filepath.Join(root, "data", "hexlm.db")

	path := GetSecretsFilePath()
	require.Equal(t, filepath.Join(root, "hexlm-secrets.json"), path)
	require.NotEqual(t, GetDataDir(), filepath.Dir(path), "a database directory backup must not carry the secrets")
}

func TestGetSecretsFilePathHonorsTheEnvironmentOverride(t *testing.T) {
	override := filepath.Join(t.TempDir(), "vault", "secrets.json")
	t.Setenv(SecretsFileEnv, "  "+override+"  ")
	require.Equal(t, override, GetSecretsFilePath())
}

func TestGetSecretsFilePathFallsBackToTheDefaultConfigLocation(t *testing.T) {
	previousPath := ConfigPath
	t.Cleanup(func() { ConfigPath = previousPath })
	ConfigPath = ""
	t.Setenv(SecretsFileEnv, "")
	configPath := filepath.Join(t.TempDir(), "custom.yaml")
	t.Setenv("CONFIG_PATH", configPath)
	require.Equal(t, filepath.Join(filepath.Dir(configPath), "hexlm-secrets.json"), GetSecretsFilePath())
}
