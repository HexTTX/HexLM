package maintenance

import (
	"fmt"
	"log"

	"hexmlm/config"
	"hexmlm/database/core"
	"hexmlm/internal/kit"
)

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

	// 3. 查询所有应用（使用原始SQL避免触发AfterFind钩子）
	type AppData struct {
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

	var apps []AppData
	if err := core.DB.Raw(`
		SELECT app_id, secret_key, obfuscation_key, mlkem_private_key, ed_private_key,
		       secret_key_encrypted, obfuscation_key_encrypted, mlkem_private_key_encrypted, ed_private_key_encrypted,
		       encrypted_session_key
		FROM apps
	`).Scan(&apps).Error; err != nil {
		return fmt.Errorf("查询应用失败: %w", err)
	}

	if len(apps) == 0 {
		log.Println("没有应用需要迁移")
		return nil
	}

	log.Printf("发现 %d 个应用\n", len(apps))

	// 4. 迁移每个应用的密钥
	successCount := 0
	failedCount := 0
	skippedCount := 0

	for i := range apps {
		app := &apps[i]
		log.Printf("处理应用 [%d/%d]: %s\n", i+1, len(apps), app.AppID)

		// 检查是否有需要迁移的密钥
		hasPlaintextKeys := (app.SecretKey != "" && app.SecretKeyEncrypted == "") ||
			(app.ObfuscationKey != "" && app.ObfuscationKeyEncrypted == "") ||
			(app.MLKEMPrivateKey != "" && app.MLKEMPrivateKeyEncrypted == "") ||
			(app.EdPrivateKey != "" && app.EdPrivateKeyEncrypted == "")

		if !hasPlaintextKeys {
			log.Printf("  应用无需更新\n")
			skippedCount++
			continue
		}

		// 为该应用生成一个会话密钥
		encryptedSessionKey := ""
		var err error

		// 迁移 SecretKey
		if app.SecretKey != "" && app.SecretKeyEncrypted == "" {
			log.Printf("  迁移 SecretKey...")
			var encryptedAppKey string
			encryptedSessionKey, encryptedAppKey, err = kit.EncryptAppKey(app.SecretKey)
			if err != nil {
				log.Printf("  错误: 加密 SecretKey 失败: %v\n", err)
				failedCount++
				continue
			}
			app.SecretKeyEncrypted = encryptedAppKey
			app.SecretKey = "" // 清空明文
			log.Printf("  [OK] SecretKey 已加密\n")
		}

		// 迁移 ObfuscationKey（使用相同的会话密钥）
		if app.ObfuscationKey != "" && app.ObfuscationKeyEncrypted == "" {
			log.Printf("  迁移 ObfuscationKey...")
			var encryptedAppKey string
			if encryptedSessionKey == "" {
				encryptedSessionKey, encryptedAppKey, err = kit.EncryptAppKey(app.ObfuscationKey)
			} else {
				// 使用相同的会话密钥加密
				encryptedAppKey, err = kit.EncryptAppKeyWithSessionKey(app.ObfuscationKey, encryptedSessionKey)
			}
			if err != nil {
				log.Printf("  错误: 加密 ObfuscationKey 失败: %v\n", err)
				failedCount++
				continue
			}
			app.ObfuscationKeyEncrypted = encryptedAppKey
			app.ObfuscationKey = "" // 清空明文
			log.Printf("  [OK] ObfuscationKey 已加密\n")
		}

		// 迁移 MLKEMPrivateKey（使用相同的会话密钥）
		if app.MLKEMPrivateKey != "" && app.MLKEMPrivateKeyEncrypted == "" {
			log.Printf("  迁移 MLKEMPrivateKey...")
			var encryptedAppKey string
			if encryptedSessionKey == "" {
				encryptedSessionKey, encryptedAppKey, err = kit.EncryptAppKey(app.MLKEMPrivateKey)
			} else {
				// 使用相同的会话密钥加密
				encryptedAppKey, err = kit.EncryptAppKeyWithSessionKey(app.MLKEMPrivateKey, encryptedSessionKey)
			}
			if err != nil {
				log.Printf("  错误: 加密 MLKEMPrivateKey 失败: %v\n", err)
				failedCount++
				continue
			}
			app.MLKEMPrivateKeyEncrypted = encryptedAppKey
			app.MLKEMPrivateKey = "" // 清空明文
			log.Printf("  [OK] MLKEMPrivateKey 已加密\n")
		}

		// 迁移 EdPrivateKey（使用相同的会话密钥）
		if app.EdPrivateKey != "" && app.EdPrivateKeyEncrypted == "" {
			log.Printf("  迁移 EdPrivateKey...")
			var encryptedAppKey string
			if encryptedSessionKey == "" {
				encryptedSessionKey, encryptedAppKey, err = kit.EncryptAppKey(app.EdPrivateKey)
			} else {
				// 使用相同的会话密钥加密
				encryptedAppKey, err = kit.EncryptAppKeyWithSessionKey(app.EdPrivateKey, encryptedSessionKey)
			}
			if err != nil {
				log.Printf("  错误: 加密 EdPrivateKey 失败: %v\n", err)
				failedCount++
				continue
			}
			app.EdPrivateKeyEncrypted = encryptedAppKey
			app.EdPrivateKey = "" // 清空明文
			log.Printf("  [OK] EdPrivateKey 已加密\n")
		}

		// 保存更新
		result := core.DB.Exec(`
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
			log.Printf("  错误: 保存应用失败: %v\n", result.Error)
			failedCount++
		} else if result.RowsAffected == 0 {
			log.Printf("  警告: 应用未更新\n")
		} else {
			successCount++
			log.Printf("  [OK] 应用已更新\n")
		}
	}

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
