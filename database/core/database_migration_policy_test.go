package core

import (
	"testing"

	"hexlm/config"

	"github.com/stretchr/testify/require"
)

func TestShouldAutoMigrateAllowsInitialInstallButRespectsInstalledConfig(t *testing.T) {
	previousConfig := config.ConfigData
	previousInstalled := IsRuntimeInstalled()
	t.Cleanup(func() {
		config.ConfigData = previousConfig
		SetRuntimeInstalled(previousInstalled)
	})

	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Database.AutoMigrate = false

	SetRuntimeInstalled(false)
	require.True(t, shouldAutoMigrate())

	SetRuntimeInstalled(true)
	require.False(t, shouldAutoMigrate())

	config.ConfigData.Database.AutoMigrate = true
	require.True(t, shouldAutoMigrate())
}
