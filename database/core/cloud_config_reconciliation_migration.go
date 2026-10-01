/******************************************************************************
 *  File: database/core/cloud_config_reconciliation_migration.go
 *  Description: Recovery routine for cloud configuration key reconciliation
 ******************************************************************************/

package core

import (
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// The cloud config tables no longer have models; the old migrations name them directly.
const (
	legacyCloudConfigsTable                   = "cloud_configs"
	legacyCloudConfigReconciliationCasesTable = "cloud_config_key_reconciliation_cases"
	cloudConfigVisibleKeyIndex                = "idx_cloud_configs_app_visible_key"
	cloudConfigMigrationPageSize              = 32
	cloudConfigMigrationStatusActive          = "active"
	cloudConfigMigrationStatusInactive        = "inactive"
	cloudConfigMigrationReconciliationPending = "pending"
)

type cloudConfigMigrationRow struct {
	ID    string
	AppID string
	Key   sql.NullString `gorm:"column:config_key"`
}

type cloudConfigMigrationGroup struct {
	appID string
	key   string
}

// cloudConfigReconciliationCaseRow is the row shape the recovery migration writes.
type cloudConfigReconciliationCaseRow struct {
	AppID            string     `gorm:"primaryKey;type:varchar(36);column:app_id"`
	Key              string     `gorm:"primaryKey;size:100;column:config_key"`
	ConfigIDs        string     `gorm:"type:text;not null;column:config_ids"`
	Status           string     `gorm:"size:20;not null;column:status"`
	ResolvedConfigID *string    `gorm:"type:varchar(36);column:resolved_config_id"`
	ResolvedByUserID *string    `gorm:"type:varchar(36);column:resolved_by_user_id"`
	ResolvedAt       *time.Time `gorm:"column:resolved_at"`
	CreatedAt        time.Time  `gorm:"column:created_at"`
	UpdatedAt        time.Time  `gorm:"column:updated_at"`
}

func (cloudConfigReconciliationCaseRow) TableName() string {
	return legacyCloudConfigReconciliationCasesTable
}

// runVersionedMigrationPostApply finishes 000042 on a schema that still has cloud configs; a new
// install never has the table, so there is nothing to reconcile.
func runVersionedMigrationPostApply(db *gorm.DB, migration VersionedMigration) error {
	if migration.Version != cloudConfigReconciliationRecoveryMigrationVersion {
		return nil
	}
	if !db.Migrator().HasTable(legacyCloudConfigsTable) {
		return nil
	}
	return reconcileCloudConfigKeyMigration(db, normalizeMigrationDriver(migration.Driver))
}

func reconcileCloudConfigKeyMigration(db *gorm.DB, driver string) error {
	if driver == "mysql" {
		return reconcileMySQLCloudConfigKeys(db, driver)
	}
	if driver == "postgres" {
		if err := db.Exec("LOCK TABLE cloud_configs IN SHARE ROW EXCLUSIVE MODE").Error; err != nil {
			return fmt.Errorf("lock cloud configs: %w", err)
		}
		if err := db.Exec("LOCK TABLE cloud_config_key_reconciliation_cases IN SHARE ROW EXCLUSIVE MODE").Error; err != nil {
			return fmt.Errorf("lock cloud config reconciliation cases: %w", err)
		}
	}
	return reconcileLockedCloudConfigKeys(db, driver)
}

func reconcileMySQLCloudConfigKeys(db *gorm.DB, driver string) (err error) {
	if err = db.Exec("LOCK TABLES cloud_configs WRITE, cloud_config_key_reconciliation_cases WRITE").Error; err != nil {
		return fmt.Errorf("lock cloud config reconciliation tables: %w", err)
	}
	defer func() {
		if unlockErr := db.Exec("UNLOCK TABLES").Error; unlockErr != nil && err == nil {
			err = fmt.Errorf("unlock cloud config reconciliation tables: %w", unlockErr)
		}
	}()
	return reconcileLockedCloudConfigKeys(db, driver)
}

func reconcileLockedCloudConfigKeys(db *gorm.DB, driver string) error {
	now := time.Now().UTC()
	if err := quarantineNullCloudConfigKeys(db, now, driver); err != nil {
		return err
	}

	groups, err := findDuplicateActiveCloudConfigKeys(db, driver)
	if err != nil {
		return err
	}
	for _, group := range sortedCloudConfigMigrationGroups(groups) {
		ids := groups[group]
		if err := upsertCloudConfigReconciliationCase(db, group, ids, now); err != nil {
			return err
		}
		if err := deactivateDuplicateCloudConfigs(db, group, now, driver); err != nil {
			return err
		}
	}

	if err := synchronizeCloudConfigVisibleKeys(db, now, driver); err != nil {
		return err
	}
	return ensureCloudConfigVisibleKeyIndex(db)
}

func quarantineNullCloudConfigKeys(db *gorm.DB, now time.Time, driver string) error {
	quotedKey := cloudConfigKeyIdentifier(driver)
	result := db.Table("cloud_configs").
		Where("status = ? AND deleted_at IS NULL AND "+quotedKey+" IS NULL", cloudConfigMigrationStatusActive).
		Updates(map[string]interface{}{
			"status":             cloudConfigMigrationStatusInactive,
			"client_visible_key": nil,
			"updated_at":         now,
		})
	if result.Error != nil {
		return fmt.Errorf("quarantine active cloud configs without a key: %w", result.Error)
	}
	return nil
}

func findDuplicateActiveCloudConfigKeys(db *gorm.DB, driver string) (map[cloudConfigMigrationGroup][]string, error) {
	quotedKey := cloudConfigKeyIdentifier(driver)
	groups := make(map[cloudConfigMigrationGroup][]string)
	var lastID *string
	for {
		query := "SELECT id, app_id, " + quotedKey + " AS config_key FROM cloud_configs WHERE status = ? AND deleted_at IS NULL"
		args := []interface{}{cloudConfigMigrationStatusActive}
		if lastID != nil {
			query += " AND id > ?"
			args = append(args, *lastID)
		}
		query += " ORDER BY id ASC LIMIT ?"
		args = append(args, cloudConfigMigrationPageSize)

		var rows []cloudConfigMigrationRow
		if err := db.Raw(query, args...).Scan(&rows).Error; err != nil {
			return nil, fmt.Errorf("list active cloud configs for reconciliation: %w", err)
		}
		for _, row := range rows {
			if !row.Key.Valid {
				continue
			}
			group := cloudConfigMigrationGroup{appID: row.AppID, key: row.Key.String}
			groups[group] = append(groups[group], row.ID)
		}
		if len(rows) < cloudConfigMigrationPageSize {
			break
		}
		nextID := rows[len(rows)-1].ID
		lastID = &nextID
	}
	for group, ids := range groups {
		if len(ids) < 2 {
			delete(groups, group)
			continue
		}
		sort.Strings(ids)
		groups[group] = ids
	}
	return groups, nil
}

func sortedCloudConfigMigrationGroups(groups map[cloudConfigMigrationGroup][]string) []cloudConfigMigrationGroup {
	ordered := make([]cloudConfigMigrationGroup, 0, len(groups))
	for group := range groups {
		ordered = append(ordered, group)
	}
	sort.Slice(ordered, func(i, j int) bool {
		if ordered[i].appID == ordered[j].appID {
			return ordered[i].key < ordered[j].key
		}
		return ordered[i].appID < ordered[j].appID
	})
	return ordered
}

func upsertCloudConfigReconciliationCase(db *gorm.DB, group cloudConfigMigrationGroup, groupIDs []string, now time.Time) error {
	ids := append([]string(nil), groupIDs...)
	sort.Strings(ids)
	caseRecord := cloudConfigReconciliationCaseRow{
		AppID:     group.appID,
		Key:       group.key,
		ConfigIDs: strings.Join(ids, ","),
		Status:    cloudConfigMigrationReconciliationPending,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := db.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "app_id"}, {Name: "config_key"}},
		DoUpdates: clause.Assignments(map[string]interface{}{
			"config_ids":          caseRecord.ConfigIDs,
			"status":              cloudConfigMigrationReconciliationPending,
			"resolved_config_id":  nil,
			"resolved_by_user_id": nil,
			"resolved_at":         nil,
			"updated_at":          now,
		}),
	}).Create(&caseRecord).Error; err != nil {
		return fmt.Errorf("upsert cloud config reconciliation case for %s/%s: %w", group.appID, group.key, err)
	}
	return nil
}

func deactivateDuplicateCloudConfigs(db *gorm.DB, group cloudConfigMigrationGroup, now time.Time, driver string) error {
	result := db.Table("cloud_configs").
		Where("app_id = ? AND "+cloudConfigKeyEqualsPredicate(driver)+" AND status = ? AND deleted_at IS NULL", group.appID, group.key, cloudConfigMigrationStatusActive).
		Updates(map[string]interface{}{
			"status":             cloudConfigMigrationStatusInactive,
			"client_visible_key": nil,
			"updated_at":         now,
		})
	if result.Error != nil {
		return fmt.Errorf("quarantine duplicate cloud configs for %s/%s: %w", group.appID, group.key, result.Error)
	}
	return nil
}

func synchronizeCloudConfigVisibleKeys(db *gorm.DB, now time.Time, driver string) error {
	quotedKey := cloudConfigKeyIdentifier(driver)
	if err := db.Exec(
		"UPDATE cloud_configs SET client_visible_key = "+quotedKey+", updated_at = ? WHERE status = ? AND deleted_at IS NULL",
		now, cloudConfigMigrationStatusActive,
	).Error; err != nil {
		return fmt.Errorf("synchronize active cloud config keys: %w", err)
	}
	result := db.Table("cloud_configs").
		Where("(status IS NULL OR status <> ? OR deleted_at IS NOT NULL) AND client_visible_key IS NOT NULL", cloudConfigMigrationStatusActive).
		Updates(map[string]interface{}{"client_visible_key": nil, "updated_at": now})
	if result.Error != nil {
		return fmt.Errorf("clear hidden cloud config keys: %w", result.Error)
	}
	return nil
}

func ensureCloudConfigVisibleKeyIndex(db *gorm.DB) error {
	if db.Migrator().HasIndex("cloud_configs", cloudConfigVisibleKeyIndex) {
		return nil
	}
	if err := db.Exec("CREATE UNIQUE INDEX " + cloudConfigVisibleKeyIndex + " ON cloud_configs(app_id, client_visible_key)").Error; err != nil {
		return fmt.Errorf("create cloud config visible key index: %w", err)
	}
	return nil
}

func cloudConfigKeyIdentifier(driver string) string {
	if driver == "mysql" {
		return "`key`"
	}
	return "\"key\""
}

func cloudConfigKeyEqualsPredicate(driver string) string {
	if driver == "mysql" {
		return "BINARY `key` = BINARY ?"
	}
	return cloudConfigKeyIdentifier(driver) + " = ?"
}
