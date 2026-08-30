/******************************************************************************
 *  File: internal/maintenance/key_rotation.go
 *  Description: Maintenance task for key / rotation, providing KeyRotationConfig and related types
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
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"gorm.io/gorm"
)

// 密钥轮换期间使用的私钥/公钥文件名常量。
const (
	backupPrivateKeyFileName = "hexlm_private.pem"
	backupPublicKeyFileName  = "hexlm_public.pem"
)

// KeyRotationConfig 密钥轮换配置
type KeyRotationConfig struct {
	Confirm    bool   // 是否确认执行
	BackupPath string // 备份路径
	KeepOld    bool   // 是否保留旧密钥
	DryRun     bool   // 是否模拟运行
	Force      bool   // 是否强制执行
}

type keyRotationState struct {
	Version   string `json:"version"`
	State     string `json:"state"`
	BackupDir string `json:"backup_dir"`
	StagedDir string `json:"staged_dir"`
	StartedAt string `json:"started_at"`
}

type rotatableAppKeys struct {
	AppID                     string
	EncryptedSessionKey       string
	SecretKeyEncrypted        string
	ObfuscationKeyEncrypted   string
	SignKeyEncrypted          string
	MLKEMPrivateKeyEncrypted  string
	EdPrivateKeyEncrypted     string
	X25519PrivateKeyEncrypted string
}

type rotationField struct {
	name  string
	value *string
}

func rotationStatePath() string {
	return filepath.Join(config.GetDataDir(), "key_rotation_state.json")
}

func writeKeyRotationState(state keyRotationState) error {
	if err := os.MkdirAll(filepath.Dir(rotationStatePath()), 0700); err != nil {
		return err
	}
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	tmpPath := rotationStatePath() + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0600); err != nil {
		return err
	}
	previousPath := rotationStatePath() + ".previous"
	_ = os.Remove(previousPath)
	if err := os.Rename(rotationStatePath(), previousPath); err != nil && !os.IsNotExist(err) {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, rotationStatePath()); err != nil {
		_ = os.Remove(tmpPath)
		if _, restoreErr := os.Stat(previousPath); restoreErr == nil {
			_ = os.Rename(previousPath, rotationStatePath())
		}
		return err
	}
	_ = os.Remove(previousPath)
	return nil
}

func readKeyRotationState() (keyRotationState, error) {
	data, err := os.ReadFile(rotationStatePath())
	if err != nil {
		if os.IsNotExist(err) {
			return keyRotationState{}, nil
		}
		return keyRotationState{}, err
	}
	var state keyRotationState
	if err := json.Unmarshal(data, &state); err != nil {
		return keyRotationState{}, fmt.Errorf("解析密钥轮换状态失败: %w", err)
	}
	return state, nil
}

func clearKeyRotationState(state keyRotationState) error {
	if err := os.Remove(rotationStatePath()); err != nil && !os.IsNotExist(err) {
		return err
	}
	if state.StagedDir != "" {
		if err := os.RemoveAll(state.StagedDir); err != nil {
			return err
		}
	}
	return nil
}

// RotateKeys 执行密钥轮换
func RotateKeys(rotationConfig KeyRotationConfig) error {
	log.Println("=== 开始密钥轮换 ===")
	log.Printf("配置: Confirm=%v, BackupPath=%s, KeepOld=%v, DryRun=%v\n",
		rotationConfig.Confirm, rotationConfig.BackupPath, rotationConfig.KeepOld, rotationConfig.DryRun)
	if err := validateKeyRotationRequest(rotationConfig); err != nil {
		return err
	}

	// 1. 安全检查
	if err := preRotationCheck(); err != nil {
		return fmt.Errorf("预检查失败: %w", err)
	}
	if rotationConfig.DryRun {
		log.Println("模拟运行模式，未实际修改密钥")
		return nil
	}
	if err := recoverPendingKeyRotation(); err != nil {
		return fmt.Errorf("恢复未完成的密钥轮换失败: %w", err)
	}

	// 2. 备份旧密钥
	backupDir, err := backupOldKeys(rotationConfig.BackupPath)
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

	oldPrivateKey, err := loadPrivateKeyFromFile(config.GetPrivateKeyPath())
	if err != nil {
		return fmt.Errorf("加载旧私钥失败: %w", err)
	}
	stagedDir := filepath.Join(backupDir, "staged")
	if err := saveKeyPairFiles(stagedDir, newPrivateKey, newPublicKey); err != nil {
		return fmt.Errorf("暂存新密钥失败: %w", err)
	}
	rotationState := keyRotationState{
		Version:   time.Now().UTC().Format("20060102T150405.000000000Z"),
		State:     "prepared",
		BackupDir: backupDir,
		StagedDir: stagedDir,
		StartedAt: time.Now().UTC().Format(time.RFC3339Nano),
	}
	if err := writeKeyRotationState(rotationState); err != nil {
		return fmt.Errorf("记录轮换状态失败: %w", err)
	}

	// 4. 重新加密所有应用密钥
	afterEncryption, err := reencryptAppKeysDuringRotation(rotationState, oldPrivateKey, newPrivateKey)
	if err != nil {
		return err
	}

	// 5+6. 激活暂存密钥并验证
	if err := activateAndVerifyNewKeys(afterEncryption, newPrivateKey, newPublicKey); err != nil {
		return err
	}

	// 7. 如果不保留旧密钥，删除备份
	if !rotationConfig.KeepOld {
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

// validateKeyRotationRequest 校验轮换前提：确认标记与生产环境主盐。
func validateKeyRotationRequest(rotationConfig KeyRotationConfig) error {
	if !rotationConfig.DryRun && !rotationConfig.Confirm {
		return fmt.Errorf("密钥轮换需要 Confirm=true")
	}
	if strings.EqualFold(config.GetAppEnvironment(), "production") {
		if err := kit.ValidateConfiguredMasterSalt(); err != nil {
			return fmt.Errorf("生产密钥轮换需要有效主盐: %w", err)
		}
	}
	return nil
}

// reencryptAppKeysDuringRotation 记录重加密状态并迁移所有应用密钥。
func reencryptAppKeysDuringRotation(rotationState keyRotationState, oldPrivateKey, newPrivateKey *rsa.PrivateKey) (keyRotationState, error) {
	rotationState.State = "reencrypting"
	if err := writeKeyRotationState(rotationState); err != nil {
		return rotationState, fmt.Errorf("记录重加密状态失败: %w", err)
	}
	if err := reEncryptAllAppKeys(core.ActiveDB(), oldPrivateKey, newPrivateKey); err != nil {
		return rotationState, fmt.Errorf("重新加密应用密钥失败: %w", err)
	}
	log.Println("应用密钥重新加密成功")

	rotationState.State = "db_committed"
	if err := writeKeyRotationState(rotationState); err != nil {
		return rotationState, fmt.Errorf("记录数据库提交状态失败: %w", err)
	}
	return rotationState, nil
}

// activateAndVerifyNewKeys 激活已验证的暂存密钥并在成功后清理状态文件。
func activateAndVerifyNewKeys(rotationState keyRotationState, newPrivateKey *rsa.PrivateKey, newPublicKey *rsa.PublicKey) error {
	if err := activateStagedKeys(rotationState, newPrivateKey, newPublicKey); err != nil {
		return fmt.Errorf("激活新密钥失败: %w", err)
	}
	log.Println("新密钥已保存")

	if err := verifyNewKeys(newPrivateKey, newPublicKey); err != nil {
		return fmt.Errorf("验证新密钥失败: %w", err)
	}
	rotationState.State = "committed"
	if err := clearKeyRotationState(rotationState); err != nil {
		return fmt.Errorf("清理轮换状态失败: %w", err)
	}
	log.Println("新密钥验证成功")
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
	if err := core.ActiveDB().Model(&models.App{}).Count(&appCount).Error; err != nil {
		return fmt.Errorf("检查应用数量失败: %w", err)
	}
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
	if err := os.WriteFile(filepath.Join(backupDir, backupPrivateKeyFileName), privateKeyData, 0600); err != nil {
		return "", fmt.Errorf("备份私钥失败: %w", err)
	}

	// 备份公钥
	publicKeyData, err := os.ReadFile(publicKeyPath) // #nosec G304 -- key path is loaded from trusted local configuration
	if err != nil {
		return "", fmt.Errorf("读取公钥失败: %w", err)
	}
	// #nosec G703 -- backupDir is a trusted local maintenance destination.
	if err := os.WriteFile(filepath.Join(backupDir, backupPublicKeyFileName), publicKeyData, 0600); err != nil {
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

func saveKeyPairFiles(dir string, privateKey *rsa.PrivateKey, publicKey *rsa.PublicKey) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	privateKeyPEM, err := kit.EncryptedPrivateKeyPEM(privateKey)
	if err != nil {
		return fmt.Errorf("加密私钥失败: %w", err)
	}
	publicKeyPEM, err := encodePublicKeyPEM(publicKey)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, backupPrivateKeyFileName), privateKeyPEM, 0600); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, backupPublicKeyFileName), publicKeyPEM, 0600); err != nil {
		return err
	}
	return nil
}

func loadPrivateKeyFromFile(path string) (*rsa.PrivateKey, error) {
	data, err := readKeyFile(path)
	if err != nil {
		return nil, err
	}
	privateKey, _, err := kit.ParsePrivateKeyPEM(data)
	if err != nil {
		return nil, fmt.Errorf("解析私钥失败: %w", err)
	}
	return privateKey, nil
}

func loadPublicKeyFromFile(path string) (*rsa.PublicKey, error) {
	data, err := readKeyFile(path)
	if err != nil {
		return nil, err
	}
	publicKey, err := parsePublicKeyPEM(data)
	if err != nil {
		return nil, fmt.Errorf("解析公钥失败: %w", err)
	}
	return publicKey, nil
}

func readKeyFile(path string) ([]byte, error) {
	cleanPath := filepath.Clean(path)
	root, err := os.OpenRoot(filepath.Dir(cleanPath))
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	return root.ReadFile(filepath.Base(cleanPath))
}

func encodePublicKeyPEM(publicKey *rsa.PublicKey) ([]byte, error) {
	if publicKey == nil {
		return nil, fmt.Errorf("公钥为空")
	}
	der, err := x509.MarshalPKIXPublicKey(publicKey)
	if err != nil {
		return nil, fmt.Errorf("序列化公钥失败: %w", err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}), nil
}

func parsePublicKeyPEM(data []byte) (*rsa.PublicKey, error) {
	block, rest := pem.Decode(data)
	if block == nil || len(bytes.TrimSpace(rest)) != 0 {
		return nil, fmt.Errorf("公钥 PEM 无效")
	}
	if block.Type != "PUBLIC KEY" {
		return nil, fmt.Errorf("公钥 PEM 类型无效: %s", block.Type)
	}
	parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	publicKey, ok := parsed.(*rsa.PublicKey)
	if !ok {
		return nil, fmt.Errorf("公钥不是 RSA 类型")
	}
	return publicKey, nil
}

func activateStagedKeys(state keyRotationState, privateKey *rsa.PrivateKey, publicKey *rsa.PublicKey) error {
	stagedPrivate, err := loadPrivateKeyFromFile(filepath.Join(state.StagedDir, backupPrivateKeyFileName))
	if err != nil {
		return err
	}
	stagedPublic, err := loadPublicKeyFromFile(filepath.Join(state.StagedDir, backupPublicKeyFileName))
	if err != nil {
		return err
	}
	if stagedPrivate.N.Cmp(stagedPublic.N) != 0 || stagedPrivate.E != stagedPublic.E {
		return fmt.Errorf("暂存公私钥不匹配")
	}
	if privateKey != nil && stagedPrivate.N.Cmp(privateKey.N) != 0 {
		return fmt.Errorf("暂存私钥与目标版本不匹配")
	}
	if publicKey != nil && stagedPublic.N.Cmp(publicKey.N) != 0 {
		return fmt.Errorf("暂存公钥与目标版本不匹配")
	}
	return saveKeyPairFiles(config.GetDataDir(), stagedPrivate, stagedPublic)
}

func validateAppKeysWithPrivateKey(db *gorm.DB, privateKey *rsa.PrivateKey) error {
	var apps []rotatableAppKeys
	if err := db.Table("apps").Select("app_id, encrypted_session_key, secret_key_encrypted, obfuscation_key_encrypted, sign_key_encrypted, mlkem_private_key_encrypted, ed_private_key_encrypted, x25519_private_key_encrypted").Find(&apps).Error; err != nil {
		return err
	}
	for _, app := range apps {
		fields := []rotationField{
			{"SecretKey", &app.SecretKeyEncrypted},
			{"ObfuscationKey", &app.ObfuscationKeyEncrypted},
			{"SignKey", &app.SignKeyEncrypted},
			{"MLKEMPrivateKey", &app.MLKEMPrivateKeyEncrypted},
			{"EdPrivateKey", &app.EdPrivateKeyEncrypted},
			{"X25519PrivateKey", &app.X25519PrivateKeyEncrypted},
		}
		for _, field := range fields {
			if *field.value == "" {
				continue
			}
			if app.EncryptedSessionKey == "" {
				return fmt.Errorf("应用 %s 的 %s 缺少 session key", app.AppID, field.name)
			}
			if _, err := kit.DecryptAppKeyWithKey(app.EncryptedSessionKey, *field.value, privateKey); err != nil {
				return fmt.Errorf("应用 %s 的 %s 无法解密: %w", app.AppID, field.name, err)
			}
		}
	}
	return nil
}

func recoverPendingKeyRotation() error {
	state, err := readKeyRotationState()
	if err != nil || state.State == "" {
		return err
	}
	oldPrivateKey, oldErr := loadPrivateKeyFromFile(filepath.Join(state.BackupDir, backupPrivateKeyFileName))
	newPrivateKey, newErr := loadPrivateKeyFromFile(filepath.Join(state.StagedDir, backupPrivateKeyFileName))
	if state.State == "db_committed" {
		if newErr != nil {
			return fmt.Errorf("读取已提交的暂存私钥失败: %w", newErr)
		}
		return commitStagedRotation(state, newPrivateKey)
	}
	if oldErr != nil || newErr != nil {
		return fmt.Errorf("轮换恢复材料不完整")
	}
	oldOK := validateAppKeysWithPrivateKey(core.ActiveDB(), oldPrivateKey) == nil
	newOK := validateAppKeysWithPrivateKey(core.ActiveDB(), newPrivateKey) == nil
	switch {
	case oldOK && !newOK:
		return clearKeyRotationState(state)
	case newOK && !oldOK:
		return commitStagedRotation(state, newPrivateKey)
	default:
		state.State = "needs_recovery"
		_ = writeKeyRotationState(state)
		return fmt.Errorf("数据库密文无法唯一匹配旧版或暂存新版密钥")
	}
}

// commitStagedRotation 加载暂存公钥后激活并验证新密钥，成功后清理状态文件。
func commitStagedRotation(state keyRotationState, newPrivateKey *rsa.PrivateKey) error {
	newPublicKey, err := loadPublicKeyFromFile(filepath.Join(state.StagedDir, backupPublicKeyFileName))
	if err != nil {
		return err
	}
	if err := activateStagedKeys(state, newPrivateKey, newPublicKey); err != nil {
		return err
	}
	if err := verifyNewKeys(newPrivateKey, newPublicKey); err != nil {
		return err
	}
	return clearKeyRotationState(state)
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

// reEncryptAllAppKeys 重新加密所有应用密钥，并在一个事务中提交全部应用。
func reEncryptAllAppKeys(db *gorm.DB, oldPrivateKey, newPrivateKey *rsa.PrivateKey) error {
	log.Println("开始重新加密应用密钥...")

	var apps []rotatableAppKeys
	if err := db.Table("apps").Select("app_id, encrypted_session_key, secret_key_encrypted, obfuscation_key_encrypted, sign_key_encrypted, mlkem_private_key_encrypted, ed_private_key_encrypted, x25519_private_key_encrypted").Find(&apps).Error; err != nil {
		return fmt.Errorf("查询应用失败: %w", err)
	}

	return db.Transaction(func(tx *gorm.DB) error {
		for i := range apps {
			app := &apps[i]
			log.Printf("处理应用 [%d/%d]: %s\n", i+1, len(apps), app.AppID)
			newSessionKey, err := reencryptAppKeyFields(app, oldPrivateKey, newPrivateKey)
			if err != nil {
				return err
			}
			if newSessionKey == "" {
				continue
			}
			if err := persistReencryptedAppKeys(tx, app, newSessionKey); err != nil {
				return err
			}
		}
		return nil
	})
}

// reencryptAppKeyFields 用新私钥逐个重加密应用的密钥字段，返回会话密钥。
func reencryptAppKeyFields(app *rotatableAppKeys, oldPrivateKey, newPrivateKey *rsa.PrivateKey) (string, error) {
	fields := []rotationField{
		{"SecretKey", &app.SecretKeyEncrypted},
		{"ObfuscationKey", &app.ObfuscationKeyEncrypted},
		{"SignKey", &app.SignKeyEncrypted},
		{"MLKEMPrivateKey", &app.MLKEMPrivateKeyEncrypted},
		{"EdPrivateKey", &app.EdPrivateKeyEncrypted},
		{"X25519PrivateKey", &app.X25519PrivateKeyEncrypted},
	}
	newSessionKey := ""
	for _, field := range fields {
		if *field.value == "" {
			continue
		}
		if app.EncryptedSessionKey == "" {
			return "", fmt.Errorf("应用 %s 的 %s 缺少 session key", app.AppID, field.name)
		}
		decrypted, err := kit.DecryptAppKeyWithKey(app.EncryptedSessionKey, *field.value, oldPrivateKey)
		if err != nil {
			return "", fmt.Errorf("应用 %s 的 %s 解密失败: %w", app.AppID, field.name, err)
		}
		var encrypted string
		if newSessionKey == "" {
			newSessionKey, encrypted, err = kit.EncryptAppKeyWithKey(decrypted, newPrivateKey)
		} else {
			encrypted, err = kit.EncryptAppKeyWithSessionKeyAndKey(decrypted, newSessionKey, newPrivateKey)
		}
		if err != nil {
			return "", fmt.Errorf("应用 %s 的 %s 加密失败: %w", app.AppID, field.name, err)
		}
		*field.value = encrypted
	}
	return newSessionKey, nil
}

// persistReencryptedAppKeys 将单应用的重加密结果写入数据库。
func persistReencryptedAppKeys(tx *gorm.DB, app *rotatableAppKeys, newSessionKey string) error {
	updates := map[string]any{
		"encrypted_session_key":        newSessionKey,
		"secret_key_encrypted":         app.SecretKeyEncrypted,
		"obfuscation_key_encrypted":    app.ObfuscationKeyEncrypted,
		"sign_key_encrypted":           app.SignKeyEncrypted,
		"mlkem_private_key_encrypted":  app.MLKEMPrivateKeyEncrypted,
		"ed_private_key_encrypted":     app.EdPrivateKeyEncrypted,
		"x25519_private_key_encrypted": app.X25519PrivateKeyEncrypted,
	}
	result := tx.Table("apps").Where("app_id = ?", app.AppID).Updates(updates)
	if result.Error != nil {
		return fmt.Errorf("应用 %s 保存失败: %w", app.AppID, result.Error)
	}
	if result.RowsAffected != 1 {
		return fmt.Errorf("应用 %s 未更新", app.AppID)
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
	privateKeyData, err := os.ReadFile(filepath.Join(backupDir, backupPrivateKeyFileName)) // #nosec -- backupDir is a trusted local maintenance destination
	if err != nil {
		return fmt.Errorf("读取备份私钥失败: %w", err)
	}

	// 读取备份的公钥
	publicKeyData, err := os.ReadFile(filepath.Join(backupDir, backupPublicKeyFileName)) // #nosec -- backupDir is a trusted local maintenance destination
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
