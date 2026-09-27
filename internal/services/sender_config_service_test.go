package services

import (
	"encoding/base64"
	"testing"

	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupSenderConfigServiceDB(t *testing.T) *gorm.DB {
	t.Helper()
	t.Setenv("HEXLM_MASTER_SALT", base64.StdEncoding.EncodeToString([]byte("sender-config-service-test-salt")))
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.SystemConfig{}, &models.SenderConfig{}))
	return db
}

func TestSenderDeliveryConfigsReadOnlyTheEnabledService(t *testing.T) {
	db := setupSenderConfigServiceDB(t)
	service := NewSenderConfigService(db)

	values, err := service.DeliveryConfigs("owner-a", models.SenderChannelEmail)
	require.NoError(t, err)
	require.Empty(t, values)

	secret := "smtp-secret"
	input := SenderConfigInput{
		Channel: models.SenderChannelEmail, Provider: models.SenderProviderSMTP, Name: "关闭的邮箱",
		Endpoint: "smtp.example.test", Port: "587", Account: "sender@example.test", Secret: &secret,
	}
	_, err = service.SaveSenderConfig("owner-a", "", input)
	require.NoError(t, err)
	values, err = service.DeliveryConfigs("owner-a", models.SenderChannelEmail)
	require.NoError(t, err)
	require.Empty(t, values, "a disabled service is not used for sending")

	input.Name, input.Enabled = "主邮箱", true
	_, err = service.SaveSenderConfig("owner-a", "", input)
	require.NoError(t, err)
	values, err = service.DeliveryConfigs("owner-a", models.SenderChannelEmail)
	require.NoError(t, err)
	require.Equal(t, "smtp.example.test", values[models.ConfigEmailSMTPHost])
	require.Equal(t, "smtp-secret", values[models.ConfigEmailPassword])
	require.Equal(t, "true", values[models.ConfigEmailEnabled])

	values, err = service.DeliveryConfigs("owner-b", models.SenderChannelEmail)
	require.NoError(t, err)
	require.Empty(t, values, "another owner's service is never used")
}

func TestMigrateGlobalSenderConfigsCopiesToEveryOwnerOnce(t *testing.T) {
	db := setupSenderConfigServiceDB(t)
	// Only the owners matter here, so the apps' key-generating hook is skipped.
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&[]models.App{
		{AppID: "app-1", UserID: "owner-a", Name: "A"},
		{AppID: "app-2", UserID: "owner-a", Name: "A2"},
		{AppID: "app-3", UserID: "owner-b", Name: "B"},
	}).Error)
	configs := NewSystemConfigService(db)
	require.NoError(t, configs.SaveCategoryConfigs("email", map[string]string{
		models.ConfigEmailSMTPHost: "smtp.example.test", models.ConfigEmailSMTPPort: "587",
		models.ConfigEmailUsername: "sender@example.test", models.ConfigEmailPassword: "global-secret",
		models.ConfigEmailFromName: "HexLM", models.ConfigEmailEnabled: "true",
	}))
	// SMS settings that cannot send are left where they are.
	require.NoError(t, configs.SaveCategoryConfigs("sms", map[string]string{models.ConfigSMSProvider: "aliyun", models.ConfigSMSEnabled: "true"}))

	// owner-b already set up its own email service, which stays untouched.
	secret := "own-secret"
	_, err := NewSenderConfigService(db).SaveSenderConfig("owner-b", "", SenderConfigInput{
		Channel: models.SenderChannelEmail, Provider: models.SenderProviderSMTP, Name: "自己的邮箱",
		Endpoint: "smtp.own.test", Port: "465", Account: "me@own.test", Secret: &secret, Enabled: true,
	})
	require.NoError(t, err)

	require.NoError(t, MigrateGlobalSenderConfigs(db))
	require.NoError(t, MigrateGlobalSenderConfigs(db), "running again changes nothing")

	var rows []models.SenderConfig
	require.NoError(t, db.Order("user_id").Find(&rows).Error)
	require.Len(t, rows, 2)
	require.Equal(t, "owner-a", rows[0].UserID)
	require.Equal(t, migratedEmailSenderName, rows[0].Name)
	require.True(t, rows[0].Enabled)
	require.Equal(t, "自己的邮箱", rows[1].Name)

	values, err := NewSenderConfigService(db).DeliveryConfigs("owner-a", models.SenderChannelEmail)
	require.NoError(t, err)
	require.Equal(t, "global-secret", values[models.ConfigEmailPassword])
	require.Equal(t, "HexLM", values[models.ConfigEmailFromName])

	emailLeft, err := configs.MapByCategoryWithError("email")
	require.NoError(t, err)
	require.Empty(t, emailLeft, "the copied global rows are removed")
	smsLeft, err := configs.MapByCategoryWithError("sms")
	require.NoError(t, err)
	require.Equal(t, "aliyun", smsLeft[models.ConfigSMSProvider])
}

func TestMigrateGlobalSenderConfigsWaitsForAnOwner(t *testing.T) {
	db := setupSenderConfigServiceDB(t)
	require.NoError(t, NewSystemConfigService(db).SaveCategoryConfigs("email", map[string]string{
		models.ConfigEmailSMTPHost: "smtp.example.test", models.ConfigEmailSMTPPort: "587",
		models.ConfigEmailUsername: "sender@example.test", models.ConfigEmailPassword: "global-secret",
	}))

	require.NoError(t, MigrateGlobalSenderConfigs(db))
	var count int64
	require.NoError(t, db.Model(&models.SenderConfig{}).Count(&count).Error)
	require.Zero(t, count)
	left, err := NewSystemConfigService(db).MapByCategoryWithError("email")
	require.NoError(t, err)
	require.Equal(t, "smtp.example.test", left[models.ConfigEmailSMTPHost], "kept until there is an owner to copy to")
}
