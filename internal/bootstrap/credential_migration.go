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

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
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
		{model: &models.SystemConfig{}, columns: []string{"id", "key", "value", "category", "encrypted"}, run: migrateLegacySystemConfigStorage},
	}
}

func migrateLegacySystemConfigStorage(time.Time) error {
	if err := migrateLegacySystemConfigCredentials(); err != nil {
		return err
	}
	// The global email and SMS settings become each owner's own sending services.
	return services.MigrateGlobalSenderConfigs(core.ActiveDB())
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
