/******************************************************************************
 *  File: internal/bootstrap/bootstrap_coverage_test.go
 *  Description: Supplementary coverage tests for bootstrap
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-26
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package bootstrap

import (
	"os"
	"path/filepath"
	"testing"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/internal/kit"

	"github.com/stretchr/testify/require"
)

func TestBootstrapInitializesDataDirectoriesAndLoggerWithConfiguredDefaults(t *testing.T) {
	oldConfig := config.ConfigData
	oldPath := config.ConfigPath
	oldLogger := kit.Logger
	oldSugared := kit.SugaredLogger
	root := t.TempDir()
	config.ConfigPath = filepath.Join(root, "config.yaml")
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Database.Path = filepath.Join(root, "runtime", "hexlm.db")
	config.ConfigData.Logging.Dir = filepath.Join(root, "logs")
	config.ConfigData.Logging.Level = "warn"
	t.Cleanup(func() {
		config.ConfigData = oldConfig
		config.ConfigPath = oldPath
		kit.Logger = oldLogger
		kit.SugaredLogger = oldSugared
	})

	require.NoError(t, InitDataDirectories())
	info, err := os.Stat(filepath.Dir(config.ConfigData.Database.Path))
	require.NoError(t, err)
	require.True(t, info.IsDir())
	require.NoError(t, InitLogger())
	require.NotNil(t, kit.Logger)
}

func TestBootstrapInstallStatusReflectsDatabaseReadiness(t *testing.T) {
	oldConfig := config.ConfigData
	oldPath := config.ConfigPath
	oldDB := core.DB
	oldInstalled := core.IsRuntimeInstalled()
	root := t.TempDir()
	config.ConfigPath = filepath.Join(root, "config.yaml")
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Database.Path = filepath.Join(root, "missing", "hexlm.db")
	core.DB = nil
	t.Cleanup(func() {
		config.ConfigData = oldConfig
		config.ConfigPath = oldPath
		core.DB = oldDB
		core.SetRuntimeInstalled(oldInstalled)
	})

	require.False(t, CheckInstallStatus())
	require.False(t, core.IsRuntimeInstalled())
}

func TestBootstrapInitGinModeAcceptsDebugAndRejectsUnknownValues(t *testing.T) {
	t.Setenv("GIN_MODE", "debug")
	require.NoError(t, InitGinMode())
	t.Setenv("GIN_MODE", "test")
	require.Error(t, InitGinMode())
}

func TestBootstrapInitKeyPairSealsThePrivateKeyWithServerSecrets(t *testing.T) {
	oldConfig := config.ConfigData
	oldPath := config.ConfigPath
	root := t.TempDir()
	config.ConfigPath = filepath.Join(root, "config.yaml")
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Database.Path = filepath.Join(root, "data", "hexlm.db")
	config.ConfigData.App.Environment = "development"
	t.Cleanup(func() {
		config.ConfigData = oldConfig
		config.ConfigPath = oldPath
	})

	require.NoError(t, InitDataDirectories())
	require.NoError(t, InitKeyPair())
	privatePEM, err := os.ReadFile(config.GetPrivateKeyPath())
	require.NoError(t, err)
	require.Contains(t, string(privatePEM), "HEXLM ENCRYPTED RSA PRIVATE KEY")
}
