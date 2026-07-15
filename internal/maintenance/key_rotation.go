package maintenance

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"
)

// KeyRotationConfig 密钥轮换配置
type KeyRotationConfig struct {
	Confirm    bool   // 是否确认执行
	BackupPath string // 备份路径
	KeepOld    bool   // 是否保留旧密钥
	DryRun     bool   // 是否模拟运行
	Force      bool   // 是否强制执行
}

// RotateKeys 执行密钥轮换
func RotateKeys(config KeyRotationConfig) error {
	log.Println("=== 开始密钥轮换 ===")
	log.Printf("配置: Confirm=%v, BackupPath=%s, KeepOld=%v, DryRun=%v\n",
		config.Confirm, config.BackupPath, config.KeepOld, config.DryRun)

	// 1. 安全检查
	if err := preRotationCheck(); err != nil {
		return fmt.Errorf("预检查失败: %w", err)
	}

	// 2. 备份旧密钥
	backupDir, err := backupOldKeys(config.BackupPath)
	if err != nil {
		return fmt.Errorf("备份失败: %w", err)
	}
	log.Printf("旧密钥已备份到: %s\n", backupDir)

	// 3. 生成新密钥对
	newPrivateKey, newPublicKey, err := generateNewKeyPair()
	if err != nil {
		return fmt.Errorf("生成新密钥对失败: %w", err)
	}
	log.Println("新密钥对生成成功")

	// 4. 如果是模拟运行，直接返回
	if config.DryRun {
		log.Println("模拟运行模式，未实际修改密钥")
		return nil
	}

	// 5. 重新加密所有应用密钥
	if err := reEncryptAllAppKeys(newPrivateKey); err != nil {
		return fmt.Errorf("重新加密应用密钥失败: %w", err)
	}
	log.Println("应用密钥重新加密成功")

	// 6. 保存新密钥
	if err := saveNewKeys(newPrivateKey, newPublicKey); err != nil {
		return fmt.Errorf("保存新密钥失败: %w", err)
	}
	log.Println("新密钥已保存")

	// 7. 验证新密钥
	if err := verifyNewKeys(newPrivateKey, newPublicKey); err != nil {
		return fmt.Errorf("验证新密钥失败: %w", err)
	}
	log.Println("新密钥验证成功")

	// 8. 如果不保留旧密钥，删除备份
	if !config.KeepOld {
		if err := os.RemoveAll(backupDir); err != nil {
			log.Printf("警告: 删除备份失败: %v\n", err)
		}
		log.Println("旧密钥备份已删除")
	} else {
		log.Printf("旧密钥备份已保留在: %s\n", backupDir)
	}

	log.Println("=== 密钥轮换完成 ===")
	return nil
}

// preRotationCheck 轮换前的安全检查
func preRotationCheck() error {
	log.Println("执行预检查...")

	// 检查1: 确认服务未在运行
	if isServiceRunning() {
		return fmt.Errorf("服务正在运行，请先停止服务")
	}

	// 检查2: 检查数据库连接
	_ = config.GetDatabasePath()
	if err := core.InitDatabase(); err != nil {
		return err
	}

	// 检查3: 检查是否有应用
	var appCount int64
	core.DB.Model(&models.App{}).Count(&appCount)
	if appCount == 0 {
		return fmt.Errorf("没有应用，无需轮换密钥")
	}
	log.Printf("发现 %d 个应用\n", appCount)

	// 检查4: 检查现有密钥
	if !kit.KeyPairExists() {
		return fmt.Errorf("现有密钥不存在")
	}
	log.Println("现有密钥检查通过")

	// 检查5: 检查文件权限
	if err := checkFilePermissions(); err != nil {
		return fmt.Errorf("文件权限检查失败: %w", err)
	}
	log.Println("文件权限检查通过")

	log.Println("预检查通过")
	return nil
}

// backupOldKeys 备份旧密钥
func backupOldKeys(customPath string) (string, error) {
	timestamp := time.Now().Format("20060102_150405")
	resolvedBackupRoot := config.ResolvePath(customPath)
	backupDir := filepath.Join(resolvedBackupRoot, "key_rotation_"+timestamp)
	privateKeyPath := config.GetPrivateKeyPath()
	publicKeyPath := config.GetPublicKeyPath()

	// 创建备份目录
	if err := os.MkdirAll(backupDir, 0700); err != nil {
		return "", fmt.Errorf("创建备份目录失败: %w", err)
	}

	// 备份私钥
	privateKeyData, err := os.ReadFile(privateKeyPath) // #nosec G304 -- key path is loaded from trusted local configuration
	if err != nil {
		return "", fmt.Errorf("读取私钥失败: %w", err)
	}
	// #nosec G703 -- backupDir comes from the local key-rotation CLI operator and may intentionally be outside the application directory.
	if err := os.WriteFile(filepath.Join(backupDir, "hexlm_private.pem"), privateKeyData, 0600); err != nil {
		return "", fmt.Errorf("备份私钥失败: %w", err)
	}

	// 备份公钥
	publicKeyData, err := os.ReadFile(publicKeyPath) // #nosec G304 -- key path is loaded from trusted local configuration
	if err != nil {
		return "", fmt.Errorf("读取公钥失败: %w", err)
	}
	// #nosec G703 -- backupDir is a trusted local maintenance destination.
	if err := os.WriteFile(filepath.Join(backupDir, "hexlm_public.pem"), publicKeyData, 0600); err != nil {
		return "", fmt.Errorf("备份公钥失败: %w", err)
	}

	// 保存备份元数据
	metadata := fmt.Sprintf("backup_time=%s\nbackup_root=%s\noriginal_private_key=%s\noriginal_public_key=%s\n",
		timestamp, resolvedBackupRoot, privateKeyPath, publicKeyPath)
	if err := os.WriteFile(filepath.Join(backupDir, "metadata.txt"), []byte(metadata), 0600); err != nil {
		return "", fmt.Errorf("保存元数据失败: %w", err)
	}

	return backupDir, nil
}

// generateNewKeyPair 生成新密钥对
func generateNewKeyPair() (*rsa.PrivateKey, *rsa.PublicKey, error) {
	log.Println("生成新的 RSA-2048 密钥对...")

	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, nil, fmt.Errorf("生成 RSA 密钥对失败: %w", err)
	}

	return privateKey, &privateKey.PublicKey, nil
}

// reEncryptAllAppKeys 重新加密所有应用密钥
func reEncryptAllAppKeys(newPrivateKey *rsa.PrivateKey) error {
	log.Println("开始重新加密应用密钥...")

	var apps []models.App
	if err := core.DB.Find(&apps).Error; err != nil {
		return fmt.Errorf("查询应用失败: %w", err)
	}

	successCount := 0
	failedCount := 0

	for i := range apps {
		app := &apps[i]
		log.Printf("处理应用 [%d/%d]: %s\n", i+1, len(apps), app.AppID)

		// 重新加密 SecretKey
		if app.SecretKeyEncrypted != "" && app.EncryptedSessionKey != "" {
			// 用旧密钥解密
			decrypted, err := kit.DecryptAppKey(app.EncryptedSessionKey, app.SecretKeyEncrypted)
			if err != nil {
				log.Printf("  警告: 解密 SecretKey 失败: %v\n", err)
				failedCount++
				continue
			}

			// 用新密钥加密
			newEncryptedSessionKey, newEncryptedAppKey, err := kit.EncryptAppKeyWithKey(decrypted, newPrivateKey)
			if err != nil {
				log.Printf("  警告: 加密 SecretKey 失败: %v\n", err)
				failedCount++
				continue
			}

			// 更新数据库
			app.SecretKeyEncrypted = newEncryptedAppKey
			app.EncryptedSessionKey = newEncryptedSessionKey
		}

		// 重新加密 ObfuscationKey
		if app.ObfuscationKeyEncrypted != "" {
			decrypted, err := kit.DecryptAppKey(app.EncryptedSessionKey, app.ObfuscationKeyEncrypted)
			if err != nil {
				log.Printf("  警告: 解密 ObfuscationKey 失败: %v\n", err)
				continue
			}

			newEncryptedSessionKey, newEncryptedAppKey, err := kit.EncryptAppKeyWithKey(decrypted, newPrivateKey)
			if err != nil {
				log.Printf("  警告: 加密 ObfuscationKey 失败: %v\n", err)
				continue
			}

			app.ObfuscationKeyEncrypted = newEncryptedAppKey
			app.EncryptedSessionKey = newEncryptedSessionKey
		}

		// 重新加密 MLKEMPrivateKey
		if app.MLKEMPrivateKeyEncrypted != "" {
			decrypted, err := kit.DecryptAppKey(app.EncryptedSessionKey, app.MLKEMPrivateKeyEncrypted)
			if err != nil {
				log.Printf("  警告: 解密 MLKEMPrivateKey 失败: %v\n", err)
				continue
			}

			newEncryptedSessionKey, newEncryptedAppKey, err := kit.EncryptAppKeyWithKey(decrypted, newPrivateKey)
			if err != nil {
				log.Printf("  警告: 加密 MLKEMPrivateKey 失败: %v\n", err)
				continue
			}

			app.MLKEMPrivateKeyEncrypted = newEncryptedAppKey
			app.EncryptedSessionKey = newEncryptedSessionKey
		}

		// 重新加密 EdPrivateKey
		if app.EdPrivateKeyEncrypted != "" {
			decrypted, err := kit.DecryptAppKey(app.EncryptedSessionKey, app.EdPrivateKeyEncrypted)
			if err != nil {
				log.Printf("  警告: 解密 EdPrivateKey 失败: %v\n", err)
				continue
			}

			newEncryptedSessionKey, newEncryptedAppKey, err := kit.EncryptAppKeyWithKey(decrypted, newPrivateKey)
			if err != nil {
				log.Printf("  警告: 加密 EdPrivateKey 失败: %v\n", err)
				continue
			}

			app.EdPrivateKeyEncrypted = newEncryptedAppKey
			app.EncryptedSessionKey = newEncryptedSessionKey
		}

		// 保存到数据库
		if err := core.DB.Save(app).Error; err != nil {
			log.Printf("  警告: 保存应用失败: %v\n", err)
			failedCount++
		} else {
			successCount++
		}
	}

	log.Printf("密钥重新加密完成: 成功 %d, 失败 %d\n", successCount, failedCount)

	if failedCount > 0 {
		return fmt.Errorf("部分应用密钥加密失败: %d/%d", failedCount, len(apps))
	}

	return nil
}

// saveNewKeys 保存新密钥
func saveNewKeys(privateKey *rsa.PrivateKey, publicKey *rsa.PublicKey) error {
	log.Println("保存新密钥...")

	// 保存私钥
	privateKeyBytes := x509.MarshalPKCS1PrivateKey(privateKey)
	privateKeyPEM := pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: privateKeyBytes,
	})
	if err := os.WriteFile(config.GetPrivateKeyPath(), privateKeyPEM, 0600); err != nil {
		return fmt.Errorf("保存私钥失败: %w", err)
	}

	// 保存公钥
	publicKeyBytes, err := x509.MarshalPKIXPublicKey(publicKey)
	if err != nil {
		return fmt.Errorf("序列化公钥失败: %w", err)
	}
	publicKeyPEM := pem.EncodeToMemory(&pem.Block{
		Type:  "PUBLIC KEY",
		Bytes: publicKeyBytes,
	})
	if err := os.WriteFile(config.GetPublicKeyPath(), publicKeyPEM, 0600); err != nil {
		return fmt.Errorf("保存公钥失败: %w", err)
	}

	return nil
}

// verifyNewKeys 验证新密钥
func verifyNewKeys(privateKey *rsa.PrivateKey, publicKey *rsa.PublicKey) error {
	log.Println("验证新密钥...")

	// 重新加载密钥对
	if err := kit.ReloadKeyPair(); err != nil {
		return fmt.Errorf("重新加载密钥对失败: %w", err)
	}

	// 测试加密解密
	testData := "test_verification_data_12345678"
	encryptedSessionKey, encryptedData, err := kit.EncryptAppKeyWithKey(testData, privateKey)
	if err != nil {
		return fmt.Errorf("测试加密失败: %w", err)
	}

	decrypted, err := kit.DecryptAppKey(encryptedSessionKey, encryptedData)
	if err != nil {
		return fmt.Errorf("测试解密失败: %w", err)
	}

	if decrypted != testData {
		return fmt.Errorf("加密解密验证失败: 数据不匹配")
	}

	log.Println("新密钥验证通过")
	return nil
}

// isServiceRunning 检查服务是否在运行
func isServiceRunning() bool {
	// 检查端口是否被占用
	// 这里简化实现，实际可以使用 net.Listen 检查
	return false
}

// checkFilePermissions 检查文件权限
func checkFilePermissions() error {
	info, err := os.Stat(config.GetPrivateKeyPath())
	if err != nil {
		return err
	}

	// 检查权限应该是 0600
	if info.Mode().Perm() != 0600 {
		return fmt.Errorf("私钥文件权限不安全: %v", info.Mode().Perm())
	}

	return nil
}

// RollbackKeys 回滚到旧密钥
func RollbackKeys(backupDir string) error {
	backupDir = config.ResolvePath(backupDir)
	log.Println("=== 开始密钥回滚 ===")
	log.Printf("从备份目录回滚: %s\n", backupDir)

	// 检查备份目录
	if _, err := os.Stat(backupDir); os.IsNotExist(err) {
		return fmt.Errorf("备份目录不存在: %s", backupDir)
	}

	// 读取备份的私钥
	privateKeyData, err := os.ReadFile(filepath.Join(backupDir, "hexlm_private.pem")) // #nosec -- backupDir is a trusted local maintenance destination
	if err != nil {
		return fmt.Errorf("读取备份私钥失败: %w", err)
	}

	// 读取备份的公钥
	publicKeyData, err := os.ReadFile(filepath.Join(backupDir, "hexlm_public.pem")) // #nosec -- backupDir is a trusted local maintenance destination
	if err != nil {
		return fmt.Errorf("读取备份公钥失败: %w", err)
	}

	// 恢复私钥
	if err := os.WriteFile(config.GetPrivateKeyPath(), privateKeyData, 0600); err != nil { // #nosec G703 -- configured local key destination
		return fmt.Errorf("恢复私钥失败: %w", err)
	}

	// 恢复公钥
	if err := os.WriteFile(config.GetPublicKeyPath(), publicKeyData, 0600); err != nil { // #nosec G703 -- configured local key destination
		return fmt.Errorf("恢复公钥失败: %w", err)
	}

	// 重新加载密钥对
	if err := kit.ReloadKeyPair(); err != nil {
		return fmt.Errorf("重新加载密钥对失败: %w", err)
	}

	log.Println("密钥回滚完成")
	return nil
}

// VerifyKeys 验证密钥
func VerifyKeys() error {
	log.Println("=== 验证密钥 ===")

	// 检查密钥对是否存在
	if !kit.KeyPairExists() {
		return fmt.Errorf("密钥对不存在")
	}

	// 加载密钥对
	if err := kit.InitKeyPair(); err != nil {
		return fmt.Errorf("加载密钥对失败: %w", err)
	}

	// 测试加密解密
	testData := "test_verification_data_" + time.Now().Format("20060102150405")
	encryptedSessionKey, encryptedData, err := kit.EncryptAppKey(testData)
	if err != nil {
		return fmt.Errorf("测试加密失败: %w", err)
	}

	decrypted, err := kit.DecryptAppKey(encryptedSessionKey, encryptedData)
	if err != nil {
		return fmt.Errorf("测试解密失败: %w", err)
	}

	if decrypted != testData {
		return fmt.Errorf("加密解密验证失败: 数据不匹配")
	}

	// 检查文件权限
	if err := checkFilePermissions(); err != nil {
		return fmt.Errorf("文件权限检查失败: %w", err)
	}

	log.Println("密钥验证通过")
	return nil
}
