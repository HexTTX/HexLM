/******************************************************************************
 *  File: internal/bootstrap/bootstrap_test.go
 *  Description: Unit tests for bootstrap module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-08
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
	"hexlm/internal/kit/queue"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestInitQueueRegistersClientLoginLogHandler(t *testing.T) {
	source, err := os.ReadFile("bootstrap.go")
	require.NoError(t, err)

	require.Contains(t, string(source), "services.RegisterClientLoginLogQueueHandler()")
}

func TestUpdateJWTSecretKeepsExistingKeyWhenValidationFails(t *testing.T) {
	previousConfig := config.ConfigData
	previousKey := kit.SecretKey
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.JWT.Secret = "short"
	kit.SecretKey = []byte("known-valid-key")
	t.Cleanup(func() {
		config.ConfigData = previousConfig
		kit.SecretKey = previousKey
	})

	require.Error(t, UpdateJWTSecret())
	require.Equal(t, []byte("known-valid-key"), kit.SecretKey)

	config.ConfigData.JWT.Secret = "01234567890123456789012345678901"
	require.NoError(t, UpdateJWTSecret())
	require.Equal(t, []byte(config.ConfigData.JWT.Secret), kit.SecretKey)
}

func TestInitKeyPairRejectsProductionDefaultMasterSalt(t *testing.T) {
	previousConfig := config.ConfigData
	previousPath := config.ConfigPath
	tempDir := t.TempDir()
	config.ConfigData = config.DefaultConfig()
	config.ConfigPath = filepath.Join(tempDir, "config.yaml")
	config.ConfigData.Database.Path = filepath.Join(tempDir, "data", "test.db")
	t.Setenv("HEXLM_MASTER_SALT", "")
	t.Cleanup(func() {
		config.ConfigData = previousConfig
		config.ConfigPath = previousPath
	})

	require.Error(t, InitKeyPair())
	_, err := os.Stat(config.GetPrivateKeyPath())
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestInitGinModeRejectsInvalidConfiguration(t *testing.T) {
	t.Setenv("GIN_MODE", "invalid")
	require.Error(t, InitGinMode())
}

func TestInitGinModeDefaultsToRelease(t *testing.T) {
	t.Setenv("GIN_MODE", "")
	require.NoError(t, InitGinMode())
	require.Equal(t, gin.ReleaseMode, gin.Mode())
}

func TestInitQueueReturnsConfigurationErrors(t *testing.T) {
	oldConfig := config.ConfigData
	oldGlobal := queue.Global
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Queue.Driver = "invalid"
	queue.Global = nil
	t.Cleanup(func() {
		config.ConfigData = oldConfig
		queue.Global = oldGlobal
	})

	oldDB := core.DB
	core.DB = nil
	t.Cleanup(func() { core.DB = oldDB })

	require.Error(t, InitQueue())
}
