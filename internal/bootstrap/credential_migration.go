/******************************************************************************
 *  File: internal/bootstrap/credential_migration.go
 *  Description: Startup bootstrap for credential / migration, providing credentialMigrationStep
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-19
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
	"errors"
	"fmt"
	"strings"
	"time"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	credentialMigrationPageSize    = 100
	credentialMigrationOrderClause = "log_id ASC" // #nosec G101 -- fixed SQL ordering clause, not a credential
	credentialMigrationIDPredicate = "log_id = ?" // #nosec G101 -- fixed SQL predicate, not a credential
)

// migrateSensitiveCredentialStorage removes replayable values from historical
// one-time credential and card-audit records after the versioned schema change.
type credentialMigrationStep struct {
	model   any
	columns []string
	run     func(now time.Time) error
}

func migrateSensitiveCredentialStorage(now time.Time) error {
	db := core.ActiveDB()
	if db == nil {
		return errors.New("database is required for credential migration")
	}
	if now.IsZero() {
		now = time.Now()
	}

	for _, step := range credentialMigrationSteps() {
		if !hasCredentialMigrationColumns(step.model, step.columns...) {
			continue
		}
		if err := step.run(now); err != nil {
			return err
		}
	}
	return nil
}

func credentialMigrationSteps() []credentialMigrationStep {
	return []credentialMigrationStep{
		{model: &models.VerificationCode{}, columns: []string{"code", "code_salt", "code_version"}, run: migrateLegacyVerificationCodes},
		{model: &models.LicenseUser{}, columns: []string{"pending_verify_code", "pending_verify_expires"}, run: migrateLegacyPendingCredentials},
		{model: &models.AuthQueryLog{}, columns: []string{"query_type", "target"}, run: func(time.Time) error { return migrateLegacyAuthQueryLogs() }},
		{model: &models.RechargeLog{}, columns: []string{"card_code"}, run: func(time.Time) error { return migrateLegacyRechargeLogs() }},
		{model: &models.TransferLog{}, columns: []string{"transfer_type", "source", "target", "card_code"}, run: func(time.Time) error { return migrateLegacyTransferLogs() }},
		{model: &models.SystemConfig{}, columns: []string{"id", "key", "value", "category", "encrypted"}, run: migrateLegacySystemConfigStorage},
	}
}

func migrateLegacySystemConfigStorage(time.Time) error {
	if err := systemCredentialMigrationKeyReady(); err != nil {
		return err
	}
	if err := migrateLegacySystemConfigCredentials(); err != nil {
		return err
	}
	// The global email and SMS settings become each owner's own sending services.
	return services.MigrateGlobalSenderConfigs(core.ActiveDB())
}

func systemCredentialMigrationKeyReady() error {
	if !strings.EqualFold(config.GetAppEnvironment(), "production") {
		return nil
	}
	if err := kit.ValidateConfiguredMasterSalt(); err != nil {
		return fmt.Errorf("production credential migration requires a valid master salt: %w", err)
	}
	return nil
}

func hasCredentialMigrationColumns(model any, columns ...string) bool {
	migrator := core.ActiveDB().Migrator()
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

func migrateLegacySystemConfigCredentials() error {
	var configs []models.SystemConfig
	if err := core.ActiveDB().Where("encrypted = ? AND key IN ? AND value <> ''", true, []string{
		models.ConfigEmailPassword,
		models.ConfigSMSAccessKey,
		models.ConfigSMSSecretKey,
	}).Find(&configs).Error; err != nil {
		return fmt.Errorf("load legacy system credentials: %w", err)
	}

	for _, config := range configs {
		if strings.HasPrefix(config.Value, models.SystemConfigEncryptedValuePrefix) {
			continue
		}
		if err := migrateLegacySystemConfigCredential(config); err != nil {
			return err
		}
	}
	return nil
}

func migrateLegacySystemConfigCredential(snapshot models.SystemConfig) error {
	return core.ActiveDB().Transaction(func(tx *gorm.DB) error {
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
}

func migrateLegacyVerificationCodes(now time.Time) error {
	var lastID uint
	for {
		var records []models.VerificationCode
		err := core.ActiveDB().Unscoped().
			Select("verification_codes.*, COALESCE(code_salt, '') AS code_salt").
			Where("id > ? AND code <> '' AND (code_salt IS NULL OR code_salt = '')", lastID).
			Order("id ASC").
			Limit(credentialMigrationPageSize).
			Find(&records).Error
		if err != nil {
			return fmt.Errorf("load legacy verification codes: %w", err)
		}
		if len(records) == 0 {
			return nil
		}

		for _, record := range records {
			if err := migrateLegacyVerificationCodeRecord(record, now); err != nil {
				return err
			}
			lastID = record.ID
		}
	}
}

// migrateLegacyVerificationCodeRecord 将单条明文验证码转换为凭证校验器存储。
func migrateLegacyVerificationCodeRecord(record models.VerificationCode, now time.Time) error {
	updates := map[string]any{"code": "", "code_salt": "", "code_version": kit.CredentialVerifierVersion}
	if !record.Used && record.ExpiresAt.After(now) {
		salt, verifier, err := kit.NewCredentialVerifier(record.Code)
		if err != nil {
			return fmt.Errorf("encode legacy verification code %d: %w", record.ID, err)
		}
		updates["code"] = verifier
		updates["code_salt"] = salt
	}
	if err := core.ActiveDB().Unscoped().Model(&models.VerificationCode{}).
		Where("id = ? AND code = ? AND (code_salt IS NULL OR code_salt = '')", record.ID, record.Code).
		Updates(updates).Error; err != nil {
		return fmt.Errorf("update migrated verification code %d: %w", record.ID, err)
	}
	return nil
}

func migrateLegacyPendingCredentials(now time.Time) error {
	var lastUserID string
	for {
		var users []models.LicenseUser
		err := core.ActiveDB().Unscoped().
			Where("user_id > ? AND pending_verify_code <> ''", lastUserID).
			Order("user_id ASC").
			Limit(credentialMigrationPageSize).
			Find(&users).Error
		if err != nil {
			return fmt.Errorf("load legacy pending credentials: %w", err)
		}
		if len(users) == 0 {
			return nil
		}

		for _, user := range users {
			if kit.IsEncodedCredentialVerifier(user.PendingVerifyCode, "MANUAL") || kit.IsEncodedCredentialVerifier(user.PendingVerifyCode, "RESET") {
				lastUserID = user.UserID
				continue
			}

			updates := pendingCredentialUpdates(user, now)
			if err := updateMigratedPendingCredential(user, updates); err != nil {
				return err
			}
			lastUserID = user.UserID
		}
	}
}

// pendingCredentialUpdates 将未过期的明文待验证码编码为凭证校验器形式，否则清空。
func pendingCredentialUpdates(user models.LicenseUser, now time.Time) map[string]any {
	updates := map[string]any{"pending_verify_code": "", "pending_verify_expires": nil}
	kind, credential, ok := strings.Cut(user.PendingVerifyCode, ":")
	if ok && (kind == "MANUAL" || kind == "RESET") && credential != "" && !strings.Contains(credential, ":") && user.PendingVerifyExpires != nil && user.PendingVerifyExpires.After(now) {
		if encoded, err := kit.EncodeCredentialVerifier(kind, credential); err == nil {
			updates["pending_verify_code"] = encoded
			updates["pending_verify_expires"] = user.PendingVerifyExpires
		}
	}
	return updates
}

// updateMigratedPendingCredential 行锁校验后写入迁移结果，避免覆盖并发修改。
func updateMigratedPendingCredential(user models.LicenseUser, updates map[string]any) error {
	err := core.ActiveDB().Transaction(func(tx *gorm.DB) error {
		var current models.LicenseUser
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Unscoped().Where("user_id = ?", user.UserID).First(&current).Error; err != nil {
			return err
		}
		if current.PendingVerifyCode != user.PendingVerifyCode || !sameTime(current.PendingVerifyExpires, user.PendingVerifyExpires) {
			return nil
		}
		return tx.Unscoped().Model(&models.LicenseUser{}).Where("user_id = ? AND pending_verify_code = ?", user.UserID, user.PendingVerifyCode).Updates(updates).Error
	})
	if err != nil {
		return fmt.Errorf("update migrated pending credential %s: %w", user.UserID, err)
	}
	return nil
}

func migrateLegacyAuthQueryLogs() error {
	var lastLogID string
	for {
		var logs []models.AuthQueryLog
		err := core.ActiveDB().Where("log_id > ? AND query_type = ? AND target <> ''", lastLogID, "card").Order(credentialMigrationOrderClause).Limit(credentialMigrationPageSize).Find(&logs).Error
		if err != nil {
			kit.Logger.Warn("migrate legacy auth query logs failed", zap.Error(err))
			return fmt.Errorf("load legacy auth query logs: %w", err)
		}
		if len(logs) == 0 {
			return nil
		}
		for _, log := range logs {
			target := kit.MaskCardCredential(log.Target)
			if target == log.Target {
				lastLogID = log.LogID
				continue
			}
			if err := core.ActiveDB().Model(&models.AuthQueryLog{}).Where(credentialMigrationIDPredicate, log.LogID).Update("target", target).Error; err != nil {
				kit.Logger.Warn("redact auth query log failed", zap.String("log_id", log.LogID), zap.Error(err))
				return fmt.Errorf("redact auth query log %s: %w", log.LogID, err)
			}
			lastLogID = log.LogID
		}
	}
}

func migrateLegacyRechargeLogs() error {
	var lastLogID string
	for {
		var logs []models.RechargeLog
		err := core.ActiveDB().Where("log_id > ? AND card_code <> ''", lastLogID).Order(credentialMigrationOrderClause).Limit(credentialMigrationPageSize).Find(&logs).Error
		if err != nil {
			kit.Logger.Warn("migrate legacy recharge logs failed", zap.Error(err))
			return fmt.Errorf("load legacy recharge logs: %w", err)
		}
		if len(logs) == 0 {
			return nil
		}
		for _, log := range logs {
			cardCode := kit.MaskCardCredential(log.CardCode)
			if cardCode == log.CardCode {
				lastLogID = log.LogID
				continue
			}
			if err := core.ActiveDB().Model(&models.RechargeLog{}).Where(credentialMigrationIDPredicate, log.LogID).Update("card_code", cardCode).Error; err != nil {
				kit.Logger.Warn("redact recharge log failed", zap.String("log_id", log.LogID), zap.Error(err))
				return fmt.Errorf("redact recharge log %s: %w", log.LogID, err)
			}
			lastLogID = log.LogID
		}
	}
}

func migrateLegacyTransferLogs() error {
	var lastLogID string
	for {
		var logs []models.TransferLog
		err := core.ActiveDB().Where("log_id > ? AND transfer_type = ? AND (source <> '' OR target <> '' OR card_code <> '')", lastLogID, "card").Order(credentialMigrationOrderClause).Limit(credentialMigrationPageSize).Find(&logs).Error
		if err != nil {
			kit.Logger.Warn("migrate legacy transfer logs failed", zap.Error(err))
			return fmt.Errorf("load legacy transfer logs: %w", err)
		}
		if len(logs) == 0 {
			return nil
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
			if err := core.ActiveDB().Model(&models.TransferLog{}).Where(credentialMigrationIDPredicate, log.LogID).Updates(updates).Error; err != nil {
				kit.Logger.Warn("redact transfer log failed", zap.String("log_id", log.LogID), zap.Error(err))
				return fmt.Errorf("redact transfer log %s: %w", log.LogID, err)
			}
			lastLogID = log.LogID
		}
	}
}

func sameTime(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Equal(*b)
}
