package services

import (
	"strings"

	"hexlm/database/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Names given to the services copied from the old global email and SMS settings.
const (
	migratedEmailSenderName = "原全局邮件配置"
	migratedSMSSenderName   = "原全局短信配置"
)

var legacySenderKeys = map[string][]string{
	models.SenderChannelEmail: {
		models.ConfigEmailSMTPHost, models.ConfigEmailSMTPPort, models.ConfigEmailUsername,
		models.ConfigEmailPassword, models.ConfigEmailFromName, models.ConfigEmailEnabled,
	},
	models.SenderChannelSMS: {
		models.ConfigSMSProvider, models.ConfigSMSAccessKey, models.ConfigSMSSecretKey, models.ConfigSMSSignName,
		models.ConfigSMSTemplateID, models.ConfigSMSAppID, models.ConfigSMSRegion, models.ConfigSMSEndpoint,
		models.ConfigSMSTemplateVar, models.ConfigSMSEnabled,
	},
}

// MigrateGlobalSenderConfigs moves the old platform-wide email and SMS settings to the owners.
//
// Every owner of an app gets a copy on each channel it has no service for yet, enabled when the
// global one was, so code delivery keeps working. The global rows are removed once copied. A
// channel whose global settings are incomplete, or a database with no apps yet, is left alone;
// nothing reads the global rows any more.
func MigrateGlobalSenderConfigs(db *gorm.DB) error {
	if db == nil || !db.Migrator().HasTable(&models.SenderConfig{}) {
		return nil
	}
	configs := NewSystemConfigService(db)
	for _, channel := range []string{models.SenderChannelEmail, models.SenderChannelSMS} {
		values, err := configs.MapByCategoryWithError(channel)
		if err != nil {
			return err
		}
		row, ok := legacySenderConfig(channel, values)
		if !ok {
			continue
		}
		var owners []string
		if err := db.Model(&models.App{}).Distinct("user_id").Where("user_id <> ''").Pluck("user_id", &owners).Error; err != nil {
			return err
		}
		if len(owners) == 0 {
			continue
		}
		if err := db.Transaction(func(tx *gorm.DB) error {
			for _, owner := range owners {
				var count int64
				if err := tx.Model(&models.SenderConfig{}).Where("user_id = ? AND channel = ?", owner, channel).Count(&count).Error; err != nil {
					return err
				}
				if count > 0 {
					continue
				}
				copyRow := row
				copyRow.ID, copyRow.UserID, copyRow.UpdatedBy = uuid.NewString(), owner, owner
				if err := tx.Create(&copyRow).Error; err != nil {
					return err
				}
			}
			// A map condition lets GORM quote the column, since KEY is reserved in MySQL.
			return tx.Where(map[string]any{"key": legacySenderKeys[channel]}).Delete(&models.SystemConfig{}).Error
		}); err != nil {
			return err
		}
	}
	return nil
}

// legacySenderConfig builds a service from the decrypted global settings of one channel, or
// reports false when they are not complete enough to send.
func legacySenderConfig(channel string, values map[string]string) (models.SenderConfig, bool) {
	get := func(key string) string { return strings.TrimSpace(values[key]) }
	var input SenderConfigInput
	if channel == models.SenderChannelEmail {
		password := get(models.ConfigEmailPassword)
		input = SenderConfigInput{
			Channel: channel, Provider: models.SenderProviderSMTP, Name: migratedEmailSenderName,
			SenderName: get(models.ConfigEmailFromName), Endpoint: get(models.ConfigEmailSMTPHost),
			Port: get(models.ConfigEmailSMTPPort), Account: get(models.ConfigEmailUsername),
			Secret: &password, Enabled: get(models.ConfigEmailEnabled) == "true",
		}
	} else {
		accessKey, secret := get(models.ConfigSMSAccessKey), get(models.ConfigSMSSecretKey)
		input = SenderConfigInput{
			Channel: channel, Provider: get(models.ConfigSMSProvider), Name: migratedSMSSenderName,
			SenderName: get(models.ConfigSMSSignName), Endpoint: get(models.ConfigSMSEndpoint),
			AccessKey: &accessKey, Secret: &secret, TemplateID: get(models.ConfigSMSTemplateID),
			AppID: get(models.ConfigSMSAppID), Region: get(models.ConfigSMSRegion),
			TemplateVar: get(models.ConfigSMSTemplateVar), Enabled: get(models.ConfigSMSEnabled) == "true",
		}
	}
	var row models.SenderConfig
	if err := applySenderConfigInput(&row, input); err != nil {
		return models.SenderConfig{}, false
	}
	return row, true
}
