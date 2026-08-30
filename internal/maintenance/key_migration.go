/******************************************************************************
 *  File: internal/maintenance/key_migration.go
 *  Description: Maintenance task for key / migration, providing appKeyMigrationData
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package maintenance

import (
	"fmt"
	"log"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/internal/kit"
)

type appKeyMigrationData struct {
	AppID                    string
	SecretKey                string
	ObfuscationKey           string
	MLKEMPrivateKey          string
	EdPrivateKey             string
	SecretKeyEncrypted       string
	ObfuscationKeyEncrypted  string
	MLKEMPrivateKeyEncrypted string
	EdPrivateKeyEncrypted    string
	EncryptedSessionKey      string
}

// migrateAppKeyData encrypts every legacy plaintext field with one durable
// session key. An existing session key is reused so a partial migration cannot
// create a second, incompatible key for the same application.
func migrateAppKeyData(app *appKeyMigrationData) error {
	encryptedSessionKey := app.EncryptedSessionKey
	fields := []appKeyMigrationField{
		{"SecretKey", &app.SecretKey, &app.SecretKeyEncrypted},
		{"ObfuscationKey", &app.ObfuscationKey, &app.ObfuscationKeyEncrypted},
		{"MLKEMPrivateKey", &app.MLKEMPrivateKey, &app.MLKEMPrivateKeyEncrypted},
		{"EdPrivateKey", &app.EdPrivateKey, &app.EdPrivateKeyEncrypted},
	}
	for _, field := range fields {
		if err := field.migrate(&encryptedSessionKey); err != nil {
			return err
		}
	}

	app.EncryptedSessionKey = encryptedSessionKey
	return nil
}

type appKeyMigrationField struct {
	name      string
	plaintext *string
	encrypted *string
}

func (field appKeyMigrationField) migrate(sessionKey *string) error {
	if *field.plaintext == "" || *field.encrypted != "" {
		return nil
	}

	var err error
	if *sessionKey == "" {
		*sessionKey, *field.encrypted, err = kit.EncryptAppKey(*field.plaintext)
	} else {
		*field.encrypted, err = kit.EncryptAppKeyWithSessionKey(*field.plaintext, *sessionKey)
	}
	if err != nil {
		return fmt.Errorf("加密 %s 失败: %w", field.name, err)
	}
	*field.plaintext = ""
	return nil
}

// MigrateExistingKeys 迁移现有密钥到加密存储
func MigrateExistingKeys() error {
	log.Println("=== 开始迁移现有密钥 ===")

	// 1. 初始化数据库
	_ = config.GetDatabasePath()
	if err := core.InitDatabase(); err != nil {
		return err
	}

	// 2. 初始化 RSA 密钥对
	if err := kit.InitKeyPair(); err != nil {
		return fmt.Errorf("初始化 RSA 密钥对失败: %w", err)
	}
	log.Println("RSA 密钥对初始化成功")

	apps, err := loadMigrationApps()
	if err != nil {
		return fmt.Errorf("查询应用失败: %w", err)
	}

	if len(apps) == 0 {
		log.Println("没有应用需要迁移")
		return nil
	}

	log.Printf("发现 %d 个应用\n", len(apps))

	// 3. 迁移每个应用的密钥并保留逐应用的失败统计。
	successCount, failedCount, skippedCount := migrateApplications(apps)

	// 5. 输出统计
	log.Printf("\n=== 迁移完成 ===")
	log.Printf("总计: %d 个应用\n", len(apps))
	log.Printf("成功: %d\n", successCount)
	log.Printf("失败: %d\n", failedCount)
	log.Printf("跳过: %d\n", skippedCount)

	if failedCount > 0 {
		return fmt.Errorf("部分应用迁移失败: %d/%d", failedCount, len(apps))
	}

	return nil
}

func loadMigrationApps() ([]appKeyMigrationData, error) {
	var apps []appKeyMigrationData
	err := core.ActiveDB().Raw(`
		SELECT app_id, secret_key, obfuscation_key, mlkem_private_key, ed_private_key,
		       secret_key_encrypted, obfuscation_key_encrypted, mlkem_private_key_encrypted, ed_private_key_encrypted,
		       encrypted_session_key
		FROM apps
	`).Scan(&apps).Error
	return apps, err
}

func migrateApplications(apps []appKeyMigrationData) (successCount, failedCount, skippedCount int) {
	for i := range apps {
		app := &apps[i]
		log.Printf("处理应用 [%d/%d]: %s\n", i+1, len(apps), app.AppID)
		if !hasPlaintextKeys(app) {
			log.Printf("  应用无需更新\n")
			skippedCount++
			continue
		}
		updated, err := migrateAndPersistApp(app)
		if err != nil {
			log.Printf("  错误: %v\n", err)
			failedCount++
			continue
		}
		if !updated {
			continue
		}
		successCount++
		log.Printf("  [OK] 应用已更新\n")
	}
	return successCount, failedCount, skippedCount
}

func hasPlaintextKeys(app *appKeyMigrationData) bool {
	return (app.SecretKey != "" && app.SecretKeyEncrypted == "") ||
		(app.ObfuscationKey != "" && app.ObfuscationKeyEncrypted == "") ||
		(app.MLKEMPrivateKey != "" && app.MLKEMPrivateKeyEncrypted == "") ||
		(app.EdPrivateKey != "" && app.EdPrivateKeyEncrypted == "")
}

func migrateAndPersistApp(app *appKeyMigrationData) (bool, error) {
	if err := migrateAppKeyData(app); err != nil {
		return false, err
	}
	result := core.ActiveDB().Exec(`
		UPDATE apps SET
			secret_key = ?, obfuscation_key = ?, mlkem_private_key = ?, ed_private_key = ?,
			secret_key_encrypted = ?, obfuscation_key_encrypted = ?,
			mlkem_private_key_encrypted = ?, ed_private_key_encrypted = ?,
			encrypted_session_key = ?
		WHERE app_id = ?
	`, app.SecretKey, app.ObfuscationKey, app.MLKEMPrivateKey, app.EdPrivateKey,
		app.SecretKeyEncrypted, app.ObfuscationKeyEncrypted,
		app.MLKEMPrivateKeyEncrypted, app.EdPrivateKeyEncrypted,
		app.EncryptedSessionKey, app.AppID)
	if result.Error != nil {
		return false, fmt.Errorf("保存应用失败: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		log.Printf("  警告: 应用未更新\n")
		return false, nil
	}
	return true, nil
}
