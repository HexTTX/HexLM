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
	"os"
	"strings"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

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
	hashedEmail := models.EmailLog{
		AppID: "app-1", ToUserID: "u2", ToEmail: "b@x.com", Subject: "s",
		VerifyCode: models.HashAnswer("333333", salt), VerifyCodeSalt: salt,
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
	require.Equal(t, models.HashAnswer("333333", salt), gotHashed.VerifyCode, "hashed code must be preserved")
	require.Equal(t, salt, gotHashed.VerifyCodeSalt)

	// 再次执行应为 no-op（无遗留明文行）。
	require.NoError(t, scrubPlaintextVerifyCodes())
	require.Equal(t, models.HashAnswer("333333", salt), gotHashed.VerifyCode)
}

func TestMigrateSensitiveCredentialStorageConvertsOrClearsLegacyValuesIdempotently(t *testing.T) {
	require.NoError(t, kit.InitLogger("", "error", false))
	prevDB := core.DB
	defer func() { core.DB = prevDB }()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&models.VerificationCode{},
		&models.LicenseUser{},
		&models.AuthQueryLog{},
		&models.RechargeLog{},
		&models.TransferLog{},
	))
	core.DB = db

	now := time.Now()
	validExpiry := now.Add(10 * time.Minute)
	expiredAt := now.Add(-10 * time.Minute)
	validCode := models.VerificationCode{AppID: "app-migration", Code: "123456", Type: "login", Target: "valid", ExpiresAt: validExpiry}
	expiredCode := models.VerificationCode{AppID: "app-migration", Code: "expired", Type: "login", Target: "expired", ExpiresAt: expiredAt}
	usedAt := now.Add(-time.Minute)
	usedCode := models.VerificationCode{AppID: "app-migration", Code: "used", Type: "login", Target: "used", Used: true, UsedAt: &usedAt, ExpiresAt: validExpiry}
	require.NoError(t, db.Create(&validCode).Error)
	require.NoError(t, db.Create(&expiredCode).Error)
	require.NoError(t, db.Create(&usedCode).Error)

	existingPendingCode := mustEncodePendingVerifier(t, "MANUAL", "already-safe")
	users := []models.LicenseUser{
		{UserID: "migration-manual", AppID: "app-migration", Username: "manual", Status: models.UserStatusActive, BalanceTime: 10, PendingVerifyCode: "MANUAL:manual-code", PendingVerifyExpires: &validExpiry},
		{UserID: "migration-reset", AppID: "app-migration", Username: "reset", Status: models.UserStatusActive, PendingVerifyCode: "RESET:reset-token", PendingVerifyExpires: &validExpiry},
		{UserID: "migration-expired", AppID: "app-migration", Username: "expired", Status: models.UserStatusActive, PendingVerifyCode: "MANUAL:expired-code", PendingVerifyExpires: &expiredAt},
		{UserID: "migration-invalid", AppID: "app-migration", Username: "invalid", Status: models.UserStatusActive, PendingVerifyCode: "invalid-format", PendingVerifyExpires: &validExpiry},
		{UserID: "migration-existing", AppID: "app-migration", Username: "existing", Status: models.UserStatusActive, PendingVerifyCode: existingPendingCode, PendingVerifyExpires: &validExpiry},
	}
	require.NoError(t, db.Create(&users).Error)

	authLog := models.AuthQueryLog{LogID: "auth-migration", AppID: "app-migration", QueryType: "card", Target: "AUTH-CARD-1234", Status: "success"}
	authLogWithMaskMarker := models.AuthQueryLog{LogID: "auth-migration-mask-marker", AppID: "app-migration", QueryType: "card", Target: "CARD****SECRET", Status: "success"}
	rechargeLog := models.RechargeLog{LogID: "recharge-migration", AppID: "app-migration", RechargeType: "card", CardCode: "RECHARGE-CARD-5678", Status: "success"}
	transferLog := models.TransferLog{LogID: "transfer-migration", AppID: "app-migration", TransferType: "card", Source: "FROM-CARD-1111", Target: "TO-CARD-2222", CardCode: "FROM-CARD-1111", Status: "success"}
	require.NoError(t, db.Create(&authLog).Error)
	require.NoError(t, db.Create(&authLogWithMaskMarker).Error)
	require.NoError(t, db.Create(&rechargeLog).Error)
	require.NoError(t, db.Create(&transferLog).Error)

	require.NoError(t, migrateSensitiveCredentialStorage(now))

	var migratedValidCode models.VerificationCode
	require.NoError(t, db.Where("id = ?", validCode.ID).First(&migratedValidCode).Error)
	require.NotContains(t, migratedValidCode.Code, "123456")
	require.NotEmpty(t, migratedValidCode.CodeSalt)
	require.Equal(t, kit.CredentialVerifierVersion, migratedValidCode.CodeVersion)
	require.True(t, kit.VerifyCredentialVerifier("123456", migratedValidCode.CodeSalt, migratedValidCode.Code))

	for _, id := range []uint{expiredCode.ID, usedCode.ID} {
		var cleared models.VerificationCode
		require.NoError(t, db.Where("id = ?", id).First(&cleared).Error)
		require.Empty(t, cleared.Code)
		require.Empty(t, cleared.CodeSalt)
	}

	var manualUser, resetUser, expiredUser, invalidUser, existingUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", "migration-manual").First(&manualUser).Error)
	require.NoError(t, db.Where("user_id = ?", "migration-reset").First(&resetUser).Error)
	require.NoError(t, db.Where("user_id = ?", "migration-expired").First(&expiredUser).Error)
	require.NoError(t, db.Where("user_id = ?", "migration-invalid").First(&invalidUser).Error)
	require.NoError(t, db.Where("user_id = ?", "migration-existing").First(&existingUser).Error)
	require.NotContains(t, manualUser.PendingVerifyCode, "manual-code")
	require.True(t, kit.VerifyEncodedCredential(manualUser.PendingVerifyCode, "MANUAL", "manual-code"))
	require.Equal(t, 10, manualUser.BalanceTime)
	require.True(t, kit.VerifyEncodedCredential(resetUser.PendingVerifyCode, "RESET", "reset-token"))
	require.Empty(t, expiredUser.PendingVerifyCode)
	require.Nil(t, expiredUser.PendingVerifyExpires)
	require.Empty(t, invalidUser.PendingVerifyCode)
	require.Nil(t, invalidUser.PendingVerifyExpires)
	require.Equal(t, existingPendingCode, existingUser.PendingVerifyCode)

	var migratedAuthLog models.AuthQueryLog
	var migratedAuthLogWithMaskMarker models.AuthQueryLog
	var migratedRechargeLog models.RechargeLog
	var migratedTransferLog models.TransferLog
	require.NoError(t, db.Where("log_id = ?", authLog.LogID).First(&migratedAuthLog).Error)
	require.NoError(t, db.Where("log_id = ?", authLogWithMaskMarker.LogID).First(&migratedAuthLogWithMaskMarker).Error)
	require.NoError(t, db.Where("log_id = ?", rechargeLog.LogID).First(&migratedRechargeLog).Error)
	require.NoError(t, db.Where("log_id = ?", transferLog.LogID).First(&migratedTransferLog).Error)
	require.Equal(t, kit.MaskCardCredential("AUTH-CARD-1234"), migratedAuthLog.Target)
	require.NotEqual(t, "CARD****SECRET", migratedAuthLogWithMaskMarker.Target)
	require.Equal(t, kit.MaskCardCredential("RECHARGE-CARD-5678"), migratedRechargeLog.CardCode)
	require.Equal(t, kit.MaskCardCredential("FROM-CARD-1111"), migratedTransferLog.Source)
	require.Equal(t, kit.MaskCardCredential("TO-CARD-2222"), migratedTransferLog.Target)
	require.Equal(t, kit.MaskCardCredential("FROM-CARD-1111"), migratedTransferLog.CardCode)

	require.NoError(t, migrateSensitiveCredentialStorage(now))
	var repeatedValidCode models.VerificationCode
	var repeatedManualUser models.LicenseUser
	var repeatedAuthLog models.AuthQueryLog
	require.NoError(t, db.Where("id = ?", validCode.ID).First(&repeatedValidCode).Error)
	require.NoError(t, db.Where("user_id = ?", manualUser.UserID).First(&repeatedManualUser).Error)
	require.NoError(t, db.Where("log_id = ?", authLog.LogID).First(&repeatedAuthLog).Error)
	require.Equal(t, migratedValidCode.Code, repeatedValidCode.Code)
	require.Equal(t, migratedValidCode.CodeSalt, repeatedValidCode.CodeSalt)
	require.Equal(t, manualUser.PendingVerifyCode, repeatedManualUser.PendingVerifyCode)
	require.Equal(t, migratedAuthLog.Target, repeatedAuthLog.Target)
}

func TestLegacyCredentialMigrationRetriesRowAfterWriteFailure(t *testing.T) {
	require.NoError(t, kit.InitLogger("", "error", false))
	prevDB := core.DB
	defer func() { core.DB = prevDB }()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.VerificationCode{}))
	core.DB = db

	record := models.VerificationCode{
		AppID:     "app-retry",
		Code:      "123456",
		Type:      "login",
		Target:    "target",
		ExpiresAt: time.Now().Add(time.Hour),
	}
	require.NoError(t, db.Create(&record).Error)
	require.NoError(t, db.Exec(`CREATE TRIGGER fail_credential_migration BEFORE UPDATE ON verification_codes
        BEGIN SELECT RAISE(ABORT, 'injected migration failure'); END`).Error)

	require.Error(t, migrateLegacyVerificationCodes(time.Now()))
	var failed models.VerificationCode
	require.NoError(t, db.Where("id = ?", record.ID).First(&failed).Error)
	require.Equal(t, "123456", failed.Code, "failed row must remain eligible for retry")

	require.NoError(t, db.Exec("DROP TRIGGER fail_credential_migration").Error)
	require.NoError(t, migrateLegacyVerificationCodes(time.Now()))
	var migrated models.VerificationCode
	require.NoError(t, db.Where("id = ?", record.ID).First(&migrated).Error)
	require.NotEqual(t, "123456", migrated.Code)
	require.True(t, kit.VerifyCredentialVerifier("123456", migrated.CodeSalt, migrated.Code))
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

func TestMigrateSensitiveCredentialStorageLeavesLegacySystemCredentialUnchangedWithoutProductionMasterSalt(t *testing.T) {
	require.NoError(t, kit.InitLogger("", "error", false))
	previousDB := core.DB
	previousConfig := config.ConfigData
	previousSalt, saltWasSet := os.LookupEnv("HEXLM_MASTER_SALT")
	defer func() {
		core.DB = previousDB
		config.ConfigData = previousConfig
		if saltWasSet {
			require.NoError(t, os.Setenv("HEXLM_MASTER_SALT", previousSalt))
		} else {
			require.NoError(t, os.Unsetenv("HEXLM_MASTER_SALT"))
		}
	}()
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.App.Environment = "production"
	config.ConfigData.Preflight.Bypass = true
	require.NoError(t, os.Unsetenv("HEXLM_MASTER_SALT"))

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

func TestMigrateSensitiveCredentialStorageSkipsVerificationCodesWithoutSchemaMigration(t *testing.T) {
	require.NoError(t, kit.InitLogger("", "error", false))
	prevDB := core.DB
	defer func() { core.DB = prevDB }()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.Exec(`CREATE TABLE verification_codes (
		id INTEGER PRIMARY KEY,
		code VARCHAR(10) NOT NULL,
		type TEXT NOT NULL,
		target TEXT NOT NULL,
		app_id TEXT NOT NULL,
		used BOOLEAN NOT NULL DEFAULT FALSE,
		expires_at DATETIME NOT NULL
	)`).Error)
	require.NoError(t, db.Exec(`INSERT INTO verification_codes (id, code, type, target, app_id, used, expires_at) VALUES (?, ?, ?, ?, ?, ?, ?)`, 1, "123456", "login", "target", "app", false, time.Now().Add(time.Hour)).Error)
	core.DB = db

	require.NoError(t, migrateSensitiveCredentialStorage(time.Now()))

	var code string
	require.NoError(t, db.Raw("SELECT code FROM verification_codes WHERE id = ?", 1).Scan(&code).Error)
	require.Equal(t, "123456", code)
}

func TestMigrateSensitiveCredentialStorageConvertsLegacyNullableCodeSalt(t *testing.T) {
	require.NoError(t, kit.InitLogger("", "error", false))
	prevDB := core.DB
	defer func() { core.DB = prevDB }()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.Exec(`CREATE TABLE verification_codes (
		id INTEGER PRIMARY KEY,
		created_at DATETIME,
		updated_at DATETIME,
		deleted_at DATETIME,
		app_id TEXT NOT NULL,
		code VARCHAR(64) NOT NULL,
		code_salt VARCHAR(32) NULL,
		code_version VARCHAR(10) NOT NULL DEFAULT 'v1',
		type TEXT NOT NULL,
		target TEXT NOT NULL,
		used BOOLEAN NOT NULL DEFAULT FALSE,
		used_at DATETIME,
		expires_at DATETIME NOT NULL,
		ip TEXT
	)`).Error)
	expiresAt := time.Now().Add(time.Hour)
	require.NoError(t, db.Exec(`INSERT INTO verification_codes (id, app_id, code, code_salt, code_version, type, target, used, expires_at) VALUES (?, ?, ?, NULL, ?, ?, ?, ?, ?)`, 1, "app", "123456", kit.CredentialVerifierVersion, "login", "target", false, expiresAt).Error)
	core.DB = db

	require.NoError(t, migrateSensitiveCredentialStorage(time.Now()))

	var migrated models.VerificationCode
	require.NoError(t, db.Where("id = ?", 1).First(&migrated).Error)
	require.NotContains(t, migrated.Code, "123456")
	require.NotEmpty(t, migrated.CodeSalt)
	require.True(t, kit.VerifyCredentialVerifier("123456", migrated.CodeSalt, migrated.Code))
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
