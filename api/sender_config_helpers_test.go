package api

import (
	"testing"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// seedEnabledSender gives an owner an enabled sending service on a channel, enough for the
// "is this channel available" checks.
func seedEnabledSender(t *testing.T, db *gorm.DB, ownerID, channel string) {
	t.Helper()
	provider := models.SenderProviderSMTP
	if channel == models.SenderChannelSMS {
		provider = models.SMSProviderAliyun
	}
	seedOwnerSender(t, db, models.SenderConfig{UserID: ownerID, Channel: channel, Provider: provider, Enabled: true}, "", "")
}

// seedOwnerSender stores a sending service as given, encrypting the access key and secret.
func seedOwnerSender(t *testing.T, db *gorm.DB, row models.SenderConfig, accessKey, secret string) models.SenderConfig {
	t.Helper()
	require.NoError(t, db.AutoMigrate(&models.SenderConfig{}))
	if row.ID == "" {
		row.ID = uuid.NewString()
	}
	if row.Name == "" {
		row.Name = "测试通道"
	}
	var err error
	if accessKey != "" {
		row.AccessKey, err = kit.EncryptKey(accessKey)
		require.NoError(t, err)
	}
	if secret != "" {
		row.Secret, err = kit.EncryptKey(secret)
		require.NoError(t, err)
	}
	require.NoError(t, db.Create(&row).Error)
	return row
}

// seedOwnerSMTPSender gives an owner an enabled, complete SMTP service.
func seedOwnerSMTPSender(t *testing.T, db *gorm.DB, ownerID string) models.SenderConfig {
	t.Helper()
	return seedOwnerSender(t, db, models.SenderConfig{
		UserID: ownerID, Channel: models.SenderChannelEmail, Provider: models.SenderProviderSMTP,
		Endpoint: "smtp.example.com", Port: "587", Account: "noreply@example.com", SenderName: "HexLM", Enabled: true,
	}, "", "smtp-password")
}

// seedOwnerSMSSender gives an owner an enabled, complete SMS service of one provider.
func seedOwnerSMSSender(t *testing.T, db *gorm.DB, ownerID, provider string) models.SenderConfig {
	t.Helper()
	return seedOwnerSender(t, db, models.SenderConfig{
		UserID: ownerID, Channel: models.SenderChannelSMS, Provider: provider,
		SenderName: "HexLM", TemplateID: "SMS_123456789", AppID: "1400000000", Region: "ap-guangzhou",
		TemplateVar: "#code#", Enabled: true,
	}, "sms-access-key", "sms-secret-key")
}
