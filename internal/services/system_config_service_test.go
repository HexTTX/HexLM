package services

import (
	"errors"
	"testing"

	"hexmlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupSystemConfigServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.SystemConfig{}))
	return db
}

func TestSystemConfigServiceListAndMapByCategory(t *testing.T) {
	db := setupSystemConfigServiceTestDB(t)
	service := NewSystemConfigService(db)

	require.NoError(t, db.Create(&models.SystemConfig{ID: "cfg-email-host", Key: models.ConfigEmailSMTPHost, Value: "smtp.example.com", Category: "email"}).Error)
	require.NoError(t, db.Create(&models.SystemConfig{ID: "cfg-sms-template", Key: models.ConfigSMSTemplateID, Value: "tpl-1", Category: "sms"}).Error)

	configs, err := service.ListByCategory("email")
	require.NoError(t, err)
	require.Len(t, configs, 1)
	require.Equal(t, models.ConfigEmailSMTPHost, configs[0].Key)

	mapped := service.MapByCategory("sms")
	require.Equal(t, "tpl-1", mapped[models.ConfigSMSTemplateID])
	require.NotContains(t, mapped, models.ConfigEmailSMTPHost)
}

func TestSystemConfigServiceGetValue(t *testing.T) {
	db := setupSystemConfigServiceTestDB(t)
	service := NewSystemConfigService(db)

	require.NoError(t, db.Create(&models.SystemConfig{ID: "cfg-email-enabled", Key: models.ConfigEmailEnabled, Value: "true", Category: "email"}).Error)

	require.Equal(t, "true", service.GetValue(models.ConfigEmailEnabled))
	require.Equal(t, "", service.GetValue("missing_key"))
}

func TestSystemConfigServiceSaveCategoryConfigs(t *testing.T) {
	db := setupSystemConfigServiceTestDB(t)
	service := NewSystemConfigService(db)

	err := service.SaveCategoryConfigs("email", map[string]string{
		models.ConfigEmailSMTPHost: "smtp.example.com",
		models.ConfigEmailPassword: "secret-password",
		"unsupported_key":          "ignored",
	})
	require.NoError(t, err)

	var host models.SystemConfig
	require.NoError(t, db.Where("key = ?", models.ConfigEmailSMTPHost).First(&host).Error)
	require.Equal(t, "smtp.example.com", host.Value)
	require.False(t, host.Encrypted)

	var password models.SystemConfig
	require.NoError(t, db.Where("key = ?", models.ConfigEmailPassword).First(&password).Error)
	require.Equal(t, "secret-password", password.Value)
	require.True(t, password.Encrypted)

	var count int64
	require.NoError(t, db.Model(&models.SystemConfig{}).Where("key = ?", "unsupported_key").Count(&count).Error)
	require.Zero(t, count)
}

func TestSystemConfigServiceSaveCategoryConfigsSkipsMaskedEncryptedValues(t *testing.T) {
	db := setupSystemConfigServiceTestDB(t)
	service := NewSystemConfigService(db)

	require.NoError(t, db.Create(&models.SystemConfig{
		ID:        "cfg-sms-secret",
		Key:       models.ConfigSMSSecretKey,
		Value:     "original-secret",
		Category:  "sms",
		Encrypted: true,
	}).Error)

	err := service.SaveCategoryConfigs("sms", map[string]string{
		models.ConfigSMSSecretKey: "or****et",
		models.ConfigSMSSignName:  "Hexon",
	})
	require.NoError(t, err)

	require.Equal(t, "original-secret", service.GetValue(models.ConfigSMSSecretKey))
	require.Equal(t, "Hexon", service.GetValue(models.ConfigSMSSignName))
}

func TestSystemConfigServiceSaveCategoryConfigsRejectsInvalidCategory(t *testing.T) {
	db := setupSystemConfigServiceTestDB(t)
	service := NewSystemConfigService(db)

	err := service.SaveCategoryConfigs("unknown", map[string]string{
		models.ConfigEmailSMTPHost: "smtp.example.com",
	})
	require.Error(t, err)
	require.True(t, errors.Is(err, ErrInvalidSystemConfigCategory))
}
