package bootstrap

import (
	"testing"
	"time"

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
	salt := models.GenerateSalt()
	hashedEmail := models.EmailLog{
		AppID: "app-1", ToUserID: "u2", ToEmail: "b@x.com", Subject: "s",
		VerifyCode: models.HashAnswer("333333", salt), VerifyCodeSalt: salt,
		VerifyCodeExpiresAt: &expiresAt, Status: models.EmailStatusSuccess, CreatedAt: now,
	}
	require.NoError(t, db.Create(&hashedEmail).Error)

	scrubPlaintextVerifyCodes()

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
	scrubPlaintextVerifyCodes()
	require.Equal(t, models.HashAnswer("333333", salt), gotHashed.VerifyCode)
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

	clearPlaintextAppKeys()

	var got models.App
	require.NoError(t, db.Where("app_id = ?", app.AppID).First(&got).Error)
	require.Empty(t, got.X25519PrivateKey)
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
