package services

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"
	"unicode/utf8"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/biztime"
	"hexlm/internal/kit"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Verification code rules, fixed by the decision log (VerifyCodeSpec); only the daily cap is a
// configured parameter.
const (
	verifyCodeLimit       = 1_000_000 // six digits
	verifyCodeTTL         = 10 * time.Minute
	verifyCodeMaxAttempts = 5
	// VerifyCodeResend is how long a contact waits after a request before it may ask again.
	VerifyCodeResend = time.Minute
	// codeSendLogKeep is how long code requests and codes are kept.
	codeSendLogKeep = 30 * 24 * time.Hour
	// codeSendStale is how long a queued send may wait before the sweep calls it lost.
	codeSendStale = 10 * time.Minute
	// codeSendReasonLimit is the longest provider answer kept, in characters.
	codeSendReasonLimit = 255
	// CodeSendLostReason is what a queued send the process never finished records.
	CodeSendLostReason = "服务重启，未发出"
)

// ErrVerifyCodeInvalid answers a code that is wrong, expired, used up or unknown alike.
var ErrVerifyCodeInvalid = errors.New("verification code is invalid")

// CodeContact is an email address or phone number a code goes to, normalized once, with the
// digest the credential columns use and the masked form the send log shows.
type CodeContact struct {
	Kind       kit.ContactKind
	Normalized string
	Digest     string
	Masked     string
}

// NewCodeContact reads value as a contact of kind. It answers kit.ErrContactInvalid for a value
// that is not one.
func NewCodeContact(kind kit.ContactKind, value string) (CodeContact, error) {
	normalized, err := kit.NormalizeContact(kind, value)
	if err != nil {
		return CodeContact{}, err
	}
	digest, err := kit.ContactDigest(kind, normalized)
	if err != nil {
		return CodeContact{}, err
	}
	return CodeContact{Kind: kind, Normalized: normalized, Digest: digest, Masked: kit.MaskContact(kind, normalized)}, nil
}

// CodeChannel is the sending channel a contact kind is reached through.
func CodeChannel(kind kit.ContactKind) string {
	if kind == kit.ContactEmail {
		return models.SenderChannelEmail
	}
	return models.SenderChannelSMS
}

// CodeRequest is one code request that passed the human check.
type CodeRequest struct {
	App     *models.App
	Purpose string
	Contact CodeContact
	Now     time.Time
}

// VerifyCodeService keeps sign-up and recovery codes and the log of code requests.
type VerifyCodeService struct {
	db *gorm.DB
}

// NewVerifyCodeService creates a code store. A DB may be injected for tests.
func NewVerifyCodeService(db ...*gorm.DB) *VerifyCodeService {
	return &VerifyCodeService{db: selectServiceDB(db...)}
}

// WithContext returns a service whose database work honors ctx.
func (s *VerifyCodeService) WithContext(ctx context.Context) *VerifyCodeService {
	if ctx == nil {
		return s
	}
	return &VerifyCodeService{db: s.db.WithContext(ctx)}
}

// Gate says whether the contact may ask for a code now. It checks the daily cap, which counts
// every logged request of the contact under the owner this business day whatever came of it, then
// the wait since the contact's last request of this purpose on this line. When the contact must
// wait it returns the moment it may ask again and whether the cap is the reason.
func (s *VerifyCodeService) Gate(req CodeRequest) (time.Time, bool, error) {
	dayStart := biztime.GetBizDayStart(req.Now)
	var today int64
	if err := s.db.Model(&models.CodeSendLog{}).
		Where("tenant_account_id = ? AND contact_digest = ? AND created_at >= ?", req.App.UserID, req.Contact.Digest, dayStart).
		Count(&today).Error; err != nil {
		return time.Time{}, false, err
	}
	if today >= int64(config.GetVerifyCodeDailyCap()) {
		return dayStart.AddDate(0, 0, 1), true, nil
	}
	var last models.CodeSendLog
	err := s.db.Select("created_at").
		Where("tenant_account_id = ? AND contact_digest = ? AND app_id = ? AND purpose = ?", req.App.UserID, req.Contact.Digest, req.App.AppID, req.Purpose).
		Order("created_at DESC").Take(&last).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, err
	}
	if next := last.CreatedAt.Add(VerifyCodeResend); req.Now.Before(next) {
		return next, false, nil
	}
	return time.Time{}, false, nil
}

// Issue writes a new code for the contact with its queued log row and returns the code, which
// exists nowhere else. The newest code of a contact and purpose is the only one that counts.
func (s *VerifyCodeService) Issue(req CodeRequest, senderConfigID string) (string, string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(verifyCodeLimit))
	if err != nil {
		return "", "", err
	}
	code := fmt.Sprintf("%06d", n.Int64())
	row := models.VerifyCode{
		VerifyCodeID: uuid.NewString(), AppID: req.App.AppID, Purpose: req.Purpose, ContactKind: string(req.Contact.Kind),
		ContactDigest: req.Contact.Digest, ExpiresAt: req.Now.Add(verifyCodeTTL), CreatedAt: req.Now,
	}
	if row.CodeHash, err = verifyCodeHash(row.VerifyCodeID, code); err != nil {
		return "", "", err
	}
	log := codeSendLog(req, models.CodeSendQueued)
	log.SenderConfigID = &senderConfigID
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
		return tx.Create(&log).Error
	})
	if err != nil {
		return "", "", err
	}
	return code, log.LogID, nil
}

// Skip logs a request that sends nothing: a recovery request for a contact no account verified.
// It counts toward the daily cap like any other, so the cap does not tell the two apart.
func (s *VerifyCodeService) Skip(req CodeRequest) error {
	log := codeSendLog(req, models.CodeSendSkipped)
	return s.db.Create(&log).Error
}

func codeSendLog(req CodeRequest, result string) models.CodeSendLog {
	return models.CodeSendLog{
		LogID: uuid.NewString(), TenantAccountID: req.App.UserID, AppID: req.App.AppID, Purpose: req.Purpose,
		Channel: CodeChannel(req.Contact.Kind), Result: result, ContactMasked: req.Contact.Masked,
		ContactDigest: req.Contact.Digest, CreatedAt: req.Now,
	}
}

// Check spends the newest code of the contact and purpose on this line when code matches it. A
// wrong code counts against it, and it stops matching at the attempt limit. Every failure, an
// unknown contact included, answers ErrVerifyCodeInvalid.
func (s *VerifyCodeService) Check(appID, purpose, digest, code string, now time.Time) error {
	var row models.VerifyCode
	err := s.db.Where("app_id = ? AND purpose = ? AND contact_digest = ?", appID, purpose, digest).
		Order("created_at DESC").Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrVerifyCodeInvalid
	}
	if err != nil {
		return err
	}
	if row.UsedAt != nil || !now.Before(row.ExpiresAt) || row.Attempts >= verifyCodeMaxAttempts {
		return ErrVerifyCodeInvalid
	}
	want, err := verifyCodeHash(row.VerifyCodeID, strings.TrimSpace(code))
	if err != nil {
		return err
	}
	if subtle.ConstantTimeCompare([]byte(want), []byte(row.CodeHash)) != 1 {
		if err := s.db.Model(&models.VerifyCode{}).Where("verify_code_id = ?", row.VerifyCodeID).
			UpdateColumn("attempts", gorm.Expr("attempts + 1")).Error; err != nil {
			return err
		}
		return ErrVerifyCodeInvalid
	}
	// Spent in one conditional update, so two submissions of one code cannot both pass.
	result := s.db.Model(&models.VerifyCode{}).
		Where("verify_code_id = ? AND used_at IS NULL AND attempts < ?", row.VerifyCodeID, verifyCodeMaxAttempts).
		Update("used_at", now)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrVerifyCodeInvalid
	}
	return nil
}

// Finish records how the background send of a logged request went.
func (s *VerifyCodeService) Finish(logID string, sendErr error, now time.Time) error {
	updates := map[string]any{"result": models.CodeSendSent, "sent_at": now}
	if sendErr != nil {
		updates = map[string]any{"result": models.CodeSendFailed, "reason": truncateReason(sendErr.Error())}
	}
	return s.db.Model(&models.CodeSendLog{}).Where("log_id = ? AND result = ?", logID, models.CodeSendQueued).Updates(updates).Error
}

func truncateReason(reason string) string {
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) <= codeSendReasonLimit {
		return reason
	}
	return string([]rune(reason)[:codeSendReasonLimit])
}

// Sweep deletes code requests and codes past the retention, and fails sends that stayed queued
// too long: the process that held them stopped before it sent them.
func (s *VerifyCodeService) Sweep(now time.Time) error {
	cutoff := now.Add(-codeSendLogKeep)
	if err := s.db.Where("created_at < ?", cutoff).Delete(&models.CodeSendLog{}).Error; err != nil {
		return err
	}
	if err := s.db.Where("created_at < ?", cutoff).Delete(&models.VerifyCode{}).Error; err != nil {
		return err
	}
	return s.db.Model(&models.CodeSendLog{}).
		Where("result = ? AND created_at < ?", models.CodeSendQueued, now.Add(-codeSendStale)).
		Updates(map[string]any{"result": models.CodeSendFailed, "reason": CodeSendLostReason}).Error
}

// verifyCodeHash keys the code with the server pepper and binds it to its row, so a copied hash
// matches nothing else.
func verifyCodeHash(verifyCodeID, code string) (string, error) {
	return kit.OpDigest([]byte("verify-code\x00"), []byte(verifyCodeID), []byte("\x00"), []byte(code))
}
