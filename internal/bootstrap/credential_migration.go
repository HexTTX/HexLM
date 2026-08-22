package bootstrap

import (
	"errors"
	"strings"
	"time"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const credentialMigrationPageSize = 100

// migrateSensitiveCredentialStorage removes replayable values from historical
// one-time credential and card-audit records after the versioned schema change.
func migrateSensitiveCredentialStorage(now time.Time) {
	if core.DB == nil {
		return
	}
	if now.IsZero() {
		now = time.Now()
	}

	if hasCredentialMigrationColumns(&models.VerificationCode{}, "code", "code_salt", "code_version") {
		migrateLegacyVerificationCodes(now)
	}
	if hasCredentialMigrationColumns(&models.LicenseUser{}, "pending_verify_code", "pending_verify_expires") {
		migrateLegacyPendingCredentials(now)
	}
	if hasCredentialMigrationColumns(&models.AuthQueryLog{}, "query_type", "target") {
		migrateLegacyAuthQueryLogs()
	}
	if hasCredentialMigrationColumns(&models.RechargeLog{}, "card_code") {
		migrateLegacyRechargeLogs()
	}
	if hasCredentialMigrationColumns(&models.TransferLog{}, "transfer_type", "source", "target", "card_code") {
		migrateLegacyTransferLogs()
	}
	if hasCredentialMigrationColumns(&models.SystemConfig{}, "id", "key", "value", "category", "encrypted") {
		if systemCredentialMigrationKeyReady() {
			migrateLegacySystemConfigCredentials()
		}
	}
}

func systemCredentialMigrationKeyReady() bool {
	if !strings.EqualFold(config.GetAppEnvironment(), "production") {
		return true
	}
	if err := kit.ValidateConfiguredMasterSalt(); err != nil {
		kit.Logger.Error("skip system credential migration without a valid production master salt", zap.Error(err))
		return false
	}
	return true
}

func hasCredentialMigrationColumns(model any, columns ...string) bool {
	migrator := core.DB.Migrator()
	if !migrator.HasTable(model) {
		return false
	}
	for _, column := range columns {
		if !migrator.HasColumn(model, column) {
			return false
		}
	}
	return true
}

func migrateLegacySystemConfigCredentials() {
	var configs []models.SystemConfig
	if err := core.DB.Where("encrypted = ? AND key IN ? AND value <> ''", true, []string{
		models.ConfigEmailPassword,
		models.ConfigSMSAccessKey,
		models.ConfigSMSSecretKey,
	}).Find(&configs).Error; err != nil {
		kit.Logger.Warn("migrate legacy system credentials failed", zap.Error(err))
		return
	}

	for _, config := range configs {
		if strings.HasPrefix(config.Value, models.SystemConfigEncryptedValuePrefix) {
			continue
		}
		migrateLegacySystemConfigCredential(config)
	}
}

func migrateLegacySystemConfigCredential(snapshot models.SystemConfig) {
	err := core.DB.Transaction(func(tx *gorm.DB) error {
		var current models.SystemConfig
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", snapshot.ID).First(&current).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			return err
		}
		if current.Value != snapshot.Value {
			kit.Logger.Info("skip concurrently updated system credential", zap.String("key", snapshot.Key))
			return nil
		}

		ciphertext, err := kit.EncryptKey(current.Value)
		if err != nil {
			return err
		}
		return tx.Model(&models.SystemConfig{}).Where("id = ?", current.ID).Update("value", models.SystemConfigEncryptedValuePrefix+ciphertext).Error
	})
	if err != nil {
		kit.Logger.Warn("migrate legacy system credential failed", zap.String("key", snapshot.Key), zap.Error(err))
	}
}

func migrateLegacyVerificationCodes(now time.Time) {
	var lastID uint
	for {
		var records []models.VerificationCode
		err := core.DB.Unscoped().
			Select("verification_codes.*, COALESCE(code_salt, '') AS code_salt").
			Where("id > ? AND code <> '' AND (code_salt IS NULL OR code_salt = '')", lastID).
			Order("id ASC").
			Limit(credentialMigrationPageSize).
			Find(&records).Error
		if err != nil {
			kit.Logger.Warn("migrate legacy verification codes failed", zap.Error(err))
			return
		}
		if len(records) == 0 {
			return
		}

		for _, record := range records {
			updates := map[string]any{"code": "", "code_salt": "", "code_version": kit.CredentialVerifierVersion}
			if !record.Used && record.ExpiresAt.After(now) {
				salt, verifier, err := kit.NewCredentialVerifier(record.Code)
				if err == nil {
					updates["code"] = verifier
					updates["code_salt"] = salt
				} else {
					kit.Logger.Warn("clear unconvertible legacy verification code", zap.Uint("verification_code_id", record.ID), zap.Error(err))
				}
			}
			if err := core.DB.Unscoped().Model(&models.VerificationCode{}).Where("id = ?", record.ID).Updates(updates).Error; err != nil {
				kit.Logger.Warn("update migrated verification code failed", zap.Uint("verification_code_id", record.ID), zap.Error(err))
				return
			}
			lastID = record.ID
		}
	}
}

func migrateLegacyPendingCredentials(now time.Time) {
	var lastUserID string
	for {
		var users []models.LicenseUser
		err := core.DB.Unscoped().
			Where("user_id > ? AND pending_verify_code <> ''", lastUserID).
			Order("user_id ASC").
			Limit(credentialMigrationPageSize).
			Find(&users).Error
		if err != nil {
			kit.Logger.Warn("migrate legacy pending credentials failed", zap.Error(err))
			return
		}
		if len(users) == 0 {
			return
		}

		for _, user := range users {
			if kit.IsEncodedCredentialVerifier(user.PendingVerifyCode, "MANUAL") || kit.IsEncodedCredentialVerifier(user.PendingVerifyCode, "RESET") {
				lastUserID = user.UserID
				continue
			}

			updates := map[string]any{"pending_verify_code": "", "pending_verify_expires": nil}
			kind, credential, ok := strings.Cut(user.PendingVerifyCode, ":")
			if ok && (kind == "MANUAL" || kind == "RESET") && credential != "" && !strings.Contains(credential, ":") && user.PendingVerifyExpires != nil && user.PendingVerifyExpires.After(now) {
				encoded, err := kit.EncodeCredentialVerifier(kind, credential)
				if err == nil {
					updates["pending_verify_code"] = encoded
					updates["pending_verify_expires"] = user.PendingVerifyExpires
				} else {
					kit.Logger.Warn("clear unconvertible pending credential", zap.String("user_id", user.UserID), zap.Error(err))
				}
			}
			if err := core.DB.Unscoped().Model(&models.LicenseUser{}).Where("user_id = ?", user.UserID).Updates(updates).Error; err != nil {
				kit.Logger.Warn("update migrated pending credential failed", zap.String("user_id", user.UserID), zap.Error(err))
				return
			}
			lastUserID = user.UserID
		}
	}
}

func migrateLegacyAuthQueryLogs() {
	var lastLogID string
	for {
		var logs []models.AuthQueryLog
		err := core.DB.Where("log_id > ? AND query_type = ? AND target <> ''", lastLogID, "card").Order("log_id ASC").Limit(credentialMigrationPageSize).Find(&logs).Error
		if err != nil {
			kit.Logger.Warn("migrate legacy auth query logs failed", zap.Error(err))
			return
		}
		if len(logs) == 0 {
			return
		}
		for _, log := range logs {
			target := kit.MaskCardCredential(log.Target)
			if target == log.Target {
				lastLogID = log.LogID
				continue
			}
			if err := core.DB.Model(&models.AuthQueryLog{}).Where("log_id = ?", log.LogID).Update("target", target).Error; err != nil {
				kit.Logger.Warn("redact auth query log failed", zap.String("log_id", log.LogID), zap.Error(err))
				return
			}
			lastLogID = log.LogID
		}
	}
}

func migrateLegacyRechargeLogs() {
	var lastLogID string
	for {
		var logs []models.RechargeLog
		err := core.DB.Where("log_id > ? AND card_code <> ''", lastLogID).Order("log_id ASC").Limit(credentialMigrationPageSize).Find(&logs).Error
		if err != nil {
			kit.Logger.Warn("migrate legacy recharge logs failed", zap.Error(err))
			return
		}
		if len(logs) == 0 {
			return
		}
		for _, log := range logs {
			cardCode := kit.MaskCardCredential(log.CardCode)
			if cardCode == log.CardCode {
				lastLogID = log.LogID
				continue
			}
			if err := core.DB.Model(&models.RechargeLog{}).Where("log_id = ?", log.LogID).Update("card_code", cardCode).Error; err != nil {
				kit.Logger.Warn("redact recharge log failed", zap.String("log_id", log.LogID), zap.Error(err))
				return
			}
			lastLogID = log.LogID
		}
	}
}

func migrateLegacyTransferLogs() {
	var lastLogID string
	for {
		var logs []models.TransferLog
		err := core.DB.Where("log_id > ? AND transfer_type = ? AND (source <> '' OR target <> '' OR card_code <> '')", lastLogID, "card").Order("log_id ASC").Limit(credentialMigrationPageSize).Find(&logs).Error
		if err != nil {
			kit.Logger.Warn("migrate legacy transfer logs failed", zap.Error(err))
			return
		}
		if len(logs) == 0 {
			return
		}
		for _, log := range logs {
			source := kit.MaskCardCredential(log.Source)
			target := kit.MaskCardCredential(log.Target)
			cardCode := kit.MaskCardCredential(log.CardCode)
			if source == log.Source && target == log.Target && cardCode == log.CardCode {
				lastLogID = log.LogID
				continue
			}
			updates := map[string]any{
				"source":    source,
				"target":    target,
				"card_code": cardCode,
			}
			if err := core.DB.Model(&models.TransferLog{}).Where("log_id = ?", log.LogID).Updates(updates).Error; err != nil {
				kit.Logger.Warn("redact transfer log failed", zap.String("log_id", log.LogID), zap.Error(err))
				return
			}
			lastLogID = log.LogID
		}
	}
}
