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
