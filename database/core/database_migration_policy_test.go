package core

import (
	"testing"

	"hexlm/config"
	"hexlm/database/models"

	"github.com/glebarez/sqlite"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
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

func TestRecordAutoMigratedSchemaVersionEstablishesMigrationBaseline(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)

	require.NoError(t, db.AutoMigrate(
		&models.Order{},
		&models.WebhookDelivery{},
		&models.App{},
		&models.AnnouncementTask{},
		&models.ClientConfigNonce{},
		&models.VerificationCode{},
		&models.AppFileCleanupTask{},
		&models.PromotionUsage{},
	))

	require.NoError(t, recordAutoMigratedSchemaVersion(db, "sqlite"))
	require.NoError(t, CheckVersionedMigrationStatus(db, "sqlite"))
}
