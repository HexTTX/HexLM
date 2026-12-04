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
		input, ok := legacySenderInput(channel, values)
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
				// Assign each owner's row ID before sealing so bound AAD matches the persisted row.
				copyRow := models.SenderConfig{ID: uuid.NewString(), UserID: owner, UpdatedBy: owner}
				if err := applySenderConfigInput(&copyRow, input); err != nil {
					return err
				}
				if err := tx.Create(&copyRow).Error; err != nil {
					return err
				}
			}
			// A map condition lets GORM quote the column, since KEY is reserved in MySQL.
			return tx.Where(map[string]any{"key": legacySenderKeys[channel]}).Delete(&models.SystemConfig{}).Error
		}); err != nil {
			return err
		}
		InvalidateSystemConfigCache(db, legacySenderKeys[channel]...)
	}
	return nil
}

// legacySenderInput builds and validates the input from decrypted global settings of one channel.
func legacySenderInput(channel string, values map[string]string) (SenderConfigInput, bool) {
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
	probe := models.SenderConfig{ID: "probe"}
	if err := applySenderConfigInput(&probe, input); err != nil {
		return SenderConfigInput{}, false
	}
	return input, true
}
