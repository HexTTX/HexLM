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
	"context"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/kit/alert"
	"hexlm/internal/kit/queue"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestUpdateJWTSecretKeepsExistingKeyWhenValidationFails(t *testing.T) {
	previousConfig := config.ConfigData
	previousKey := kit.GetSecretKey()
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.JWT.Secret = "short"
	kit.SetSecretKey("known-valid-key")
	t.Cleanup(func() {
		config.ConfigData = previousConfig
		kit.SetSecretKeyBytes(previousKey)
	})

	require.Error(t, UpdateJWTSecret())
	require.Equal(t, []byte("known-valid-key"), kit.GetSecretKey())

	config.ConfigData.JWT.Secret = "01234567890123456789012345678901"
	require.NoError(t, UpdateJWTSecret())
	require.Equal(t, []byte(config.ConfigData.JWT.Secret), kit.GetSecretKey())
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

func TestInitQueueDefersSQLiteDriverDuringFreshInstallMode(t *testing.T) {
	oldConfig := config.ConfigData
	oldDB := core.DB
	oldInstalled := core.IsRuntimeInstalled()
	t.Cleanup(func() {
		config.ConfigData = oldConfig
		core.DB = oldDB
		core.SetRuntimeInstalled(oldInstalled)
	})

	cfg := config.DefaultConfig()
	cfg.Queue.Driver = "sqlite"
	config.ConfigData = cfg
	core.DB = nil
	core.SetRuntimeInstalled(false)

	require.NoError(t, InitQueue(), "QUEUE_DRIVER=sqlite must not crash startup before web installation creates the DB")

	// Once marked installed, missing DB with sqlite driver still fails fast if queue is not initialized yet.
	if !queue.IsInitialized() {
		core.SetRuntimeInstalled(true)
		require.Error(t, InitQueue())
	}
}

func TestActivateInstalledRuntimeStartsOnceAndRegistersSchedulers(t *testing.T) {
	oldConfig := config.ConfigData
	oldDB := core.DB
	oldInstalled := core.IsRuntimeInstalled()
	oldRegistry := appLifecycleRegistry
	resetPostInstallActivationForTest()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.QueueTask{}))
	sqlDB, err := db.DB()
	require.NoError(t, err)

	cfg := config.DefaultConfig()
	cfg.Queue.Driver = "memory"
	config.ConfigData = cfg
	core.DB = db
	core.SetRuntimeInstalled(true)
	appLifecycleRegistry = NewAppLifecycleRegistry()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = StopAppSchedulers(ctx)
		cancel()
		alert.WaitForAsyncDeliveriesForTest()
		alert.ResetForTest()
		appLifecycleRegistry = oldRegistry
		resetPostInstallActivationForTest()
		core.DB = oldDB
		core.SetRuntimeInstalled(oldInstalled)
		config.ConfigData = oldConfig
		_ = sqlDB.Close()
	})

	require.NoError(t, ActivateInstalledRuntime())
	require.True(t, queue.IsInitialized())
	// Second invocation is an idempotent no-op.
	require.NoError(t, ActivateInstalledRuntime())
}
