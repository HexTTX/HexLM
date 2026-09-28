/******************************************************************************
 *  File: internal/bootstrap/migrations_test.go
 *  Description: Unit tests for migrations module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-06-30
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
	"strings"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/kit/kittest"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// scrubPlaintextVerifyCodes 依赖 core.DB，测试中临时替换为内存库并在结束后还原。
func TestScrubPlaintextVerifyCodesIsIdempotentAndSkipsHashedRows(t *testing.T) {
	require.NoError(t, kit.InitLogger("", "error", false))
	prevDB := core.DB
	defer func() { core.DB = prevDB }()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.EmailLog{}, &models.SMSLog{}))
	core.DB = db

	now := time.Now()
	expiresAt := now.Add(10 * time.Minute)

	// 遗留明文记录：verify_code 非空、salt 为空 —— 应被清空。
	legacyEmail := models.EmailLog{
		AppID: "app-1", ToUserID: "u1", ToEmail: "a@x.com", Subject: "s",
		VerifyCode: "111111", VerifyCodeExpiresAt: &expiresAt,
		Status: models.EmailStatusSuccess, CreatedAt: now,
	}
	legacySMS := models.SMSLog{
		AppID: "app-1", ToUserID: "u1", ToPhone: "13800000001", Content: "c",
		VerifyCode: "222222", VerifyCodeExpiresAt: &expiresAt,
		Status: models.SMSStatusSuccess, CreatedAt: now,
	}
	require.NoError(t, db.Create(&legacyEmail).Error)
	require.NoError(t, db.Create(&legacySMS).Error)

	// 新格式记录：加盐哈希 —— 不应被清空。
	salt := "0123456789abcdef0123456789abcdef"
	hashedCode := "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"
	hashedEmail := models.EmailLog{
		AppID: "app-1", ToUserID: "u2", ToEmail: "b@x.com", Subject: "s",
		VerifyCode: hashedCode, VerifyCodeSalt: salt,
		VerifyCodeExpiresAt: &expiresAt, Status: models.EmailStatusSuccess, CreatedAt: now,
	}
	require.NoError(t, db.Create(&hashedEmail).Error)

	require.NoError(t, scrubPlaintextVerifyCodes())

	var gotLegacyEmail models.EmailLog
	require.NoError(t, db.Where("log_id = ?", legacyEmail.LogID).First(&gotLegacyEmail).Error)
	require.Empty(t, gotLegacyEmail.VerifyCode, "legacy plaintext email code must be scrubbed")

	var gotLegacySMS models.SMSLog
	require.NoError(t, db.Where("log_id = ?", legacySMS.LogID).First(&gotLegacySMS).Error)
	require.Empty(t, gotLegacySMS.VerifyCode, "legacy plaintext sms code must be scrubbed")

	var gotHashed models.EmailLog
	require.NoError(t, db.Where("log_id = ?", hashedEmail.LogID).First(&gotHashed).Error)
	require.Equal(t, hashedCode, gotHashed.VerifyCode, "hashed code must be preserved")
	require.Equal(t, salt, gotHashed.VerifyCodeSalt)

	// 再次执行应为 no-op（无遗留明文行）。
	require.NoError(t, scrubPlaintextVerifyCodes())
	require.Equal(t, hashedCode, gotHashed.VerifyCode)
}

func TestMigrateSensitiveCredentialStorageEncryptsLegacySystemCredentialsIdempotently(t *testing.T) {
	require.NoError(t, kit.InitLogger("", "error", false))
	prevDB := core.DB
	previousConfig := config.ConfigData
	defer func() {
		core.DB = prevDB
		config.ConfigData = previousConfig
	}()
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.App.Environment = "development"

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.SystemConfig{}))
	core.DB = db

	legacy := models.SystemConfig{
		ID:        "legacy-email-password",
		Key:       models.ConfigEmailPassword,
		Value:     "legacy-smtp-password",
		Category:  "email",
		Encrypted: true,
	}
	alreadyEncrypted := models.SystemConfig{
		ID:        "current-sms-secret",
		Key:       models.ConfigSMSSecretKey,
		Value:     "enc:v1:already-encrypted",
		Category:  "sms",
		Encrypted: true,
	}
	require.NoError(t, db.Create(&legacy).Error)
	require.NoError(t, db.Create(&alreadyEncrypted).Error)

	require.NoError(t, migrateSensitiveCredentialStorage(time.Now()))

	var migrated models.SystemConfig
	var retained models.SystemConfig
	require.NoError(t, db.Where("id = ?", legacy.ID).First(&migrated).Error)
	require.NoError(t, db.Where("id = ?", alreadyEncrypted.ID).First(&retained).Error)
	require.True(t, strings.HasPrefix(migrated.Value, "enc:v1:"))
	require.NotContains(t, migrated.Value, legacy.Value)
	require.True(t, migrated.Encrypted)
	decrypted, err := kit.DecryptKey(strings.TrimPrefix(migrated.Value, models.SystemConfigEncryptedValuePrefix))
	require.NoError(t, err)
	require.Equal(t, legacy.Value, decrypted)
	require.Equal(t, alreadyEncrypted.Value, retained.Value)
	firstMigrationValue := migrated.Value

	require.NoError(t, migrateSensitiveCredentialStorage(time.Now()))
	require.NoError(t, db.Where("id = ?", legacy.ID).First(&migrated).Error)
	require.Equal(t, firstMigrationValue, migrated.Value)
}

func TestMigrateSensitiveCredentialStorageLeavesLegacySystemCredentialUnchangedWithoutServerSecrets(t *testing.T) {
	require.NoError(t, kit.InitLogger("", "error", false))
	previousDB := core.DB
	previousConfig := config.ConfigData
	defer func() {
		core.DB = previousDB
		config.ConfigData = previousConfig
		kittest.RestoreServerSecrets()
	}()
	config.ConfigData = config.DefaultConfig()
	kit.ClearServerSecrets()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.SystemConfig{}))
	core.DB = db
	legacy := models.SystemConfig{
		ID:        "production-legacy-email-password",
		Key:       models.ConfigEmailPassword,
		Value:     "legacy-smtp-password",
		Category:  "email",
		Encrypted: true,
	}
	require.NoError(t, db.Create(&legacy).Error)

	require.Error(t, migrateSensitiveCredentialStorage(time.Now()))

	var stored models.SystemConfig
	require.NoError(t, db.Where("id = ?", legacy.ID).First(&stored).Error)
	require.Equal(t, legacy.Value, stored.Value)
}

func TestMigrateLegacySystemConfigCredentialDoesNotOverwriteCaseChangedValue(t *testing.T) {
	require.NoError(t, kit.InitLogger("", "error", false))
	previousDB := core.DB
	previousConfig := config.ConfigData
	defer func() {
		core.DB = previousDB
		config.ConfigData = previousConfig
	}()
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.App.Environment = "development"

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.SystemConfig{}))
	core.DB = db
	legacy := models.SystemConfig{
		ID:        "concurrent-legacy-email-password",
		Key:       models.ConfigEmailPassword,
		Value:     "legacy-smtp-password",
		Category:  "email",
		Encrypted: true,
	}
	require.NoError(t, db.Create(&legacy).Error)
	concurrentValue := "LEGACY-SMTP-PASSWORD"
	require.NoError(t, db.Model(&models.SystemConfig{}).Where("id = ?", legacy.ID).Update("value", concurrentValue).Error)

	require.NoError(t, migrateLegacySystemConfigCredential(legacy))

	var stored models.SystemConfig
	require.NoError(t, db.Where("id = ?", legacy.ID).First(&stored).Error)
	require.Equal(t, concurrentValue, stored.Value)
}

func mustEncodePendingVerifier(t *testing.T, kind, credential string) string {
	t.Helper()

	encoded, err := kit.EncodeCredentialVerifier(kind, credential)
	require.NoError(t, err)
	return encoded
}

func TestClearPlaintextAppKeysClearsLegacyX25519PrivateKey(t *testing.T) {
	require.NoError(t, kit.InitLogger("", "error", false))
	prevDB := core.DB
	defer func() { core.DB = prevDB }()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}))
	core.DB = db

	app := models.App{AppID: "app-legacy-x25519", UserID: "owner", Name: "Legacy", X25519PrivateKey: "plaintext-private-key"}
	require.NoError(t, db.Create(&app).Error)

	require.NoError(t, clearPlaintextAppKeys())

	var got models.App
	require.NoError(t, db.Where("app_id = ?", app.AppID).First(&got).Error)
	require.Empty(t, got.X25519PrivateKey)
}

func TestClearPlaintextAppKeysRollsBackAllColumnsOnFailure(t *testing.T) {
	require.NoError(t, kit.InitLogger("", "error", false))
	prevDB := core.DB
	defer func() { core.DB = prevDB }()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}))
	core.DB = db

	app := models.App{
		AppID:            "app-atomic-scrub",
		UserID:           "owner",
		Name:             "Atomic",
		SecretKey:        "secret",
		ObfuscationKey:   "obfuscation",
		MLKEMPrivateKey:  "mlkem",
		EdPrivateKey:     "ed",
		X25519PrivateKey: "x25519",
	}
	require.NoError(t, db.Create(&app).Error)
	// Bypass App.BeforeSave, which intentionally encrypts and clears plaintext
	// values; this fixture represents a legacy row being scrubbed.
	require.NoError(t, db.Exec(`UPDATE apps SET secret_key = ?, obfuscation_key = ?, mlkem_private_key = ?, ed_private_key = ?, x25519_private_key = ? WHERE app_id = ?`,
		"secret", "obfuscation", "mlkem", "ed", "x25519", app.AppID).Error)
	require.NoError(t, db.Exec(`CREATE TRIGGER fail_scrub BEFORE UPDATE OF obfuscation_key ON apps
        BEGIN SELECT RAISE(ABORT, 'injected scrub failure'); END`).Error)

	err = clearPlaintextAppKeys()
	require.Error(t, err)

	var stored models.App
	require.NoError(t, db.Where("app_id = ?", app.AppID).First(&stored).Error)
	require.Equal(t, "secret", stored.SecretKey)
	require.Equal(t, "obfuscation", stored.ObfuscationKey)
	require.Equal(t, "mlkem", stored.MLKEMPrivateKey)
	require.Equal(t, "ed", stored.EdPrivateKey)
	require.Equal(t, "x25519", stored.X25519PrivateKey)
}

func TestBackfillAdminAccountAvatarsIsIdempotentAndPreservesExistingValues(t *testing.T) {
	require.NoError(t, kit.InitLogger("", "error", false))
	prevDB := core.DB
	defer func() { core.DB = prevDB }()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.User{}))
	core.DB = db

	require.NoError(t, db.Create(&models.User{
		UserID:       "admin-missing-avatar",
		Username:     "admin",
		PasswordHash: "hash",
		Role:         models.UserRoleAdmin,
	}).Error)
	require.NoError(t, db.Model(&models.User{}).
		Where("user_id = ?", "admin-missing-avatar").
		Updates(map[string]interface{}{
			"avatar_seed":     "",
			"avatar_color":    "",
			"avatar_initials": "",
		}).Error)

	require.NoError(t, db.Create(&models.User{
		UserID:         "admin-custom-avatar",
		Username:       "custom",
		PasswordHash:   "hash",
		Role:           models.UserRoleAdmin,
		AvatarSeed:     "custom-seed",
		AvatarColor:    "#111111",
		AvatarInitials: "HZ",
	}).Error)

	backfillAdminAccountAvatars()
	backfillAdminAccountAvatars()

	var missing models.User
	require.NoError(t, db.Where("user_id = ?", "admin-missing-avatar").First(&missing).Error)
	require.Equal(t, "admin-missing-avatar", missing.AvatarSeed)
	require.NotEmpty(t, missing.AvatarColor)
	require.Equal(t, "A", missing.AvatarInitials)

	var custom models.User
	require.NoError(t, db.Where("user_id = ?", "admin-custom-avatar").First(&custom).Error)
	require.Equal(t, "custom-seed", custom.AvatarSeed)
	require.Equal(t, "#111111", custom.AvatarColor)
	require.Equal(t, "HZ", custom.AvatarInitials)
}

func TestBackfillAdminAccountMetadataIsIdempotentAndPreservesExistingValues(t *testing.T) {
	require.NoError(t, kit.InitLogger("", "error", false))
	prevDB := core.DB
	defer func() { core.DB = prevDB }()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.User{}))
	core.DB = db

	require.NoError(t, db.Create(&models.User{
		UserID:       "admin-missing-metadata",
		Username:     "admin",
		Email:        "admin@example.test",
		PasswordHash: "hash",
		Role:         models.UserRoleAdmin,
	}).Error)
	require.NoError(t, db.Model(&models.User{}).
		Where("user_id = ?", "admin-missing-metadata").
		Updates(map[string]interface{}{
			"display_name":          "",
			"status":                "",
			"email_state":           "",
			"note":                  "",
			"force_password_change": false,
			"failed_login_count":    0,
			"locked_reason":         "",
			"last_login_ip":         "",
			"last_failed_login_ip":  "",
		}).Error)

	require.NoError(t, db.Create(&models.User{
		UserID:              "admin-custom-metadata",
		Username:            "custom",
		Email:               "",
		PasswordHash:        "hash",
		Role:                models.UserRoleAdmin,
		DisplayName:         "Custom Display",
		Status:              models.AdminAccountStatusLocked,
		EmailState:          models.AdminAccountEmailStatePending,
		Note:                "keep note",
		ForcePasswordChange: true,
		FailedLoginCount:    4,
		LockedReason:        "manual lock",
		LastLoginIP:         "127.0.0.1",
		LastFailedLoginIP:   "10.0.0.1",
	}).Error)

	backfillAdminAccountMetadata()
	backfillAdminAccountMetadata()

	var missing models.User
	require.NoError(t, db.Where("user_id = ?", "admin-missing-metadata").First(&missing).Error)
	require.Equal(t, "系统管理员", missing.DisplayName)
	require.Equal(t, models.AdminAccountStatusEnabled, missing.Status)
	require.Equal(t, models.AdminAccountEmailStateVerified, missing.EmailState)
	require.Equal(t, "无", missing.LockedReason)
	require.False(t, missing.ForcePasswordChange)
	require.Zero(t, missing.FailedLoginCount)

	var custom models.User
	require.NoError(t, db.Where("user_id = ?", "admin-custom-metadata").First(&custom).Error)
	require.Equal(t, "Custom Display", custom.DisplayName)
	require.Equal(t, models.AdminAccountStatusLocked, custom.Status)
	require.Equal(t, models.AdminAccountEmailStatePending, custom.EmailState)
	require.Equal(t, "keep note", custom.Note)
	require.True(t, custom.ForcePasswordChange)
	require.Equal(t, 4, custom.FailedLoginCount)
	require.Equal(t, "manual lock", custom.LockedReason)
	require.Equal(t, "127.0.0.1", custom.LastLoginIP)
	require.Equal(t, "10.0.0.1", custom.LastFailedLoginIP)
}
