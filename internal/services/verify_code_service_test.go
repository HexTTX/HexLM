package services

import (
	"errors"
	"strings"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/biztime"
	"hexlm/internal/kit"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupVerifyCodeTest(t *testing.T) (*gorm.DB, *VerifyCodeService, CodeRequest) {
	t.Helper()
	db := setupIdentityServiceTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.VerifyCode{}, &models.CodeSendLog{}))
	contact, err := NewCodeContact(kit.ContactPhone, "138 0013 8000")
	require.NoError(t, err)
	app := &models.App{AppID: "line-1", UserID: "owner-1", Name: "Line"}
	return db, NewVerifyCodeService(db), CodeRequest{App: app, Purpose: models.VerifyPurposeSignup, Contact: contact, Now: identityTestNow}
}

func TestCodeContactsAreNormalizedDigestedAndMasked(t *testing.T) {
	contact, err := NewCodeContact(kit.ContactPhone, "+86 138-0013-8000")
	require.NoError(t, err)
	require.Equal(t, "+8613800138000", contact.Normalized)
	require.Equal(t, "138****8000", contact.Masked)
	digest, err := kit.ContactDigest(kit.ContactPhone, "13800138000")
	require.NoError(t, err)
	require.Equal(t, digest, contact.Digest, "the digest meets the credential column")
	require.Equal(t, models.SenderChannelSMS, CodeChannel(kit.ContactPhone))
	require.Equal(t, models.SenderChannelEmail, CodeChannel(kit.ContactEmail))

	_, err = NewCodeContact(kit.ContactPhone, "+1 415 555 0100")
	require.ErrorIs(t, err, kit.ErrContactInvalid)
}

func TestVerifyCodesAreSpentOnceAndOnlyTheNewestCounts(t *testing.T) {
	_, service, req := setupVerifyCodeTest(t)
	first, _, err := service.Issue(req, "sms-1")
	require.NoError(t, err)
	require.Regexp(t, `^\d{6}$`, first)
	req.Now = req.Now.Add(2 * time.Minute)
	second, _, err := service.Issue(req, "sms-1")
	require.NoError(t, err)

	check := func(code string, now time.Time) error {
		return service.Check("line-1", models.VerifyPurposeSignup, req.Contact.Digest, code, now)
	}
	if first != second {
		require.ErrorIs(t, check(first, req.Now), ErrVerifyCodeInvalid, "a newer code replaces the older one")
	}
	require.ErrorIs(t, service.Check("line-1", models.VerifyPurposeRecover, req.Contact.Digest, second, req.Now), ErrVerifyCodeInvalid, "a sign-up code does not recover")
	require.NoError(t, check(second, req.Now))
	require.ErrorIs(t, check(second, req.Now), ErrVerifyCodeInvalid, "a code is spent once")

	req.Now = req.Now.Add(2 * time.Minute)
	third, _, err := service.Issue(req, "sms-1")
	require.NoError(t, err)
	require.ErrorIs(t, check(third, req.Now.Add(10*time.Minute)), ErrVerifyCodeInvalid, "a code lasts ten minutes")
	require.NoError(t, check(third, req.Now.Add(10*time.Minute-time.Second)))
}

func TestVerifyCodesStopMatchingAfterFiveWrongTries(t *testing.T) {
	db, service, req := setupVerifyCodeTest(t)
	code, _, err := service.Issue(req, "sms-1")
	require.NoError(t, err)
	wrong := "000000"
	if code == wrong {
		wrong = "111111"
	}
	for range 5 {
		require.ErrorIs(t, service.Check("line-1", models.VerifyPurposeSignup, req.Contact.Digest, wrong, req.Now), ErrVerifyCodeInvalid)
	}
	var row models.VerifyCode
	require.NoError(t, db.Take(&row).Error)
	require.Equal(t, 5, row.Attempts)
	require.NotEqual(t, code, row.CodeHash, "only a keyed hash is stored")
	require.ErrorIs(t, service.Check("line-1", models.VerifyPurposeSignup, req.Contact.Digest, code, req.Now), ErrVerifyCodeInvalid)
	require.ErrorIs(t, service.Check("line-1", models.VerifyPurposeSignup, "unknown", code, req.Now), ErrVerifyCodeInvalid)
}

func TestCodeRequestsWaitAMinuteAndStopAtTheDailyCap(t *testing.T) {
	db, service, req := setupVerifyCodeTest(t)
	previous := config.ConfigData
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.VerifyCode.DailyCap = 3
	t.Cleanup(func() { config.ConfigData = previous })

	next, capped, err := service.Gate(req)
	require.NoError(t, err)
	require.True(t, next.IsZero())
	require.False(t, capped)

	_, _, err = service.Issue(req, "sms-1")
	require.NoError(t, err)
	req.Now = req.Now.Add(30 * time.Second)
	next, capped, err = service.Gate(req)
	require.NoError(t, err)
	require.False(t, capped)
	require.True(t, identityTestNow.Add(VerifyCodeResend).Equal(next))

	// The wait is per purpose; the cap is not, and a skipped request counts like a sent one.
	recover := req
	recover.Purpose = models.VerifyPurposeRecover
	next, _, err = service.Gate(recover)
	require.NoError(t, err)
	require.True(t, next.IsZero())
	require.NoError(t, service.Skip(recover))
	req.Now = req.Now.Add(time.Minute)
	_, _, err = service.Issue(req, "sms-1")
	require.NoError(t, err)
	next, capped, err = service.Gate(req)
	require.NoError(t, err)
	require.True(t, capped)
	require.True(t, biztime.GetBizDayStart(req.Now).AddDate(0, 0, 1).Equal(next))

	// Another owner's lines keep their own count; the next business day starts afresh.
	other := req
	other.App = &models.App{AppID: "line-2", UserID: "owner-2"}
	_, capped, err = service.Gate(other)
	require.NoError(t, err)
	require.False(t, capped)
	req.Now = next
	_, capped, err = service.Gate(req)
	require.NoError(t, err)
	require.False(t, capped)

	var skipped models.CodeSendLog
	require.NoError(t, db.Where("result = ?", models.CodeSendSkipped).Take(&skipped).Error)
	require.Nil(t, skipped.SenderConfigID)
	require.Equal(t, "138****8000", skipped.ContactMasked)
	require.Equal(t, "owner-1", skipped.TenantAccountID)
}

func TestCodeSendsRecordTheirResultAndTheSweepCleansUp(t *testing.T) {
	db, service, req := setupVerifyCodeTest(t)
	_, sent, err := service.Issue(req, "sms-1")
	require.NoError(t, err)
	_, failed, err := service.Issue(req, "sms-1")
	require.NoError(t, err)
	_, lost, err := service.Issue(req, "sms-1")
	require.NoError(t, err)

	require.NoError(t, service.Finish(sent, nil, identityTestNow.Add(time.Second)))
	require.NoError(t, service.Finish(failed, errors.New(strings.Repeat("签名不匹配", 60)), identityTestNow))
	logs := map[string]models.CodeSendLog{}
	var rows []models.CodeSendLog
	require.NoError(t, db.Find(&rows).Error)
	for _, row := range rows {
		logs[row.LogID] = row
	}
	require.Equal(t, models.CodeSendSent, logs[sent].Result)
	require.NotNil(t, logs[sent].SentAt)
	require.Equal(t, models.CodeSendFailed, logs[failed].Result)
	require.Len(t, []rune(logs[failed].Reason), 255, "long provider answers are cut")

	// A send still queued after ten minutes was lost with the process that held it.
	require.NoError(t, service.Sweep(identityTestNow.Add(11*time.Minute)))
	var row models.CodeSendLog
	require.NoError(t, db.Take(&row, "log_id = ?", lost).Error)
	require.Equal(t, models.CodeSendFailed, row.Result)
	require.Equal(t, CodeSendLostReason, row.Reason)

	// Thirty days on, the requests and their codes are gone.
	require.NoError(t, service.Sweep(identityTestNow.Add(31*24*time.Hour)))
	var remaining int64
	require.NoError(t, db.Model(&models.CodeSendLog{}).Count(&remaining).Error)
	require.Zero(t, remaining)
	require.NoError(t, db.Model(&models.VerifyCode{}).Count(&remaining).Error)
	require.Zero(t, remaining)
}
