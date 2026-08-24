/******************************************************************************
 *  File: internal/services/client_auth_service.go
 *  Description: Business service for client / authentication / service, providing ClientAuthService and related types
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

package services

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/biztime"
	"hexlm/internal/kit"
	"hexlm/internal/kit/queue"

	"github.com/google/uuid"
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	// ErrRegisterUsernameExists 表示同应用下注册用户名已存在。
	ErrRegisterUsernameExists = errors.New("register username exists")
	// ErrRegisterEmailExists 表示同应用下注册邮箱已存在。
	ErrRegisterEmailExists = errors.New("register email exists")
	// ErrRegisterPhoneExists 表示同应用下注册手机号已存在。
	ErrRegisterPhoneExists = errors.New("register phone exists")
	// ErrChangePasswordAccountNotFound 表示改密账号不存在。
	ErrChangePasswordAccountNotFound = errors.New("change password account not found")
	// ErrChangePasswordOldPasswordIncorrect 表示旧密码不正确。
	ErrChangePasswordOldPasswordIncorrect = errors.New("change password old password incorrect")
	// ErrChangePasswordHashFailed 表示新密码 hash 生成失败。
	ErrChangePasswordHashFailed = errors.New("change password hash failed")
	// ErrForgetPasswordAccountNotFound 表示忘密账号不存在。
	ErrForgetPasswordAccountNotFound = errors.New("forget password account not found")
	// ErrForgetPasswordContactNotMatch 表示忘密邮箱或手机号不匹配。
	ErrForgetPasswordContactNotMatch = errors.New("forget password contact not match")
	// ErrForgetPasswordHashFailed 表示忘密新密码 hash 生成失败。
	ErrForgetPasswordHashFailed = errors.New("forget password hash failed")
	// ErrResetVerifyCardInvalid 表示重置身份验证卡密无效或不属于该用户。
	ErrResetVerifyCardInvalid = errors.New("reset verify card invalid for user")
	// ErrResetPasswordHashFailed 表示正式重置密码 hash 生成失败。
	ErrResetPasswordHashFailed = errors.New("reset password hash failed")
	// ErrResetPasswordCredentialConsumed 表示 reset token 已被其他请求消费。
	ErrResetPasswordCredentialConsumed = errors.New("reset password credential consumed")
	// ErrVerificationCodeInvalid 表示验证码不存在或不匹配。
	ErrVerificationCodeInvalid = errors.New("验证码错误")
	// ErrVerificationCodeUsed 表示验证码已使用。
	ErrVerificationCodeUsed = errors.New("验证码已使用")
	// ErrVerificationCodeExpired 表示验证码已过期。
	ErrVerificationCodeExpired = errors.New("验证码已过期")
	// ErrTrialUsernameGenerate 表示生成唯一试用账号失败。
	ErrTrialUsernameGenerate = errors.New("trial username generate failed")
	// ErrTrialUserCreate 表示创建试用账号失败。
	ErrTrialUserCreate = errors.New("trial user create failed")
	// ErrTrialSessionCreate 表示创建试用 session 失败。
	ErrTrialSessionCreate = errors.New("trial session create failed")
	// ErrTrialLoginMetadataUpdate 表示更新试用账号登录元数据失败。
	ErrTrialLoginMetadataUpdate = errors.New("trial login metadata update failed")
	// ErrTrialRecordCreate 表示创建试用记录失败。
	ErrTrialRecordCreate = errors.New("trial record create failed")
	// ErrTrialLimitReached indicates that a trial request lost the quota race.
	ErrTrialLimitReached = errors.New("trial limit reached")
	// ErrSQLiteWriteAdmissionBusy distinguishes application admission saturation
	// from an SQLite engine busy or locked error.
	ErrSQLiteWriteAdmissionBusy = errors.New("SQLite write admission busy")
	// ErrSQLiteWriteAdmissionNotHeld indicates that a held write helper was
	// called without the caller-owned SQLite admission permit.
	ErrSQLiteWriteAdmissionNotHeld = errors.New("SQLite write admission not held")
	// ErrAccountLoginFinalizeUserBanned indicates a user was disabled after password verification.
	ErrAccountLoginFinalizeUserBanned = errors.New("account login finalization user banned")
	// ErrAccountLoginFinalizeUserLocked indicates a user was locked after password verification.
	ErrAccountLoginFinalizeUserLocked = errors.New("account login finalization user locked")
	// ErrAccountLoginFinalizeUserExpired indicates a user expired after password verification.
	ErrAccountLoginFinalizeUserExpired = errors.New("account login finalization user expired")
	// ErrAccountLoginFinalizeDeviceRebindLimit indicates automatic device rebind reached its daily limit after password verification.
	ErrAccountLoginFinalizeDeviceRebindLimit = errors.New("account login finalization device rebind limit reached")
)

const AccountLoginStatsPersistInterval = 5 * time.Minute

const ClientLoginLogTaskType = "client_login_log"

var enqueueClientLoginLogTask = func(input LoginLogInput) (bool, error) {
	if !queue.IsInitialized() || queue.Global == nil {
		return false, nil
	}
	payload, err := json.Marshal(input)
	if err != nil {
		return true, err
	}
	return true, queue.Global.Enqueue(queue.Task{
		ID:        uuid.New().String(),
		Type:      ClientLoginLogTaskType,
		Payload:   payload,
		MaxRetry:  3,
		CreatedAt: time.Now(),
	})
}

// ClientAuthService 客户端认证服务
type ClientAuthService struct {
	db          *gorm.DB
	userService *UserService
}

// NewClientAuthService 创建客户端认证服务实例。允许注入 DB，便于测试和后续迁移；无参时使用默认 DB。
func NewClientAuthService(db ...*gorm.DB) *ClientAuthService {
	selectedDB := selectServiceDB(db...)
	return &ClientAuthService{
		db:          selectedDB,
		userService: NewUserService(selectedDB),
	}
}

// WithContext returns a service whose database work honors the supplied request context.
func (s *ClientAuthService) WithContext(ctx context.Context) *ClientAuthService {
	if ctx == nil {
		return s
	}
	db := s.db.WithContext(ctx)
	return &ClientAuthService{db: db, userService: NewUserService(db)}
}

type AccountLoginCheckFailure string

const (
	AccountLoginCheckFailureNone               AccountLoginCheckFailure = ""
	AccountLoginCheckFailureInvalidCredentials AccountLoginCheckFailure = "invalid_credentials" // #nosec G101 -- stable authentication result label, not a credential
	AccountLoginCheckFailureLocked             AccountLoginCheckFailure = "locked"
	AccountLoginCheckFailureLockedByFailures   AccountLoginCheckFailure = "locked_by_failures"
	AccountLoginCheckFailureBanned             AccountLoginCheckFailure = "banned"
)

// AccountLoginCheckInput 账密登录认证校验上下文。
type AccountLoginCheckInput struct {
	App      *models.App
	Username string
	Password string
	Now      time.Time
}

// AccountLoginCheckResult 账密登录认证校验结果。
type AccountLoginCheckResult struct {
	User      *models.LicenseUser
	Failure   AccountLoginCheckFailure
	IsExpired bool
}

// AccountLoginFinalizeInput 账密登录成功后的收尾上下文。
type AccountLoginFinalizeInput struct {
	App        *models.App
	User       *models.LicenseUser
	DeviceID   string
	DeviceInfo string
	IP         string
	UserAgent  string
	Now        time.Time
	Challenge  *ConsumeVerificationCodeInput
}

// AccountLoginFinalizeResult 账密登录成功收尾结果。
type AccountLoginFinalizeResult struct {
	Session      *models.Session
	SessionToken string
}

type loginSessionCleanupTarget struct {
	SessionID    string `gorm:"column:session_id"`
	SessionToken string `gorm:"column:session_token"`
}

const accountLoginUserSelectColumns = "user_id, created_at, updated_at, app_id, username, password_hash, email, phone, status, vip_level, balance_time, balance_points, is_permanent, is_unlimited_points, device_id, unbind_quota, unbind_count_today, last_unbind_at, admin_unbind_count, login_count, login_fail_count, locked_until, last_login_at, last_login_ip"

const accountLoginFinalizeStateSelectColumns = "status, locked_until, device_id, unbind_quota, unbind_count_today, last_unbind_at, admin_unbind_count, balance_time, balance_points, is_permanent, is_unlimited_points, login_count, login_fail_count, last_login_at, last_login_ip"

// RegisterLicenseUserInput 客户端注册用户创建上下文。
type RegisterLicenseUserInput struct {
	App      *models.App
	Username string
	Password string
	Email    string
	Phone    string
	DeviceID string
	TrialIP  string
}

// RegisterLicenseUserResult 客户端注册用户创建结果。
type RegisterLicenseUserResult struct {
	User *models.LicenseUser
}

// PrepareCardLoginInput 卡密登录创建会话前的卡密与用户解析上下文。
type PrepareCardLoginInput struct {
	AppID    string
	CardCode string
	DeviceID string
}

// PrepareCardLoginResult 卡密登录创建会话前的卡密与用户解析结果。
type PrepareCardLoginResult struct {
	Card            *models.Card
	User            *models.LicenseUser
	IsNewUser       bool
	IsCardUsedLogin bool
}

// CompleteCardLoginPreSessionInput 卡密登录创建会话前的成功写入上下文。
type CompleteCardLoginPreSessionInput struct {
	App             *models.App
	Card            *models.Card
	User            *models.LicenseUser
	DeviceID        string
	IP              string
	IsNewUser       bool
	IsCardUsedLogin bool
	Now             time.Time
}

// CreateCardLoginSessionInput 卡密登录 session 创建上下文。
type CreateCardLoginSessionInput struct {
	App        *models.App
	User       *models.LicenseUser
	DeviceID   string
	DeviceInfo string
	IP         string
	UserAgent  string
	Now        time.Time
}

// CreateCardLoginSessionResult 卡密登录 session 创建结果。
type CreateCardLoginSessionResult struct {
	Session      *models.Session
	SessionToken string
}

// ChangePasswordCheckInput 客户端改密旧密码校验上下文。
type ChangePasswordCheckInput struct {
	App         *models.App
	Username    string
	OldPassword string
}

// ChangePasswordCheckResult 客户端改密旧密码校验结果。
type ChangePasswordCheckResult struct {
	User *models.LicenseUser
}

// ChangePasswordUpdateInput 客户端改密密码更新上下文。
type ChangePasswordUpdateInput struct {
	User        *models.LicenseUser
	NewPassword string
}

// ChangePasswordLogInput 客户端改密日志上下文。
type ChangePasswordLogInput struct {
	AppID         string
	Username      string
	EmailOrPhone  string
	DeviceID      string
	IP            string
	UserAgent     string
	DeviceInfo    string
	ClientVersion string
	Success       bool
	FailReason    string
}

// ForgetPasswordCheckInput 客户端忘密用户查询上下文。
type ForgetPasswordCheckInput struct {
	App      *models.App
	Username string
}

// ForgetPasswordCheckResult 客户端忘密用户查询结果。
type ForgetPasswordCheckResult struct {
	User *models.LicenseUser
}

// ForgetPasswordContactInput 客户端忘密邮箱 / 手机匹配上下文。
type ForgetPasswordContactInput struct {
	User         *models.LicenseUser
	EmailOrPhone string
}

// ForgetPasswordUpdateInput 客户端忘密密码更新上下文。
type ForgetPasswordUpdateInput struct {
	User        *models.LicenseUser
	NewPassword string
}

// ForgetPasswordLogInput 客户端忘密日志上下文。
type ForgetPasswordLogInput struct {
	AppID         string
	Username      string
	EmailOrPhone  string
	DeviceID      string
	IP            string
	UserAgent     string
	DeviceInfo    string
	ClientVersion string
	Success       bool
	FailReason    string
}

type ResetRequestFailure string

const (
	ResetRequestFailureNone       ResetRequestFailure = ""
	ResetRequestFailureNotFound   ResetRequestFailure = "not_found"
	ResetRequestFailureBanned     ResetRequestFailure = "banned"
	ResetRequestFailureLocked     ResetRequestFailure = "locked"
	ResetRequestFailureDailyLimit ResetRequestFailure = "daily_limit"
)

// ResetRequestCheckInput 客户端密码重置请求门禁上下文。
type ResetRequestCheckInput struct {
	App      *models.App
	Username string
	Now      time.Time
}

// ResetRequestCheckResult 客户端密码重置请求门禁结果。
type ResetRequestCheckResult struct {
	User                   *models.LicenseUser
	Failure                ResetRequestFailure
	LockedRemainingMinutes int
}

type ResetCodeGateFailure string

const (
	ResetCodeGateFailureNone              ResetCodeGateFailure = ""
	ResetCodeGateFailureMethodDisabled    ResetCodeGateFailure = "method_disabled"
	ResetCodeGateFailureNotFound          ResetCodeGateFailure = "not_found"
	ResetCodeGateFailureBanned            ResetCodeGateFailure = "banned"
	ResetCodeGateFailureLocked            ResetCodeGateFailure = "locked"
	ResetCodeGateFailureCooldown          ResetCodeGateFailure = "cooldown"
	ResetCodeGateFailureDailyLimit        ResetCodeGateFailure = "daily_limit"
	ResetCodeGateFailureContactMissing    ResetCodeGateFailure = "contact_missing"
	ResetCodeGateFailureUnsupportedMethod ResetCodeGateFailure = "unsupported_method"
)

// ResetCodeGateInput 客户端重置验证码发送前门禁上下文。
type ResetCodeGateInput struct {
	App      *models.App
	Username string
	Method   string
	Now      time.Time
}

// ResetCodeGateResult 客户端重置验证码发送前门禁结果。
type ResetCodeGateResult struct {
	User              *models.LicenseUser
	Failure           ResetCodeGateFailure
	CooldownRemaining int
}

// ReserveResetCodeInput 客户端重置验证码的预约上下文。
type ReserveResetCodeInput struct {
	App       *models.App
	Username  string
	Method    string
	Code      string
	Provider  string
	ExpiresAt time.Time
	Now       time.Time
}

// ReserveResetCodeResult 客户端重置验证码预约结果。
type ReserveResetCodeResult struct {
	User              *models.LicenseUser
	Failure           ResetCodeGateFailure
	CooldownRemaining int
	EmailLog          *models.EmailLog
	SMSLog            *models.SMSLog
}

type ResetVerifyGateFailure string

const (
	ResetVerifyGateFailureNone              ResetVerifyGateFailure = ""
	ResetVerifyGateFailureMethodDisabled    ResetVerifyGateFailure = "method_disabled"
	ResetVerifyGateFailureNotFound          ResetVerifyGateFailure = "not_found"
	ResetVerifyGateFailureBanned            ResetVerifyGateFailure = "banned"
	ResetVerifyGateFailureLocked            ResetVerifyGateFailure = "locked"
	ResetVerifyGateFailureUnsupportedMethod ResetVerifyGateFailure = "unsupported_method"
)

// ResetVerifyGateInput 客户端重置身份验证门禁上下文。
type ResetVerifyGateInput struct {
	App      *models.App
	Username string
	Method   string
	Now      time.Time
}

// ResetVerifyGateResult 客户端重置身份验证门禁结果。
type ResetVerifyGateResult struct {
	User    *models.LicenseUser
	Failure ResetVerifyGateFailure
}

// StoreResetTokenInput 客户端重置身份验证成功后的 token 写入上下文。
type StoreResetTokenInput struct {
	User      *models.LicenseUser
	Token     string
	ExpiresAt time.Time
}

type ResetPasswordFailure string

const (
	ResetPasswordFailureNone         ResetPasswordFailure = ""
	ResetPasswordFailureNotFound     ResetPasswordFailure = "not_found"
	ResetPasswordFailureTokenInvalid ResetPasswordFailure = "token_invalid"
	ResetPasswordFailureTokenExpired ResetPasswordFailure = "token_expired"
)

// ResetPasswordCheckInput 客户端正式重置密码前的 token 校验上下文。
type ResetPasswordCheckInput struct {
	App        *models.App
	Username   string
	ResetToken string
	Now        time.Time
}

// ResetPasswordCheckResult 客户端正式重置密码前的 token 校验结果。
type ResetPasswordCheckResult struct {
	User    *models.LicenseUser
	Failure ResetPasswordFailure
}

// ResetPasswordCommitInput 客户端正式重置密码提交上下文。
type ResetPasswordCommitInput struct {
	App         *models.App
	User        *models.LicenseUser
	NewPassword string
	Now         time.Time
}

// ResetPasswordInput 客户端原子重置密码上下文。
type ResetPasswordInput struct {
	App         *models.App
	Username    string
	ResetToken  string
	NewPassword string
	Now         time.Time
}

// ResetPasswordResult 客户端原子重置密码结果。
type ResetPasswordResult struct {
	Failure                 ResetPasswordFailure
	PasswordValidationError string
}

type VerificationCodeGateFailure string

const (
	VerificationCodeGateFailureNone       VerificationCodeGateFailure = ""
	VerificationCodeGateFailureCooldown   VerificationCodeGateFailure = "cooldown"
	VerificationCodeGateFailureDailyLimit VerificationCodeGateFailure = "daily_limit"
)

// VerificationCodeGateInput 通用验证码发送前的频控门禁上下文。
type VerificationCodeGateInput struct {
	AppID      string
	CodeType   string
	Target     string
	Cooldown   int
	DailyLimit int
	Now        time.Time
}

// VerificationCodeGateResult 通用验证码发送前的频控门禁结果。
type VerificationCodeGateResult struct {
	Failure VerificationCodeGateFailure
}

// CreateVerificationCodeInput 通用验证码记录创建上下文。
type CreateVerificationCodeInput struct {
	AppID     string
	CodeType  string
	Target    string
	Code      string
	ExpiresAt time.Time
	IP        string
	Pending   bool
}

// ReserveVerificationCodeInput reserves a pending verification code before delivery.
type ReserveVerificationCodeInput struct {
	AppID      string
	CodeType   string
	Target     string
	Code       string
	ExpiresAt  time.Time
	IP         string
	Cooldown   int
	DailyLimit int
	Now        time.Time
}

// ReserveVerificationCodeResult contains either a pending code or a gate failure.
type ReserveVerificationCodeResult struct {
	VerificationCode *models.VerificationCode
	Failure          VerificationCodeGateFailure
}

// PublishVerificationCodeInput identifies a pending code after delivery succeeds.
type PublishVerificationCodeInput struct {
	ID  uint
	Now time.Time
}

// FailVerificationCodeInput records a delivery failure for a pending code.
type FailVerificationCodeInput struct {
	ID    uint
	Error error
	Now   time.Time
}

// ConsumeVerificationCodeInput 通用验证码消费上下文。
type ConsumeVerificationCodeInput struct {
	AppID    string
	CodeType string
	Target   string
	Code     string
	Now      time.Time
}

// TrialRecordInput 客户端试用记录创建上下文。
type TrialRecordInput struct {
	AppID    string
	DeviceID string
	IP       string
	Username string
	Email    string
	Phone    string
}

// CreateTrialLoginSessionInput 客户端试用登录事务上下文。
type CreateTrialLoginSessionInput struct {
	App        *models.App
	DeviceID   string
	DeviceInfo string
	IP         string
	UserAgent  string
	Now        time.Time
}

// CreateTrialLoginSessionResult 客户端试用登录事务结果。
type CreateTrialLoginSessionResult struct {
	User         *models.LicenseUser
	Session      *models.Session
	SessionToken string
	Username     string
}

// RegisterLogInput 客户端注册日志创建上下文。
type RegisterLogInput struct {
	AppID         string
	UserID        string
	Username      string
	Email         string
	Phone         string
	DeviceID      string
	IP            string
	UserAgent     string
	DeviceInfo    string
	ClientIP      string
	ClientVersion string
	Status        string
	ErrorMsg      string
}

// LoginLogInput 客户端登录日志创建上下文。
type LoginLogInput struct {
	AppID         string
	UserID        string
	Username      string
	DeviceID      string
	IP            string
	UserAgent     string
	DeviceInfo    string
	ClientIP      string
	ClientVersion string
	LoginMethod   string
	Status        string
	ErrorMsg      string
}

// AuthQueryLogInput 客户端授权查询日志创建上下文。
type AuthQueryLogInput struct {
	AppID         string
	QueryType     string
	Target        string
	DeviceID      string
	IP            string
	UserAgent     string
	DeviceInfo    string
	ClientVersion string
	Status        string
	ErrorMsg      string
	UserID        string
	Username      string
	BalanceTime   int
	BalancePoints int
}

// DeviceUnbindInput 客户端设备转绑提交上下文。
type DeviceUnbindInput struct {
	App         *models.App
	User        *models.LicenseUser
	NewDeviceID string
	UnbindType  string
	Now         time.Time
}

// DeviceUnbindLimitInput 客户端设备转绑次数门禁上下文。
type DeviceUnbindLimitInput struct {
	App    *models.App
	UserID string
	Now    time.Time
}

var errDeviceUnbindLimitReached = errors.New("device unbind limit reached")

type deviceUnbindLimitReachedError struct {
	maxDaily int
}

func (err deviceUnbindLimitReachedError) Error() string {
	return fmt.Sprintf("今日转绑次数已达上限（%d次）", err.maxDaily)
}

func (err deviceUnbindLimitReachedError) Is(target error) bool {
	return target == errDeviceUnbindLimitReached
}

// CheckAccountLogin 完成账密登录认证校验和失败锁定写入，不处理验证码、设备换绑和 session 收尾。
func (s *ClientAuthService) CheckAccountLogin(input AccountLoginCheckInput) (*AccountLoginCheckResult, error) {
	if input.App == nil {
		return nil, gorm.ErrInvalidData
	}
	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}

	var user models.LicenseUser
	if err := s.db.
		Select(accountLoginUserSelectColumns).
		Where("app_id = ? AND username = ?", input.App.AppID, input.Username).
		First(&user).Error; err != nil {
		return &AccountLoginCheckResult{Failure: AccountLoginCheckFailureInvalidCredentials}, nil
	}

	if user.LockedUntil != nil && user.LockedUntil.After(now) {
		return &AccountLoginCheckResult{
			User:    &user,
			Failure: AccountLoginCheckFailureLocked,
		}, nil
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(input.Password)); err != nil {
		if err := s.recordAccountLoginFailure(input.App, &user, now); err != nil {
			return nil, err
		}
		if user.LockedUntil != nil {
			return &AccountLoginCheckResult{
				User:    &user,
				Failure: AccountLoginCheckFailureLockedByFailures,
			}, nil
		}

		return &AccountLoginCheckResult{
			User:    &user,
			Failure: AccountLoginCheckFailureInvalidCredentials,
		}, nil
	}

	if user.Status == models.UserStatusBanned {
		return &AccountLoginCheckResult{
			User:    &user,
			Failure: AccountLoginCheckFailureBanned,
		}, nil
	}

	return &AccountLoginCheckResult{
		User:      &user,
		IsExpired: s.isUserExpired(&user, input.App),
	}, nil
}

func (s *ClientAuthService) recordAccountLoginFailure(app *models.App, user *models.LicenseUser, now time.Time) error {
	if app == nil || user == nil {
		return gorm.ErrInvalidData
	}

	release, acquired := kit.TryAcquireSQLiteWriteAdmissionFor(kit.SQLiteWriteAdmissionOperationClientAccountLoginFailed)
	if !acquired {
		return ErrSQLiteWriteAdmissionBusy
	}
	defer release()

	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&models.LicenseUser{}).
			Where("user_id = ? AND app_id = ?", user.UserID, user.AppID).
			Update("login_fail_count", gorm.Expr("login_fail_count + 1")).Error; err != nil {
			return err
		}

		var latest models.LicenseUser
		if err := tx.Model(&models.LicenseUser{}).
			Select("login_fail_count").
			Where("user_id = ? AND app_id = ?", user.UserID, user.AppID).
			First(&latest).Error; err != nil {
			return err
		}
		user.LoginFailCount = latest.LoginFailCount

		if user.LoginFailCount < app.ResetFailMaxAttempts {
			return nil
		}

		lockedUntil := now.Add(time.Duration(app.ResetFailLockMinutes) * time.Minute)
		if err := tx.Model(&models.LicenseUser{}).
			Where("user_id = ? AND app_id = ?", user.UserID, user.AppID).
			Update("locked_until", lockedUntil).Error; err != nil {
			return err
		}
		user.LockedUntil = &lockedUntil
		return nil
	})
}

// CheckChangePassword 完成客户端改密前的用户查询和旧密码双重校验。
func (s *ClientAuthService) CheckChangePassword(input ChangePasswordCheckInput) (*ChangePasswordCheckResult, error) {
	if input.App == nil {
		return nil, gorm.ErrInvalidData
	}

	var user models.LicenseUser
	if err := s.db.Where("app_id = ? AND username = ?", input.App.AppID, input.Username).First(&user).Error; err != nil {
		return nil, ErrChangePasswordAccountNotFound
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(input.OldPassword)); err != nil {
		return nil, ErrChangePasswordOldPasswordIncorrect
	}

	var userCheck models.LicenseUser
	if err := s.db.Where("user_id = ?", user.UserID).First(&userCheck).Error; err != nil {
		return nil, err
	}

	if err := bcrypt.CompareHashAndPassword([]byte(userCheck.PasswordHash), []byte(input.OldPassword)); err != nil {
		return nil, ErrChangePasswordOldPasswordIncorrect
	}

	return &ChangePasswordCheckResult{User: &userCheck}, nil
}

// UpdateChangePassword 生成新密码 hash 并更新客户端账号密码。
func (s *ClientAuthService) UpdateChangePassword(input ChangePasswordUpdateInput) error {
	if input.User == nil {
		return gorm.ErrInvalidData
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(input.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrChangePasswordHashFailed, err)
	}

	return s.db.Model(input.User).Updates(map[string]interface{}{
		"password_hash": string(hashedPassword),
	}).Error
}

// CreateChangePasswordLog 写入客户端改密日志。
func (s *ClientAuthService) CreateChangePasswordLog(input ChangePasswordLogInput) error {
	changePasswordLog := models.ChangePasswordLog{
		AppID:         input.AppID,
		Username:      input.Username,
		EmailOrPhone:  input.EmailOrPhone,
		DeviceID:      input.DeviceID,
		DeviceInfo:    input.DeviceInfo,
		IP:            input.IP,
		UserAgent:     input.UserAgent,
		ClientVersion: input.ClientVersion,
		Success:       input.Success,
		FailReason:    input.FailReason,
	}

	return s.db.Create(&changePasswordLog).Error
}

// CheckForgetPassword 查询客户端忘密账号。
func (s *ClientAuthService) CheckForgetPassword(input ForgetPasswordCheckInput) (*ForgetPasswordCheckResult, error) {
	if input.App == nil {
		return nil, gorm.ErrInvalidData
	}

	var user models.LicenseUser
	if err := s.db.Where("app_id = ? AND username = ?", input.App.AppID, input.Username).First(&user).Error; err != nil {
		return nil, ErrForgetPasswordAccountNotFound
	}

	return &ForgetPasswordCheckResult{User: &user}, nil
}

// ValidateForgetPasswordContact 校验客户端忘密邮箱或手机号是否属于当前账号。
func (s *ClientAuthService) ValidateForgetPasswordContact(input ForgetPasswordContactInput) error {
	if input.User == nil {
		return gorm.ErrInvalidData
	}
	if input.EmailOrPhone == "" {
		return ErrForgetPasswordContactNotMatch
	}
	if input.User.Email == input.EmailOrPhone || input.User.Phone == input.EmailOrPhone {
		return nil
	}
	return ErrForgetPasswordContactNotMatch
}

// UpdateForgetPassword 生成新密码 hash 并更新客户端忘密账号密码。
func (s *ClientAuthService) UpdateForgetPassword(input ForgetPasswordUpdateInput) error {
	if input.User == nil {
		return gorm.ErrInvalidData
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(input.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrForgetPasswordHashFailed, err)
	}

	return s.db.Model(input.User).Updates(map[string]interface{}{
		"password_hash": string(hashedPassword),
	}).Error
}

// CreateForgetPasswordLog 写入客户端忘密日志。
func (s *ClientAuthService) CreateForgetPasswordLog(input ForgetPasswordLogInput) error {
	forgetPasswordLog := models.ForgetPasswordLog{
		AppID:         input.AppID,
		Username:      input.Username,
		EmailOrPhone:  input.EmailOrPhone,
		DeviceID:      input.DeviceID,
		DeviceInfo:    input.DeviceInfo,
		IP:            input.IP,
		UserAgent:     input.UserAgent,
		ClientVersion: input.ClientVersion,
		Success:       input.Success,
		FailReason:    input.FailReason,
	}

	return s.db.Create(&forgetPasswordLog).Error
}

// CheckResetRequest 完成客户端多步骤密码重置入口的用户查询和门禁检查。
func (s *ClientAuthService) CheckResetRequest(input ResetRequestCheckInput) (*ResetRequestCheckResult, error) {
	if input.App == nil {
		return nil, gorm.ErrInvalidData
	}
	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}

	var user models.LicenseUser
	if err := s.db.Where("app_id = ? AND username = ?", input.App.AppID, input.Username).First(&user).Error; err != nil {
		return &ResetRequestCheckResult{Failure: ResetRequestFailureNotFound}, nil
	}

	if user.Status == models.UserStatusBanned {
		return &ResetRequestCheckResult{
			User:    &user,
			Failure: ResetRequestFailureBanned,
		}, nil
	}

	if user.LockedUntil != nil && user.LockedUntil.After(now) {
		return &ResetRequestCheckResult{
			User:                   &user,
			Failure:                ResetRequestFailureLocked,
			LockedRemainingMinutes: int(user.LockedUntil.Sub(now).Minutes()),
		}, nil
	}

	today := biztime.GetBizDayStart(now)
	if user.LastLoginAt != nil && user.LastLoginAt.After(today) && user.LoginCount >= input.App.ResetDailyLimit {
		return &ResetRequestCheckResult{
			User:    &user,
			Failure: ResetRequestFailureDailyLimit,
		}, nil
	}

	return &ResetRequestCheckResult{User: &user}, nil
}

// CheckResetCodeGate 完成客户端重置验证码发送前的用户查询和频控门禁检查。
func (s *ClientAuthService) CheckResetCodeGate(input ResetCodeGateInput) (*ResetCodeGateResult, error) {
	if input.App == nil {
		return nil, gorm.ErrInvalidData
	}
	if !resetVerificationMethodEnabled(input.App, input.Method) {
		return &ResetCodeGateResult{Failure: ResetCodeGateFailureMethodDisabled}, nil
	}
	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}

	var user models.LicenseUser
	if err := s.db.Where("app_id = ? AND username = ?", input.App.AppID, input.Username).First(&user).Error; err != nil {
		return &ResetCodeGateResult{Failure: ResetCodeGateFailureNotFound}, nil
	}

	if user.Status == models.UserStatusBanned {
		return &ResetCodeGateResult{
			User:    &user,
			Failure: ResetCodeGateFailureBanned,
		}, nil
	}

	if user.LockedUntil != nil && user.LockedUntil.After(now) {
		return &ResetCodeGateResult{
			User:    &user,
			Failure: ResetCodeGateFailureLocked,
		}, nil
	}
	if err := expireStaleResetCodeLogs(s.db, user.UserID, input.App.AppID, input.Method, now); err != nil {
		return nil, err
	}

	cooldownOK, remaining, err := s.checkResetCodeSendCooldown(user.UserID, input.App.AppID, input.Method, input.App.ResetCodeCooldown, now)
	if err != nil {
		return nil, err
	}
	if !cooldownOK {
		return &ResetCodeGateResult{
			User:              &user,
			Failure:           ResetCodeGateFailureCooldown,
			CooldownRemaining: remaining,
		}, nil
	}

	limitOK, err := s.checkResetCodeDailyLimit(user.UserID, input.App.AppID, input.Method, input.App.ResetCodeDailyLimit, now)
	if err != nil {
		return nil, err
	}
	if !limitOK {
		return &ResetCodeGateResult{
			User:    &user,
			Failure: ResetCodeGateFailureDailyLimit,
		}, nil
	}

	return &ResetCodeGateResult{User: &user}, nil
}

// ReserveResetCodeSend 在数据库事务中检查重置验证码门禁并创建待发送记录。
// 外部邮件和短信提供商必须在本方法返回后调用，避免网络请求持有数据库锁。
func (s *ClientAuthService) ReserveResetCodeSend(input ReserveResetCodeInput) (*ReserveResetCodeResult, error) {
	if input.App == nil || input.Code == "" {
		return nil, gorm.ErrInvalidData
	}
	if !resetCodeSendMethodSupported(input.Method) {
		return &ReserveResetCodeResult{Failure: ResetCodeGateFailureUnsupportedMethod}, nil
	}
	if !resetVerificationMethodEnabled(input.App, input.Method) {
		return &ReserveResetCodeResult{Failure: ResetCodeGateFailureMethodDisabled}, nil
	}

	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}
	expiresAt := input.ExpiresAt
	if expiresAt.IsZero() {
		expiresAt = now.Add(10 * time.Minute)
	}

	result := &ReserveResetCodeResult{}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var user models.LicenseUser
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("app_id = ? AND username = ?", input.App.AppID, input.Username).
			First(&user).Error; err != nil {
			result.Failure = ResetCodeGateFailureNotFound
			return nil
		}

		result.User = &user
		if user.Status == models.UserStatusBanned {
			result.Failure = ResetCodeGateFailureBanned
			return nil
		}
		if user.LockedUntil != nil && user.LockedUntil.After(now) {
			result.Failure = ResetCodeGateFailureLocked
			return nil
		}
		if err := expireStaleResetCodeLogs(tx, user.UserID, input.App.AppID, input.Method, now); err != nil {
			return err
		}

		cooldownOK, remaining, err := checkResetCodeSendCooldownWithDB(tx, user.UserID, input.App.AppID, input.Method, input.App.ResetCodeCooldown, now)
		if err != nil {
			return err
		}
		if !cooldownOK {
			result.Failure = ResetCodeGateFailureCooldown
			result.CooldownRemaining = remaining
			return nil
		}

		limitOK, err := checkResetCodeDailyLimitWithDB(tx, user.UserID, input.App.AppID, input.Method, input.App.ResetCodeDailyLimit, now)
		if err != nil {
			return err
		}
		if !limitOK {
			result.Failure = ResetCodeGateFailureDailyLimit
			return nil
		}

		codeSalt := models.GenerateSalt()
		codeHash := models.HashAnswer(input.Code, codeSalt)
		switch input.Method {
		case "email":
			if user.Email == "" {
				result.Failure = ResetCodeGateFailureContactMissing
				return nil
			}
			emailLog := &models.EmailLog{
				AppID:               input.App.AppID,
				ToUserID:            user.UserID,
				ToUsername:          user.Username,
				ToEmail:             user.Email,
				Subject:             input.App.Name + " - 验证码",
				Content:             "密码重置验证码已生成，10分钟内有效。请勿泄露给他人。",
				Template:            "password_reset",
				VerifyCode:          codeHash,
				VerifyCodeSalt:      codeSalt,
				VerifyCodeExpiresAt: &expiresAt,
				Status:              models.EmailStatusPending,
				Provider:            "smtp",
				CreatedAt:           now,
			}
			if err := tx.Create(emailLog).Error; err != nil {
				return err
			}
			result.EmailLog = emailLog
		case "sms":
			if user.Phone == "" {
				result.Failure = ResetCodeGateFailureContactMissing
				return nil
			}
			smsLog := &models.SMSLog{
				AppID:               input.App.AppID,
				ToUserID:            user.UserID,
				ToUsername:          user.Username,
				ToPhone:             user.Phone,
				Content:             input.App.Name + "密码重置验证码已生成，10分钟内有效。请勿泄露给他人。",
				Template:            "password_reset",
				VerifyCode:          codeHash,
				VerifyCodeSalt:      codeSalt,
				VerifyCodeExpiresAt: &expiresAt,
				Status:              models.SMSStatusPending,
				Provider:            input.Provider,
				CreatedAt:           now,
			}
			if err := tx.Create(smsLog).Error; err != nil {
				return err
			}
			result.SMSLog = smsLog
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// expireStaleResetCodeLogs releases reservations left pending/in-flight after
// their verification window. It is deliberately scoped to one user, app and
// delivery method so a retry cannot consume another account's quota.
func expireStaleResetCodeLogs(db *gorm.DB, userID, appID, method string, now time.Time) error {
	if db == nil || userID == "" || appID == "" {
		return gorm.ErrInvalidData
	}
	if now.IsZero() {
		now = time.Now()
	}
	switch method {
	case "email":
		return db.Model(&models.EmailLog{}).
			Where("to_user_id = ? AND app_id = ? AND status IN ? AND verify_code_expires_at IS NOT NULL AND verify_code_expires_at <= ?",
				userID, appID, []string{models.EmailStatusPending, models.EmailStatusSending}, now).
			Updates(map[string]interface{}{"status": models.EmailStatusExpired}).Error
	case "sms":
		return db.Model(&models.SMSLog{}).
			Where("to_user_id = ? AND app_id = ? AND status IN ? AND verify_code_expires_at IS NOT NULL AND verify_code_expires_at <= ?",
				userID, appID, []string{models.SMSStatusPending, models.SMSStatusSending}, now).
			Updates(map[string]interface{}{"status": models.SMSStatusExpired}).Error
	default:
		return nil
	}
}

// CheckResetVerifyGate 完成客户端重置身份验证前的用户查询和门禁检查。
func (s *ClientAuthService) CheckResetVerifyGate(input ResetVerifyGateInput) (*ResetVerifyGateResult, error) {
	if input.App == nil {
		return nil, gorm.ErrInvalidData
	}
	if !resetVerificationMethodEnabled(input.App, input.Method) {
		return &ResetVerifyGateResult{Failure: ResetVerifyGateFailureMethodDisabled}, nil
	}
	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}

	var user models.LicenseUser
	if err := s.db.Where("app_id = ? AND username = ?", input.App.AppID, input.Username).First(&user).Error; err != nil {
		return &ResetVerifyGateResult{Failure: ResetVerifyGateFailureNotFound}, nil
	}

	if user.Status == models.UserStatusBanned {
		return &ResetVerifyGateResult{
			User:    &user,
			Failure: ResetVerifyGateFailureBanned,
		}, nil
	}

	if user.ResetLockedUntil != nil && user.ResetLockedUntil.After(now) {
		return &ResetVerifyGateResult{
			User:    &user,
			Failure: ResetVerifyGateFailureLocked,
		}, nil
	}

	return &ResetVerifyGateResult{User: &user}, nil
}

// VerifyManualResetCode verifies a stored manual reset credential without
// exposing or reconstructing its plaintext value.
func (s *ClientAuthService) VerifyManualResetCode(user *models.LicenseUser, code string) bool {
	if user == nil {
		return false
	}
	return kit.VerifyEncodedCredential(user.PendingVerifyCode, "MANUAL", code)
}

func resetVerificationMethodEnabled(app *models.App, method string) bool {
	if app == nil || !resetVerificationMethodSupported(method) {
		return false
	}
	for _, configuredMethod := range strings.Split(app.AuthMethods, ",") {
		if strings.TrimSpace(configuredMethod) == method {
			return true
		}
	}
	return false
}

// resetCodeSendMethodSupported 判定方法是否可发送验证码（仅 email/sms 有发送动作）。
func resetCodeSendMethodSupported(method string) bool {
	return method == "email" || method == "sms"
}

// resetVerificationMethodSupported 判定验证方法是否为系统支持的合法方法。
// 与 ClientVerifyReset 的 switch 分支保持一致：email/sms 可发送验证码，
// manual/card/security/device 为纯验证型方法。
func resetVerificationMethodSupported(method string) bool {
	return method == "email" || method == "sms" || method == "manual" || method == "card" || method == "security" || method == "device"
}

// ValidateResetVerifyCard 校验重置身份验证卡密是否属于当前用户。
func (s *ClientAuthService) ValidateResetVerifyCard(appID, cardCode, userID string) error {
	var card models.Card
	if err := s.db.Where("app_id = ? AND code = ? AND used_by = ?", appID, cardCode, userID).First(&card).Error; err != nil {
		return ErrResetVerifyCardInvalid
	}
	return nil
}

// RecordResetVerifyFailure 记录客户端重置身份验证失败次数，并在达到阈值后锁定。
func (s *ClientAuthService) RecordResetVerifyFailure(app *models.App, user *models.LicenseUser, now time.Time) error {
	if app == nil || user == nil {
		return gorm.ErrInvalidData
	}
	if now.IsZero() {
		now = time.Now()
	}

	var finalFailCount int
	var finalLockedUntil *time.Time
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		var current models.LicenseUser
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("user_id = ? AND app_id = ?", user.UserID, app.AppID).
			First(&current).Error; err != nil {
			return err
		}

		if current.ResetLockedUntil != nil && current.ResetLockedUntil.After(now) {
			finalFailCount = current.ResetFailCount
			lockedUntil := *current.ResetLockedUntil
			finalLockedUntil = &lockedUntil
			return nil
		}

		failCount := current.ResetFailCount + 1
		updates := map[string]interface{}{
			"reset_fail_count": failCount,
		}
		if failCount >= app.ResetFailMaxAttempts {
			lockUntil := now.Add(time.Duration(app.ResetFailLockMinutes) * time.Minute)
			updates["reset_locked_until"] = lockUntil
			updates["reset_fail_count"] = 0
		}

		if err := tx.Model(&current).Updates(updates).Error; err != nil {
			return err
		}

		finalFailCount = failCount
		if current.ResetLockedUntil != nil {
			lockedUntil := *current.ResetLockedUntil
			finalLockedUntil = &lockedUntil
		}
		if lockUntil, ok := updates["reset_locked_until"].(time.Time); ok {
			finalFailCount = 0
			finalLockedUntil = &lockUntil
		}
		return nil
	}); err != nil {
		return err
	}

	user.ResetFailCount = finalFailCount
	user.ResetLockedUntil = finalLockedUntil
	return nil
}

// StoreResetToken 写入客户端重置身份验证成功后的 reset token。
func (s *ClientAuthService) StoreResetToken(input StoreResetTokenInput) error {
	if input.User == nil {
		return gorm.ErrInvalidData
	}

	pendingCode, err := kit.EncodeCredentialVerifier("RESET", input.Token)
	if err != nil {
		return err
	}
	if err := s.db.Model(input.User).Updates(map[string]interface{}{
		"pending_verify_code":    pendingCode,
		"pending_verify_expires": input.ExpiresAt,
		"reset_fail_count":       0,
	}).Error; err != nil {
		return err
	}

	input.User.PendingVerifyCode = pendingCode
	input.User.PendingVerifyExpires = &input.ExpiresAt
	input.User.ResetFailCount = 0
	return nil
}

// CheckResetPassword 完成客户端正式重置密码前的用户查询和 reset token 校验。
func (s *ClientAuthService) CheckResetPassword(input ResetPasswordCheckInput) (*ResetPasswordCheckResult, error) {
	if input.App == nil {
		return nil, gorm.ErrInvalidData
	}
	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}

	var user models.LicenseUser
	if err := s.db.Where("app_id = ? AND username = ?", input.App.AppID, input.Username).First(&user).Error; err != nil {
		return &ResetPasswordCheckResult{Failure: ResetPasswordFailureNotFound}, nil
	}

	if !kit.VerifyEncodedCredential(user.PendingVerifyCode, "RESET", input.ResetToken) {
		return &ResetPasswordCheckResult{
			User:    &user,
			Failure: ResetPasswordFailureTokenInvalid,
		}, nil
	}
	if user.PendingVerifyExpires == nil || user.PendingVerifyExpires.Before(now) {
		return &ResetPasswordCheckResult{
			User:    &user,
			Failure: ResetPasswordFailureTokenExpired,
		}, nil
	}

	return &ResetPasswordCheckResult{User: &user}, nil
}

// CommitResetPassword 提交客户端正式重置密码，并下线该用户当前应用下的 session。
func (s *ClientAuthService) CommitResetPassword(input ResetPasswordCommitInput) error {
	if input.App == nil || input.User == nil {
		return gorm.ErrInvalidData
	}
	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(input.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrResetPasswordHashFailed, err)
	}

	var sessionTokens []string
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		var err error
		sessionTokens, err = commitResetPasswordInTransaction(tx, input.App, input.User, string(hashedPassword), now)
		return err
	}); err != nil {
		return err
	}

	deleteSessionTokenCaches(sessionTokens)
	input.User.PasswordHash = string(hashedPassword)
	input.User.PendingVerifyCode = ""
	input.User.PendingVerifyExpires = nil
	input.User.ResetFailCount = 0
	input.User.ResetLockedUntil = nil
	input.User.LastResetAt = &now
	return nil
}

// ResetPassword 在同一个服务事务中校验并消费 reset token、更新密码及下线 session。
func (s *ClientAuthService) ResetPassword(input ResetPasswordInput) (*ResetPasswordResult, error) {
	if input.App == nil {
		return nil, gorm.ErrInvalidData
	}
	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}

	result := &ResetPasswordResult{}
	var sessionTokens []string
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var user models.LicenseUser
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("app_id = ? AND username = ?", input.App.AppID, input.Username).
			First(&user).Error; err != nil {
			result.Failure = ResetPasswordFailureNotFound
			return nil
		}

		if !kit.VerifyEncodedCredential(user.PendingVerifyCode, "RESET", input.ResetToken) {
			result.Failure = ResetPasswordFailureTokenInvalid
			return nil
		}
		if user.PendingVerifyExpires == nil || user.PendingVerifyExpires.Before(now) {
			result.Failure = ResetPasswordFailureTokenExpired
			return nil
		}
		if err := kit.ValidateAccountPassword(input.NewPassword); err != nil {
			result.PasswordValidationError = err.Error()
			return nil
		}

		hashedPassword, err := bcrypt.GenerateFromPassword([]byte(input.NewPassword), bcrypt.DefaultCost)
		if err != nil {
			return fmt.Errorf("%w: %v", ErrResetPasswordHashFailed, err)
		}
		sessionTokens, err = commitResetPasswordInTransaction(tx, input.App, &user, string(hashedPassword), now)
		if errors.Is(err, ErrResetPasswordCredentialConsumed) {
			result.Failure = ResetPasswordFailureTokenInvalid
			return nil
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	if result.Failure == ResetPasswordFailureNone {
		deleteSessionTokenCaches(sessionTokens)
	}
	return result, nil
}

func commitResetPasswordInTransaction(tx *gorm.DB, app *models.App, user *models.LicenseUser, passwordHash string, now time.Time) ([]string, error) {
	if tx == nil || app == nil || user == nil {
		return nil, gorm.ErrInvalidData
	}

	result := tx.Model(&models.LicenseUser{}).
		Where("user_id = ? AND app_id = ? AND pending_verify_code = ? AND pending_verify_expires >= ?",
			user.UserID, app.AppID, user.PendingVerifyCode, now).
		Updates(map[string]interface{}{
			"password_hash":          passwordHash,
			"pending_verify_code":    "",
			"pending_verify_expires": nil,
			"reset_fail_count":       0,
			"reset_locked_until":     nil,
			"last_reset_at":          now,
		})
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected != 1 {
		return nil, ErrResetPasswordCredentialConsumed
	}

	var sessionTokens []string
	if err := tx.Model(&models.Session{}).
		Where("app_id = ? AND user_id = ?", app.AppID, user.UserID).
		Pluck("session_token", &sessionTokens).Error; err != nil {
		return nil, err
	}
	if err := tx.Model(&models.Session{}).
		Where("app_id = ? AND user_id = ?", app.AppID, user.UserID).
		Update("status", models.SessionStatusOffline).Error; err != nil {
		return nil, err
	}
	return sessionTokens, nil
}

// CheckVerificationCodeGate 完成通用验证码发送前的冷却和日限门禁检查。
func (s *ClientAuthService) CheckVerificationCodeGate(input VerificationCodeGateInput) (*VerificationCodeGateResult, error) {
	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}
	return checkVerificationCodeGateWithDB(s.db, input, now)
}

func checkVerificationCodeGateWithDB(db *gorm.DB, input VerificationCodeGateInput, now time.Time) (*VerificationCodeGateResult, error) {

	var recentCount int64
	cooldownTime := now.Add(-time.Duration(input.Cooldown) * time.Second)
	if err := db.Model(&models.VerificationCode{}).
		Where("app_id = ? AND target = ? AND type = ? AND (((status = ? OR status IS NULL) AND created_at > ?) OR (status = ? AND expires_at >= ?))",
			input.AppID, input.Target, input.CodeType, models.VerificationCodeStatusSuccess, cooldownTime, models.VerificationCodeStatusPending, now).
		Count(&recentCount).Error; err != nil {
		return nil, err
	}
	if recentCount > 0 {
		return &VerificationCodeGateResult{Failure: VerificationCodeGateFailureCooldown}, nil
	}

	var dailyCount int64
	todayStart := biztime.GetBizDayStart(now).In(now.Location())
	if err := db.Model(&models.VerificationCode{}).
		Where("app_id = ? AND target = ? AND type = ? AND created_at >= ? AND (status = ? OR status IS NULL)",
			input.AppID, input.Target, input.CodeType, todayStart, models.VerificationCodeStatusSuccess).
		Count(&dailyCount).Error; err != nil {
		return nil, err
	}
	if dailyCount >= int64(input.DailyLimit) {
		return &VerificationCodeGateResult{Failure: VerificationCodeGateFailureDailyLimit}, nil
	}

	return &VerificationCodeGateResult{}, nil
}

// ReserveVerificationCode checks the delivery gate and writes a pending code while holding the target lock.
func (s *ClientAuthService) ReserveVerificationCode(input ReserveVerificationCodeInput) (*ReserveVerificationCodeResult, error) {
	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}
	result := &ReserveVerificationCodeResult{}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := lockVerificationCodeDeliveryTarget(tx, input.AppID, input.CodeType, input.Target); err != nil {
			return err
		}
		gate, err := checkVerificationCodeGateWithDB(tx, VerificationCodeGateInput{
			AppID: input.AppID, CodeType: input.CodeType, Target: input.Target,
			Cooldown: input.Cooldown, DailyLimit: input.DailyLimit, Now: now,
		}, now)
		if err != nil {
			return err
		}
		if gate.Failure != VerificationCodeGateFailureNone {
			result.Failure = gate.Failure
			return nil
		}
		verificationCode, err := createVerificationCodeWithDB(tx, CreateVerificationCodeInput{
			AppID: input.AppID, CodeType: input.CodeType, Target: input.Target, Code: input.Code,
			ExpiresAt: input.ExpiresAt, IP: input.IP, Pending: true,
		})
		if err != nil {
			return err
		}
		result.VerificationCode = verificationCode
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// CreateVerificationCode 创建通用验证码记录。
func (s *ClientAuthService) CreateVerificationCode(input CreateVerificationCodeInput) (*models.VerificationCode, error) {
	return createVerificationCodeWithDB(s.db, input)
}

func createVerificationCodeWithDB(db *gorm.DB, input CreateVerificationCodeInput) (*models.VerificationCode, error) {
	salt, verifier, err := kit.NewCredentialVerifier(input.Code)
	if err != nil {
		return nil, err
	}

	verificationCode := &models.VerificationCode{
		AppID:       input.AppID,
		Code:        verifier,
		CodeSalt:    salt,
		CodeVersion: kit.CredentialVerifierVersion,
		Type:        input.CodeType,
		Target:      input.Target,
		Used:        false,
		ExpiresAt:   input.ExpiresAt,
		IP:          input.IP,
		Status:      models.VerificationCodeStatusSuccess,
	}
	if input.Pending {
		verificationCode.Status = models.VerificationCodeStatusPending
	}
	if err := db.Create(verificationCode).Error; err != nil {
		return nil, err
	}
	return verificationCode, nil
}

const verificationCodePendingPredicate = "id = ? AND status = ?"

// PublishVerificationCode makes a delivered code eligible for verification.
func (s *ClientAuthService) PublishVerificationCode(input PublishVerificationCodeInput) error {
	if input.ID == 0 {
		return ErrVerificationCodeInvalid
	}
	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		var verificationCode models.VerificationCode
		if err := tx.Where(verificationCodePendingPredicate, input.ID, models.VerificationCodeStatusPending).First(&verificationCode).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrVerificationCodeInvalid
			}
			return err
		}
		if err := lockVerificationCodeDeliveryTarget(tx, verificationCode.AppID, verificationCode.Type, verificationCode.Target); err != nil {
			return err
		}
		if err := tx.Model(&models.VerificationCode{}).
			Where("app_id = ? AND type = ? AND target = ? AND id <> ? AND used = ? AND expires_at >= ? AND (status = ? OR status IS NULL)",
				verificationCode.AppID, verificationCode.Type, verificationCode.Target, verificationCode.ID, false, now, models.VerificationCodeStatusSuccess).
			Updates(map[string]interface{}{"used": true, "used_at": &now, "updated_at": now}).Error; err != nil {
			return err
		}
		result := tx.Model(&models.VerificationCode{}).
			Where(verificationCodePendingPredicate, input.ID, models.VerificationCodeStatusPending).
			Updates(map[string]interface{}{"status": models.VerificationCodeStatusSuccess, "delivery_error": "", "updated_at": now})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrVerificationCodeInvalid
		}
		return nil
	})
}

// FailVerificationCode records provider failure without making the code usable.
func (s *ClientAuthService) FailVerificationCode(input FailVerificationCodeInput) error {
	if input.ID == 0 {
		return ErrVerificationCodeInvalid
	}
	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}
	errorMessage := "delivery failed"
	if input.Error != nil {
		errorMessage = strings.TrimSpace(input.Error.Error())
	}
	if len(errorMessage) > 512 {
		errorMessage = errorMessage[:512]
	}
	result := s.db.Model(&models.VerificationCode{}).
		Where(verificationCodePendingPredicate, input.ID, models.VerificationCodeStatusPending).
		Updates(map[string]interface{}{"status": models.VerificationCodeStatusFailed, "delivery_error": errorMessage, "updated_at": now})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrVerificationCodeInvalid
	}
	return nil
}

func lockVerificationCodeDeliveryTarget(tx *gorm.DB, appID, codeType, target string) error {
	if tx == nil || appID == "" || codeType == "" || target == "" {
		return ErrVerificationCodeInvalid
	}
	lock := models.VerificationCodeDeliveryLock{AppID: appID, CodeType: codeType, Target: target}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&lock).Error; err != nil {
		return err
	}
	return tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("app_id = ? AND type = ? AND target = ?", appID, codeType, target).
		First(&lock).Error
}

// ConsumeVerificationCode 校验并标记通用验证码为已使用。
func (s *ClientAuthService) ConsumeVerificationCode(input ConsumeVerificationCodeInput) error {
	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		return consumeVerificationCodeInTransaction(tx, input, now)
	})
}

func consumeVerificationCodeInTransaction(tx *gorm.DB, input ConsumeVerificationCodeInput, now time.Time) error {
	if tx == nil || input.AppID == "" || input.CodeType == "" || input.Target == "" || input.Code == "" {
		return ErrVerificationCodeInvalid
	}

	var verificationCodes []models.VerificationCode
	if err := tx.Where("app_id = ? AND type = ? AND target = ? AND (status = ? OR status IS NULL)",
		input.AppID, input.CodeType, input.Target, models.VerificationCodeStatusSuccess).
		Order("created_at desc").
		Find(&verificationCodes).Error; err != nil {
		return ErrVerificationCodeInvalid
	}

	var verificationCode *models.VerificationCode
	for i := range verificationCodes {
		if kit.VerifyCredentialVerifierVersioned(input.Code, verificationCodes[i].CodeSalt, verificationCodes[i].Code, verificationCodes[i].CodeVersion) {
			verificationCode = &verificationCodes[i]
			break
		}
	}
	if verificationCode == nil {
		return ErrVerificationCodeInvalid
	}
	if verificationCode.Used {
		return ErrVerificationCodeUsed
	}
	if verificationCode.ExpiresAt.Before(now) {
		return ErrVerificationCodeExpired
	}

	result := tx.Model(&models.VerificationCode{}).
		Where("id = ? AND used = ? AND expires_at >= ?", verificationCode.ID, false, now).
		Updates(map[string]interface{}{
			"used":    true,
			"used_at": &now,
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 1 {
		return nil
	}

	var current models.VerificationCode
	if err := tx.Select("used", "expires_at").Where("id = ?", verificationCode.ID).First(&current).Error; err != nil {
		return ErrVerificationCodeInvalid
	}
	if current.ExpiresAt.Before(now) {
		return ErrVerificationCodeExpired
	}
	return ErrVerificationCodeUsed
}

func (s *ClientAuthService) checkResetCodeSendCooldown(userID, appID, method string, cooldown int, now time.Time) (bool, int, error) {
	return checkResetCodeSendCooldownWithDB(s.db, userID, appID, method, cooldown, now)
}

func checkResetCodeSendCooldownWithDB(db *gorm.DB, userID, appID, method string, cooldown int, now time.Time) (bool, int, error) {
	var lastSentAt time.Time
	var err error
	countedStatuses := []string{models.EmailStatusPending, models.EmailStatusSending, models.EmailStatusSuccess}

	switch method {
	case "email":
		err = db.Model(&models.EmailLog{}).
			Where("to_user_id = ? AND app_id = ? AND status IN ?", userID, appID, countedStatuses).
			Order("created_at DESC").
			Pluck("created_at", &lastSentAt).Error
	case "sms":
		err = db.Model(&models.SMSLog{}).
			Where("to_user_id = ? AND app_id = ? AND status IN ?", userID, appID, countedStatuses).
			Order("created_at DESC").
			Pluck("created_at", &lastSentAt).Error
	default:
		return true, 0, nil
	}
	if err != nil {
		return false, 0, err
	}

	elapsed := now.Sub(lastSentAt).Seconds()
	if elapsed < float64(cooldown) {
		return false, cooldown - int(elapsed), nil
	}
	return true, 0, nil
}

func (s *ClientAuthService) checkResetCodeDailyLimit(userID, appID, method string, limit int, now time.Time) (bool, error) {
	return checkResetCodeDailyLimitWithDB(s.db, userID, appID, method, limit, now)
}

func checkResetCodeDailyLimitWithDB(db *gorm.DB, userID, appID, method string, limit int, now time.Time) (bool, error) {
	today := biztime.GetBizDayStart(now)
	var count int64
	var err error
	countedStatuses := []string{models.EmailStatusPending, models.EmailStatusSending, models.EmailStatusSuccess}

	switch method {
	case "email":
		err = db.Model(&models.EmailLog{}).
			Where("to_user_id = ? AND app_id = ? AND created_at >= ? AND status IN ?", userID, appID, today, countedStatuses).
			Count(&count).Error
	case "sms":
		err = db.Model(&models.SMSLog{}).
			Where("to_user_id = ? AND app_id = ? AND created_at >= ? AND status IN ?", userID, appID, today, countedStatuses).
			Count(&count).Error
	default:
		return true, nil
	}
	if err != nil {
		return false, err
	}
	if limit <= 0 {
		return true, nil
	}
	return count < int64(limit), nil
}

// RegisterLicenseUser 完成客户端注册中的用户查重、密码 hash 和 LicenseUser 创建。
func (s *ClientAuthService) RegisterLicenseUser(input RegisterLicenseUserInput) (*RegisterLicenseUserResult, error) {
	if err := s.validateRegisterLicenseUser(input); err != nil {
		return nil, err
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	user := newRegisteredLicenseUser(input, string(hashedPassword))
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		return registerLicenseUserInTransaction(tx, input, &user)
	}); err != nil {
		if isRegisterDuplicateError(err) {
			return nil, s.registerDuplicateIdentityError(input)
		}
		return nil, err
	}

	return &RegisterLicenseUserResult{User: &user}, nil
}

func (s *ClientAuthService) validateRegisterLicenseUser(input RegisterLicenseUserInput) error {
	if input.App == nil {
		return gorm.ErrInvalidData
	}
	return s.CheckRegisterIdentityAvailable(input)
}

func newRegisteredLicenseUser(input RegisterLicenseUserInput, passwordHash string) models.LicenseUser {
	user := models.LicenseUser{
		AppID:        input.App.AppID,
		Username:     input.Username,
		PasswordHash: passwordHash,
		Email:        input.Email,
		Phone:        input.Phone,
		Status:       models.UserStatusActive,
	}
	if input.App.BindDevice && input.DeviceID != "" {
		user.DeviceID = input.DeviceID
		user.UnbindQuota = input.App.DefaultUnbindQuota
	}
	if input.App.AllowTrial && input.App.TrialTime > 0 {
		user.BalanceTime = input.App.TrialTime
		user.TrialUsed = true
	}
	if input.App.AllowTrial && input.App.TrialPoints > 0 {
		user.BalancePoints = input.App.TrialPoints
	}
	return user
}

func registerLicenseUserInTransaction(tx *gorm.DB, input RegisterLicenseUserInput, user *models.LicenseUser) error {
	if err := enforceRegistrationTrialLimit(tx, input); err != nil {
		return err
	}
	if err := tx.Create(user).Error; err != nil {
		return err
	}
	return createRegistrationTrialRecord(tx, input, user)
}

func registrationRequiresTrialRecord(input RegisterLicenseUserInput) bool {
	return input.App.AllowTrial && input.App.TrialLimitEnabled && input.TrialIP != ""
}

func enforceRegistrationTrialLimit(tx *gorm.DB, input RegisterLicenseUserInput) error {
	if !registrationRequiresTrialRecord(input) {
		return nil
	}
	quotaApp, err := lockRegistrationTrialQuotaApp(tx, input.App)
	if err != nil {
		return err
	}
	allowed, limitErr := checkTrialLimitWithDB(tx, quotaApp, input.DeviceID, input.TrialIP)
	if !allowed {
		if limitErr != nil {
			return fmt.Errorf("%w: %v", ErrTrialLimitReached, limitErr)
		}
		return ErrTrialLimitReached
	}
	return limitErr
}

func lockRegistrationTrialQuotaApp(tx *gorm.DB, app *models.App) (*models.App, error) {
	quotaApp := &models.App{}
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("app_id = ?", app.AppID).First(quotaApp).Error; err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
		return app, nil
	}
	return quotaApp, nil
}

func createRegistrationTrialRecord(tx *gorm.DB, input RegisterLicenseUserInput, user *models.LicenseUser) error {
	if !registrationRequiresTrialRecord(input) {
		return nil
	}
	if err := tx.Create(&models.TrialRecord{
		AppID: input.App.AppID, DeviceID: input.DeviceID, IP: input.TrialIP,
		Username: user.Username, Email: input.Email, Phone: input.Phone,
	}).Error; err != nil {
		return fmt.Errorf("%w: %v", ErrTrialRecordCreate, err)
	}
	return nil
}

func (s *ClientAuthService) registerDuplicateIdentityError(input RegisterLicenseUserInput) error {
	duplicate, _ := findRegisterDuplicateIdentity(s.db, input, true)
	if duplicate != nil {
		return duplicate
	}
	return ErrRegisterUsernameExists
}

func isRegisterDuplicateError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return true
	}
	errText := strings.ToLower(err.Error())
	return strings.Contains(errText, "idx_license_user_app_username_unique") ||
		strings.Contains(errText, "license_users.app_id, license_users.username") ||
		strings.Contains(errText, "unique constraint failed") ||
		strings.Contains(errText, "duplicate") ||
		strings.Contains(errText, "duplicated")
}

// CheckRegisterIdentityAvailable 检查客户端注册身份字段是否可用。
func (s *ClientAuthService) CheckRegisterIdentityAvailable(input RegisterLicenseUserInput) error {
	if input.App == nil {
		return gorm.ErrInvalidData
	}
	duplicate, err := findRegisterDuplicateIdentity(s.db, input, false)
	if err != nil {
		return err
	}
	return duplicate
}

const (
	registerUsernameIdentityPredicate = "app_id = ? AND username = ?"
	registerEmailIdentityPredicate    = "app_id = ? AND email = ?"
	registerPhoneIdentityPredicate    = "app_id = ? AND phone = ?"
)

type registerIdentityField struct {
	predicate      string
	value          string
	duplicateError error
}

func registerIdentityFields(input RegisterLicenseUserInput) []registerIdentityField {
	fields := []registerIdentityField{{
		predicate:      registerUsernameIdentityPredicate,
		value:          input.Username,
		duplicateError: ErrRegisterUsernameExists,
	}}
	if input.Email != "" {
		fields = append(fields, registerIdentityField{
			predicate:      registerEmailIdentityPredicate,
			value:          input.Email,
			duplicateError: ErrRegisterEmailExists,
		})
	}
	if input.Phone != "" {
		fields = append(fields, registerIdentityField{
			predicate:      registerPhoneIdentityPredicate,
			value:          input.Phone,
			duplicateError: ErrRegisterPhoneExists,
		})
	}
	return fields
}

func findRegisterDuplicateIdentity(db *gorm.DB, input RegisterLicenseUserInput, ignoreQueryErrors bool) (error, error) {
	for _, field := range registerIdentityFields(input) {
		var count int64
		if err := db.Model(&models.LicenseUser{}).
			Where(field.predicate, input.App.AppID, field.value).
			Count(&count).Error; err != nil {
			if ignoreQueryErrors {
				continue
			}
			return nil, err
		}
		if count > 0 {
			return field.duplicateError, nil
		}
	}
	return nil, nil
}

// PrepareCardLogin 解析卡密登录中的卡密和用户，不执行充值、绑定和登录元数据写入。
func (s *ClientAuthService) PrepareCardLogin(input PrepareCardLoginInput) (*PrepareCardLoginResult, error) {
	card, existingUser, err := s.validateCardForLogin(input.AppID, input.CardCode)
	if err != nil {
		return nil, err
	}

	if card.Status == models.CardStatusBound && existingUser != nil {
		return &PrepareCardLoginResult{
			Card:            card,
			User:            existingUser,
			IsCardUsedLogin: true,
		}, nil
	}

	user, isNewUser, err := s.findOrCreateUserForCard(card, input.DeviceID)
	if err != nil {
		return nil, err
	}

	return &PrepareCardLoginResult{
		Card:      card,
		User:      user,
		IsNewUser: isNewUser,
	}, nil
}

// CompleteCardLoginPreSession 完成卡密登录创建会话前的充值、卡密绑定和用户登录元数据写入。
func (s *ClientAuthService) CompleteCardLoginPreSession(input CompleteCardLoginPreSessionInput) error {
	if input.App == nil || input.Card == nil || input.User == nil {
		return gorm.ErrInvalidData
	}
	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}
	if !input.IsCardUsedLogin {
		if _, _, err := NormalizeProductEntitlements(input.Card.Type, input.Card.IsPermanent, input.Card.IsUnlimitedPoints, input.Card.TimeValue, input.Card.PointsValue); err != nil {
			return err
		}
	}

	if err := s.db.Transaction(func(tx *gorm.DB) error {
		if !input.IsCardUsedLogin {
			claim := tx.Model(&models.Card{}).
				Where("card_id = ? AND status = ?", input.Card.CardID, models.CardStatusUnused).
				Updates(map[string]interface{}{
					"status":  models.CardStatusBound,
					"used_by": input.User.UserID,
					"used_at": now,
				})
			if claim.Error != nil {
				return claim.Error
			}
			if claim.RowsAffected == 0 {
				return ErrRechargeCardAlreadyUsed
			}
			if err := completeShopOrderForCardTx(tx, input.Card.CardID, now); err != nil {
				return err
			}

			if input.IsNewUser {
				if err := tx.Create(input.User).Error; err != nil {
					return err
				}
			} else {
				updates := map[string]interface{}{
					"balance_time":   gorm.Expr("balance_time + ?", input.Card.TimeValue),
					"balance_points": gorm.Expr("balance_points + ?", input.Card.PointsValue),
				}
				if input.Card.IsPermanent {
					updates["is_permanent"] = true
					if input.User.Status == models.UserStatusExpired {
						updates["status"] = models.UserStatusActive
					}
				} else {
					updates["status"] = models.UserStatusActive
				}
				if input.Card.IsUnlimitedPoints {
					updates["is_unlimited_points"] = true
					if input.User.Status == models.UserStatusExpired {
						updates["status"] = models.UserStatusActive
					}
				}
				beforeTime := input.User.BalanceTime
				beforePoints := input.User.BalancePoints
				afterTime := beforeTime + input.Card.TimeValue
				afterPoints := beforePoints + input.Card.PointsValue
				if err := tx.Model(&models.LicenseUser{}).
					Where("user_id = ? AND app_id = ?", input.User.UserID, input.User.AppID).
					Updates(updates).Error; err != nil {
					return err
				}
				if err := createCardRechargeBalanceLog(tx, input.App.UserID, input.User, input.Card, cardRechargeBalanceChange{
					BeforeTime:   beforeTime,
					BeforePoints: beforePoints,
					AfterTime:    afterTime,
					AfterPoints:  afterPoints,
				}); err != nil {
					return err
				}
				if err := tx.Where("user_id = ? AND app_id = ?", input.User.UserID, input.User.AppID).First(input.User).Error; err != nil {
					return err
				}
			}
		}

		updateFields := map[string]interface{}{
			"last_login_at": now,
			"last_login_ip": input.IP,
			"login_count":   gorm.Expr("login_count + 1"),
		}
		if input.DeviceID != "" && input.User.DeviceID != input.DeviceID && (!input.App.BindDevice || input.User.DeviceID == "") {
			updateFields["device_id"] = input.DeviceID
		}
		if err := tx.Model(&models.LicenseUser{}).
			Where("user_id = ? AND app_id = ?", input.User.UserID, input.User.AppID).
			Updates(updateFields).Error; err != nil {
			return err
		}
		return tx.Where("user_id = ? AND app_id = ?", input.User.UserID, input.User.AppID).First(input.User).Error
	}); err != nil {
		return err
	}

	if !input.IsCardUsedLogin {
		input.Card.Status = models.CardStatusBound
		input.Card.UsedBy = &input.User.UserID
		input.Card.UsedAt = &now
		invalidateClientQueryCardCache(input.Card.AppID, input.Card.Code)
	}
	refreshSessionAuthUserCache(s.db, input.User.AppID, input.User.UserID)
	invalidateClientQueryAccountCache(input.User.AppID, input.User.Username)
	return nil
}

func (s *ClientAuthService) validateCardForLogin(appID, code string) (*models.Card, *models.LicenseUser, error) {
	var card models.Card
	if err := s.db.Where("app_id = ? AND code = ?", appID, code).First(&card).Error; err != nil {
		return nil, nil, fmt.Errorf("卡密不存在")
	}

	if card.UsageType != models.CardUsageLogin {
		return nil, nil, fmt.Errorf("此卡密不支持登录")
	}

	switch card.Status {
	case models.CardStatusUnused:
	case models.CardStatusBound:
		if card.UsedBy != nil {
			var user models.LicenseUser
			if err := s.db.Where("user_id = ?", *card.UsedBy).First(&user).Error; err == nil {
				return &card, &user, nil
			}
		}
		return &card, nil, nil
	case models.CardStatusRecharged:
		return nil, nil, fmt.Errorf("充值卡不可用于登录")
	case models.CardStatusExpired:
		return nil, nil, fmt.Errorf("卡密已过期")
	case models.CardStatusDisabled:
		return nil, nil, fmt.Errorf("卡密已被禁用")
	default:
		return nil, nil, fmt.Errorf("卡密状态异常")
	}

	if card.ExpiresAt != nil && card.ExpiresAt.Before(time.Now()) {
		return nil, nil, fmt.Errorf("卡密已过期")
	}

	return &card, nil, nil
}

func (s *ClientAuthService) findOrCreateUserForCard(card *models.Card, deviceID string) (*models.LicenseUser, bool, error) {
	var user models.LicenseUser
	cardUsername, err := cardUsernameForCode(card.Code)
	if err != nil {
		return nil, false, err
	}
	err = s.db.Where("app_id = ? AND username = ?", card.AppID, cardUsername).First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		userID, err := kit.GenerateUserID()
		if err != nil {
			return nil, false, err
		}
		user = models.LicenseUser{
			UserID:            userID,
			AppID:             card.AppID,
			Username:          cardUsername,
			Status:            models.UserStatusActive,
			BalanceTime:       card.TimeValue,
			BalancePoints:     card.PointsValue,
			IsPermanent:       card.IsPermanent,
			IsUnlimitedPoints: card.IsUnlimitedPoints,
			DeviceID:          deviceID,
		}
		return &user, true, nil
	}
	if err != nil {
		return nil, false, err
	}

	return &user, false, nil
}

// CreateCardLoginSession 完成卡密登录的 session 并发控制和新 session 创建。
func (s *ClientAuthService) CreateCardLoginSession(input CreateCardLoginSessionInput) (*CreateCardLoginSessionResult, error) {
	if input.App == nil || input.User == nil {
		return nil, gorm.ErrInvalidData
	}
	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}

	var result *CreateCardLoginSessionResult
	var cleanupTokens []string
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		user := *input.User
		if err := s.lockLoginSessionUser(tx, input.App.AppID, user.UserID, &user); err != nil {
			return err
		}

		var err error
		cleanupTokens, err = s.controlLoginSessionsInTransaction(tx, input.App, &user, input.DeviceID)
		if err != nil {
			return err
		}

		sessionToken, err := generateAccountSessionToken()
		if err != nil {
			return err
		}
		sessionID, err := kit.GenerateSessionID()
		if err != nil {
			return err
		}
		session := &models.Session{
			SessionID:       sessionID,
			SessionToken:    sessionToken,
			UserID:          user.UserID,
			AppID:           input.App.AppID,
			Status:          models.SessionStatusOnline,
			LastHeartbeatAt: now,
			DeviceID:        input.DeviceID,
			DeviceInfo:      input.DeviceInfo,
			IP:              input.IP,
			UserAgent:       input.UserAgent,
		}
		if err := tx.Create(session).Error; err != nil {
			return err
		}
		result = &CreateCardLoginSessionResult{Session: session, SessionToken: sessionToken}
		return nil
	}); err != nil {
		return nil, err
	}

	deleteSessionTokenCaches(cleanupTokens)
	return result, nil
}

// CheckDeviceBlacklist 检查设备是否在黑名单中
func (s *ClientAuthService) CheckDeviceBlacklist(appID, deviceID string) (bool, error) {
	if deviceID == "" {
		return false, nil
	}

	var blacklist models.DeviceBlacklist
	err := s.db.Where("app_id = ? AND device_id = ? AND status = ?", appID, deviceID, models.BlacklistStatusActive).
		First(&blacklist).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, nil
		}
		kit.Logger.Error("检查设备黑名单失败",
			zap.String("app_id", appID),
			zap.String("device_id", deviceID),
			zap.Error(err))
		return false, err
	}

	if blacklist.BannedUntil != nil && time.Now().After(*blacklist.BannedUntil) {
		return false, nil
	}

	return true, nil
}

// CheckTrialLimit 检查试用限制
func (s *ClientAuthService) CheckTrialLimit(app *models.App, deviceID, ip string) (bool, error) {
	return checkTrialLimitWithDB(s.db, app, deviceID, ip)
}

func checkTrialLimitWithDB(db *gorm.DB, app *models.App, deviceID, ip string) (bool, error) {
	if app == nil {
		return false, gorm.ErrInvalidData
	}
	if !app.TrialLimitEnabled {
		return true, nil
	}

	if deviceID != "" {
		var deviceCount int64
		if err := db.Model(&models.TrialRecord{}).
			Where("app_id = ? AND device_id = ?", app.AppID, deviceID).
			Count(&deviceCount).Error; err != nil {
			return false, err
		}
		if deviceCount >= int64(app.TrialLimit) {
			return false, fmt.Errorf("该设备试用次数已达上限（%d次）", app.TrialLimit)
		}
	}

	if ip != "" {
		var ipCount int64
		if err := db.Model(&models.TrialRecord{}).
			Where("app_id = ? AND ip = ?", app.AppID, ip).
			Count(&ipCount).Error; err != nil {
			return false, err
		}
		if ipCount >= int64(app.TrialLimit) {
			return false, fmt.Errorf("该IP地址试用次数已达上限（%d次）", app.TrialLimit)
		}
	}

	return true, nil
}

// CreateTrialRecord 创建客户端试用记录。
func (s *ClientAuthService) CreateTrialRecord(input TrialRecordInput) error {
	trialRecord := models.TrialRecord{
		AppID:    input.AppID,
		DeviceID: input.DeviceID,
		IP:       input.IP,
		Username: input.Username,
		Email:    input.Email,
		Phone:    input.Phone,
	}

	return s.db.Create(&trialRecord).Error
}

// CreateTrialLoginSession 创建试用账号、session 和试用记录。
func (s *ClientAuthService) CreateTrialLoginSession(input CreateTrialLoginSessionInput) (*CreateTrialLoginSessionResult, error) {
	if input.App == nil {
		return nil, gorm.ErrInvalidData
	}
	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}

	username, err := s.generateTrialUsername(input.App.AppID)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrTrialUsernameGenerate, err)
	}

	user := &models.LicenseUser{
		AppID:         input.App.AppID,
		Username:      username,
		Status:        models.UserStatusActive,
		TrialUsed:     true,
		BalanceTime:   input.App.TrialTime,
		BalancePoints: input.App.TrialPoints,
	}
	if input.App.BindDevice && input.DeviceID != "" {
		user.DeviceID = input.DeviceID
		user.UnbindQuota = input.App.DefaultUnbindQuota
	}

	sessionToken, err := generateAccountSessionToken()
	if err != nil {
		return nil, err
	}
	session := &models.Session{
		AppID:           input.App.AppID,
		SessionToken:    sessionToken,
		DeviceID:        input.DeviceID,
		DeviceInfo:      input.DeviceInfo,
		IP:              input.IP,
		UserAgent:       input.UserAgent,
		LastHeartbeatAt: now,
		Status:          models.SessionStatusOnline,
	}

	if err := s.db.Transaction(func(tx *gorm.DB) error {
		if input.App.TrialLimitEnabled {
			var quotaApp models.App
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("app_id = ?", input.App.AppID).
				First(&quotaApp).Error; err != nil {
				return fmt.Errorf("lock trial quota app: %w", err)
			}
			allowed, err := checkTrialLimitWithDB(tx, &quotaApp, input.DeviceID, input.IP)
			if !allowed {
				if err != nil {
					return fmt.Errorf("%w: %v", ErrTrialLimitReached, err)
				}
				return ErrTrialLimitReached
			}
			if err != nil {
				return err
			}
		}

		if err := tx.Create(user).Error; err != nil {
			return fmt.Errorf("%w: %v", ErrTrialUserCreate, err)
		}

		session.UserID = user.UserID
		if err := tx.Create(session).Error; err != nil {
			return fmt.Errorf("%w: %v", ErrTrialSessionCreate, err)
		}

		if err := tx.Model(user).Updates(map[string]interface{}{
			"login_count":   gorm.Expr("login_count + 1"),
			"last_login_at": now,
			"last_login_ip": input.IP,
		}).Error; err != nil {
			return fmt.Errorf("%w: %v", ErrTrialLoginMetadataUpdate, err)
		}

		if err := tx.Create(&models.TrialRecord{
			AppID:    input.App.AppID,
			DeviceID: input.DeviceID,
			IP:       input.IP,
			Username: user.Username,
		}).Error; err != nil {
			return fmt.Errorf("%w: %v", ErrTrialRecordCreate, err)
		}

		return nil
	}); err != nil {
		return &CreateTrialLoginSessionResult{
			User:         user,
			Session:      session,
			SessionToken: sessionToken,
			Username:     username,
		}, err
	}

	user.LoginCount = 1
	user.LastLoginAt = &now
	user.LastLoginIP = input.IP

	return &CreateTrialLoginSessionResult{
		User:         user,
		Session:      session,
		SessionToken: sessionToken,
		Username:     username,
	}, nil
}

func (s *ClientAuthService) generateTrialUsername(appID string) (string, error) {
	for i := 0; i < 5; i++ {
		b := make([]byte, 6)
		if _, err := rand.Read(b); err != nil {
			return "", err
		}

		username := "trial_" + hex.EncodeToString(b)
		var count int64
		if err := s.db.Model(&models.LicenseUser{}).
			Where("app_id = ? AND username = ?", appID, username).
			Count(&count).Error; err != nil {
			return "", err
		}
		if count == 0 {
			return username, nil
		}
	}

	return "", fmt.Errorf("generate unique trial username failed")
}

// CreateRegisterLog 创建客户端注册日志。
func (s *ClientAuthService) CreateRegisterLog(input RegisterLogInput) error {
	registerLog := models.RegisterLog{
		AppID:         input.AppID,
		UserID:        input.UserID,
		Username:      input.Username,
		Email:         input.Email,
		Phone:         input.Phone,
		DeviceID:      input.DeviceID,
		IP:            input.IP,
		UserAgent:     input.UserAgent,
		DeviceInfo:    input.DeviceInfo,
		ClientIP:      input.ClientIP,
		ClientVersion: input.ClientVersion,
		Status:        input.Status,
		ErrorMsg:      input.ErrorMsg,
	}

	return s.db.Create(&registerLog).Error
}

// CountSuccessfulRegistrationsByIP counts successful registrations since the
// supplied boundary for one application and client IP.
func (s *ClientAuthService) CountSuccessfulRegistrationsByIP(appID, ip string, since time.Time) (int64, error) {
	var count int64
	err := s.db.Model(&models.RegisterLog{}).
		Where("app_id = ? AND ip = ? AND status = ? AND created_at >= ?", appID, ip, "success", since).
		Count(&count).Error
	return count, err
}

// CreateLoginLog 创建客户端登录日志。
func (s *ClientAuthService) CreateLoginLog(input LoginLogInput) error {
	queued, err := enqueueClientLoginLogTask(input)
	if queued && err == nil {
		return nil
	}
	if err != nil {
		kit.Logger.Warn("客户端登录日志入队失败，回退同步写入",
			zap.String("app_id", input.AppID),
			zap.String("user_id", input.UserID),
			zap.Error(err))
	}
	return s.createLoginLogWithSQLiteWriteAdmission(input)
}

// CreateLoginLogWithSQLiteWriteAdmissionHeld writes a login audit entry while
// the caller owns the shared SQLite permit for the enclosing mutation.
func (s *ClientAuthService) CreateLoginLogWithSQLiteWriteAdmissionHeld(input LoginLogInput) error {
	if !kit.SQLiteWriteAdmissionHeld() {
		return ErrSQLiteWriteAdmissionNotHeld
	}
	return s.persistLoginLog(input)
}

func (s *ClientAuthService) createLoginLogWithSQLiteWriteAdmission(input LoginLogInput) error {
	release, acquired := kit.TryAcquireSQLiteWriteAdmissionFor(kit.SQLiteWriteAdmissionOperationClientLoginAudit)
	if !acquired {
		return ErrSQLiteWriteAdmissionBusy
	}
	defer release()
	return s.persistLoginLog(input)
}

func (s *ClientAuthService) persistLoginLog(input LoginLogInput) error {
	loginLog := models.LoginLog{
		AppID:         input.AppID,
		UserID:        input.UserID,
		Username:      input.Username,
		DeviceID:      input.DeviceID,
		IP:            input.IP,
		UserAgent:     input.UserAgent,
		DeviceInfo:    input.DeviceInfo,
		ClientIP:      input.ClientIP,
		ClientVersion: input.ClientVersion,
		LoginMethod:   input.LoginMethod,
		Status:        input.Status,
		ErrorMsg:      input.ErrorMsg,
	}

	startedAt := time.Now()
	err := s.db.Create(&loginLog).Error
	kit.RecordSQLiteWriteAdmissionTransaction(kit.SQLiteWriteAdmissionOperationClientLoginAudit, time.Since(startedAt))
	return err
}

// RegisterClientLoginLogQueueHandler registers the client login-log queue handler.
func RegisterClientLoginLogQueueHandler() {
	queue.RegisterHandler(ClientLoginLogTaskType, handleClientLoginLogTask)
}

func handleClientLoginLogTask(task queue.Task) error {
	var input LoginLogInput
	if err := json.Unmarshal(task.Payload, &input); err != nil {
		return err
	}
	return NewClientAuthService(selectServiceDB()).createLoginLogWithSQLiteWriteAdmission(input)
}

// CreateAuthQueryLog 创建客户端授权查询日志。
func (s *ClientAuthService) CreateAuthQueryLog(input AuthQueryLogInput) error {
	target := input.Target
	if input.QueryType == "card" {
		target = kit.MaskCardCredential(target)
	}

	queryLog := models.AuthQueryLog{
		AppID:         input.AppID,
		QueryType:     input.QueryType,
		Target:        target,
		DeviceID:      input.DeviceID,
		DeviceInfo:    input.DeviceInfo,
		IP:            input.IP,
		UserAgent:     input.UserAgent,
		ClientVersion: input.ClientVersion,
		Status:        input.Status,
		ErrorMsg:      input.ErrorMsg,
		UserID:        input.UserID,
		Username:      input.Username,
		BalanceTime:   input.BalanceTime,
		BalancePoints: input.BalancePoints,
	}

	return s.db.Create(&queryLog).Error
}

// FindQueryAccount 查询客户端授权查询使用的账号。
func (s *ClientAuthService) FindQueryAccount(appID, username string) (*models.LicenseUser, error) {
	var user models.LicenseUser
	if err := s.db.Where("app_id = ? AND username = ?", appID, username).First(&user).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

// TouchAccountQueryAt 更新账号最后查询时间。
func (s *ClientAuthService) TouchAccountQueryAt(user *models.LicenseUser, now time.Time) error {
	if user == nil {
		return gorm.ErrInvalidData
	}
	if now.IsZero() {
		now = time.Now()
	}
	return s.db.Model(user).Update("last_query_at", now).Error
}

// FindQueryCard 查询客户端授权查询使用的卡密。
func (s *ClientAuthService) FindQueryCard(appID, code string) (*models.Card, error) {
	var card models.Card
	if err := s.db.Where("app_id = ? AND code = ?", appID, code).First(&card).Error; err != nil {
		return nil, err
	}
	return &card, nil
}

// TouchCardQueryAt 更新卡密最后查询时间。
func (s *ClientAuthService) TouchCardQueryAt(card *models.Card, now time.Time) error {
	if card == nil {
		return gorm.ErrInvalidData
	}
	if now.IsZero() {
		now = time.Now()
	}
	return s.db.Model(card).Update("last_query_at", now).Error
}

// UnbindDeviceInternal 提交客户端设备转绑，包含设备、次数、配额和扣费更新。
func (s *ClientAuthService) UnbindDeviceInternal(input DeviceUnbindInput) error {
	if input.User == nil {
		return gorm.ErrInvalidData
	}
	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}

	var sessionTokens []string
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		var err error
		sessionTokens, err = applyDeviceUnbindInTransaction(tx, input, now)
		return err
	}); err != nil {
		return err
	}
	deleteSessionTokenCaches(sessionTokens)
	invalidateSessionAuthUserCache(input.User.AppID, input.User.UserID)
	return nil
}

func applyDeviceUnbindInTransaction(tx *gorm.DB, input DeviceUnbindInput, now time.Time) ([]string, error) {
	if tx == nil || input.User == nil {
		return nil, gorm.ErrInvalidData
	}

	input.User.DeviceID = input.NewDeviceID
	input.User.UnbindCountToday++
	input.User.LastUnbindAt = &now

	if input.User.UnbindQuota > 0 {
		input.User.UnbindQuota--
	} else if input.App != nil {
		if input.App.UnbindCostTime > 0 {
			if input.User.BalanceTime < input.App.UnbindCostTime {
				return nil, fmt.Errorf("时长不足，需要 %d 分钟", input.App.UnbindCostTime)
			}
			input.User.BalanceTime -= input.App.UnbindCostTime
		}
		if input.App.UnbindCost > 0 && !input.User.IsUnlimitedPoints {
			if input.User.BalancePoints < input.App.UnbindCost {
				return nil, fmt.Errorf("点数不足，需要 %d 点", input.App.UnbindCost)
			}
			input.User.BalancePoints -= input.App.UnbindCost
		}
	}

	if err := tx.Model(&models.LicenseUser{}).
		Where("user_id = ? AND app_id = ?", input.User.UserID, input.User.AppID).
		Updates(map[string]interface{}{
			"device_id":          input.User.DeviceID,
			"unbind_count_today": input.User.UnbindCountToday,
			"last_unbind_at":     input.User.LastUnbindAt,
			"unbind_quota":       input.User.UnbindQuota,
			"balance_time":       input.User.BalanceTime,
			"balance_points":     input.User.BalancePoints,
		}).Error; err != nil {
		return nil, err
	}

	var sessionTokens []string
	if err := tx.Model(&models.Session{}).
		Where("app_id = ? AND user_id = ? AND status = ?", input.User.AppID, input.User.UserID, models.SessionStatusOnline).
		Pluck("session_token", &sessionTokens).Error; err != nil {
		return nil, err
	}
	if err := tx.Model(&models.Session{}).
		Where("app_id = ? AND user_id = ? AND status = ?", input.User.AppID, input.User.UserID, models.SessionStatusOnline).
		Update("status", models.SessionStatusOffline).Error; err != nil {
		return nil, err
	}
	return sessionTokens, nil
}

// CheckDeviceUnbindLimit 检查客户端设备转绑当日次数限制。
func (s *ClientAuthService) CheckDeviceUnbindLimit(input DeviceUnbindLimitInput) (bool, error) {
	return checkDeviceUnbindLimit(s.db, input)
}

func checkDeviceUnbindLimit(db *gorm.DB, input DeviceUnbindLimitInput) (bool, error) {
	if db == nil || input.App == nil {
		return false, gorm.ErrInvalidData
	}
	if input.App.MaxUnbindsDaily <= 0 {
		return true, nil
	}
	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}

	todayStart := biztime.GetBizDayStart(now)
	var count int64
	if err := db.Model(&models.UnbindLog{}).
		Where("license_user_id = ? AND created_at >= ?", input.UserID, todayStart).
		Count(&count).Error; err != nil {
		return false, err
	}
	if count >= int64(input.App.MaxUnbindsDaily) {
		return false, deviceUnbindLimitReachedError{maxDaily: input.App.MaxUnbindsDaily}
	}

	return true, nil
}

// isUserExpired 检查用户是否过期
func (s *ClientAuthService) isUserExpired(user *models.LicenseUser, app *models.App) bool {
	if user.Status == models.UserStatusExpired &&
		(app.BillingMode != "points" || !user.IsUnlimitedPoints) &&
		(app.BillingMode == "points" || !user.IsPermanent) {
		return true
	}

	switch app.BillingMode {
	case "points":
		return !user.IsUnlimitedPoints && user.BalancePoints <= 0
	default:
		return !user.IsPermanent && user.BalanceTime <= 0
	}
}

// FinalizeAccountLogin 完成账密登录成功后的 DB 写入：首次设备绑定、会话控制、创建 session 和登录元数据更新。
func (s *ClientAuthService) FinalizeAccountLogin(input AccountLoginFinalizeInput) (*AccountLoginFinalizeResult, error) {
	if input.App == nil || input.User == nil {
		return nil, gorm.ErrInvalidData
	}
	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}

	releaseAdmission, acquired := kit.TryAcquireSQLiteWriteAdmissionFor(kit.SQLiteWriteAdmissionOperationClientAccountFinalize)
	if !acquired {
		return nil, ErrSQLiteWriteAdmissionBusy
	}
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(releaseAdmission) }
	defer release()

	var result *AccountLoginFinalizeResult
	var committedUser models.LicenseUser
	var cleanupTokens []string
	shouldInvalidateSessionAuthUserCache := false
	transactionStartedAt := time.Now()
	transactionErr := s.db.Transaction(func(tx *gorm.DB) error {
		tx = tx.Session(&gorm.Session{SkipDefaultTransaction: true})
		user := *input.User
		if err := s.lockLoginSessionUser(tx, input.App.AppID, user.UserID, &user); err != nil {
			return err
		}
		if user.Status == models.UserStatusBanned {
			return ErrAccountLoginFinalizeUserBanned
		}
		if user.LockedUntil != nil && user.LockedUntil.After(now) {
			return ErrAccountLoginFinalizeUserLocked
		}
		if s.isUserExpired(&user, input.App) && !input.App.AllowExpiredLogin {
			return ErrAccountLoginFinalizeUserExpired
		}
		if input.Challenge != nil {
			challenge := *input.Challenge
			if challenge.AppID != input.App.AppID || challenge.CodeType != "login" {
				return ErrVerificationCodeInvalid
			}
			if err := consumeVerificationCodeInTransaction(tx, challenge, now); err != nil {
				return err
			}
		}

		shouldAutoRebind := input.App.BindDevice && user.DeviceID != "" && input.DeviceID != "" && user.DeviceID != input.DeviceID
		if shouldAutoRebind {
			allowed, err := checkDeviceUnbindLimit(tx, DeviceUnbindLimitInput{
				App:    input.App,
				UserID: user.UserID,
				Now:    now,
			})
			if err != nil {
				if errors.Is(err, errDeviceUnbindLimitReached) {
					return ErrAccountLoginFinalizeDeviceRebindLimit
				}
				return err
			}
			if !allowed {
				return ErrAccountLoginFinalizeDeviceRebindLimit
			}
			rebindTokens, err := applyDeviceUnbindInTransaction(tx, DeviceUnbindInput{
				App:         input.App,
				User:        &user,
				NewDeviceID: input.DeviceID,
				UnbindType:  "auto",
			}, now)
			if err != nil {
				return err
			}
			cleanupTokens = append(cleanupTokens, rebindTokens...)
			shouldInvalidateSessionAuthUserCache = true
		} else if input.App.BindDevice && user.DeviceID == "" && input.DeviceID != "" {
			if err := tx.Model(&models.LicenseUser{}).
				Where("user_id = ? AND app_id = ?", user.UserID, user.AppID).
				Update("device_id", input.DeviceID).Error; err != nil {
				return err
			}
			user.DeviceID = input.DeviceID
		}

		session, err := s.findReusableAccountLoginSession(tx, input.App, &user, input.DeviceID, now)
		if err != nil {
			return err
		}
		if session != nil {
			session.LastHeartbeatAt = now
			session.IP = input.IP
			session.UserAgent = input.UserAgent
			session.DeviceInfo = input.DeviceInfo
			if err := s.persistAccountLoginStats(tx, input.App.AppID, &user, input.IP, now); err != nil {
				return err
			}
			committedUser = user
			result = &AccountLoginFinalizeResult{Session: session, SessionToken: session.SessionToken}
			return nil
		}

		sessionCleanupTokens, err := s.controlLoginSessionsInTransaction(tx, input.App, &user, input.DeviceID)
		if err != nil {
			return err
		}
		cleanupTokens = append(cleanupTokens, sessionCleanupTokens...)

		sessionToken, err := generateAccountSessionToken()
		if err != nil {
			return err
		}
		session = &models.Session{
			AppID:           input.App.AppID,
			UserID:          user.UserID,
			SessionToken:    sessionToken,
			DeviceID:        input.DeviceID,
			DeviceInfo:      input.DeviceInfo,
			IP:              input.IP,
			UserAgent:       input.UserAgent,
			LastHeartbeatAt: now,
			Status:          models.SessionStatusOnline,
		}
		if err := tx.Create(session).Error; err != nil {
			return err
		}
		if err := s.persistAccountLoginStats(tx, input.App.AppID, &user, input.IP, now); err != nil {
			return err
		}

		committedUser = user
		result = &AccountLoginFinalizeResult{Session: session, SessionToken: sessionToken}
		return nil
	})
	kit.RecordSQLiteWriteAdmissionTransaction(kit.SQLiteWriteAdmissionOperationClientAccountFinalize, time.Since(transactionStartedAt))
	if transactionErr != nil {
		return nil, transactionErr
	}
	release()

	*input.User = committedUser
	deleteSessionTokenCaches(cleanupTokens)
	if shouldInvalidateSessionAuthUserCache {
		invalidateSessionAuthUserCache(input.App.AppID, input.User.UserID)
	}
	if err := core.UpdateSessionCache(result.Session); err != nil {
		kit.Logger.Warn("更新账密登录会话缓存失败",
			zap.String("app_id", input.App.AppID),
			zap.Error(err),
		)
	}
	return result, nil
}

func (s *ClientAuthService) findReusableAccountLoginSession(db *gorm.DB, app *models.App, user *models.LicenseUser, deviceID string, now time.Time) (*models.Session, error) {
	if app == nil || user == nil || deviceID == "" {
		return nil, nil
	}
	cutoff := sessionOnlineCutoff(app.HeartbeatInterval, now)
	var session models.Session
	err := db.
		Select("session_id, created_at, app_id, user_id, session_token, device_id, device_info, ip, last_heartbeat_at, last_settled_at, status").
		Where("app_id = ? AND user_id = ? AND device_id = ? AND status = ? AND last_heartbeat_at > ?",
			app.AppID, user.UserID, deviceID, models.SessionStatusOnline, cutoff).
		Order("last_heartbeat_at DESC").
		First(&session).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &session, nil
}

func (s *ClientAuthService) lockLoginSessionUser(tx *gorm.DB, appID, userID string, user *models.LicenseUser) error {
	if tx == nil || user == nil || appID == "" || userID == "" {
		return gorm.ErrInvalidData
	}
	if tx.Name() == "sqlite" {
		// SQLite has no row-level FOR UPDATE; the existing write-admission gate serializes production login mutations.
		return tx.Raw("SELECT "+accountLoginFinalizeStateSelectColumns+" FROM license_users WHERE user_id = ? AND app_id = ? AND deleted_at IS NULL LIMIT 1", userID, appID).
			Row().Scan(
			&user.Status,
			&user.LockedUntil,
			&user.DeviceID,
			&user.UnbindQuota,
			&user.UnbindCountToday,
			&user.LastUnbindAt,
			&user.AdminUnbindCount,
			&user.BalanceTime,
			&user.BalancePoints,
			&user.IsPermanent,
			&user.IsUnlimitedPoints,
			&user.LoginCount,
			&user.LoginFailCount,
			&user.LastLoginAt,
			&user.LastLoginIP,
		)
	}

	return tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Select(accountLoginFinalizeStateSelectColumns).
		Where("user_id = ? AND app_id = ? AND deleted_at IS NULL", userID, appID).
		First(user).Error
}

func (s *ClientAuthService) persistAccountLoginStats(db *gorm.DB, appID string, user *models.LicenseUser, ip string, now time.Time) error {
	if shouldPersistAccountLoginStats(user, ip, now) {
		nextLoginCount := user.LoginCount + 1
		if err := db.Model(&models.LicenseUser{}).
			Where("user_id = ? AND app_id = ?", user.UserID, user.AppID).
			Updates(map[string]interface{}{
				"login_count":      nextLoginCount,
				"login_fail_count": 0,
				"last_login_at":    now,
				"last_login_ip":    ip,
			}).Error; err != nil {
			return fmt.Errorf("persist account login stats for app %s: %w", appID, err)
		}
		user.LoginCount = nextLoginCount
		user.LoginFailCount = 0
		user.LastLoginAt = &now
		user.LastLoginIP = ip
	}
	return nil
}

func shouldPersistAccountLoginStats(user *models.LicenseUser, ip string, now time.Time) bool {
	if user == nil || user.LastLoginAt == nil || user.LastLoginAt.IsZero() {
		return true
	}
	if user.LoginFailCount > 0 {
		return true
	}
	if user.LastLoginIP != ip {
		return true
	}
	elapsed := now.Sub(*user.LastLoginAt)
	if elapsed < 0 {
		return true
	}
	return elapsed >= AccountLoginStatsPersistInterval
}

func (s *ClientAuthService) controlLoginSessions(app *models.App, user *models.LicenseUser, deviceID string) {
	if !app.AllowMultiInstance && deviceID != "" {
		targets, err := s.collectLoginSessionCleanupTargets(
			s.db.Model(&models.Session{}).Where("app_id = ? AND user_id = ? AND device_id = ? AND status = ?",
				app.AppID, user.UserID, deviceID, models.SessionStatusOnline))
		if err == nil {
			s.markLoginSessionTargetsOffline(targets)
		}
	}

	if app.AllowMultiInstance && app.MaxInstances > 0 {
		var currentOnlineCount int64
		s.db.Model(&models.Session{}).
			Where("app_id = ? AND user_id = ? AND status = ?", app.AppID, user.UserID, models.SessionStatusOnline).
			Count(&currentOnlineCount)

		sessionsToKick := int(currentOnlineCount) - (app.MaxInstances - 1)
		if sessionsToKick > 0 {
			targets, err := s.collectLoginSessionCleanupTargets(s.db.Model(&models.Session{}).
				Where("app_id = ? AND user_id = ? AND status = ?", app.AppID, user.UserID, models.SessionStatusOnline).
				Order("last_heartbeat_at ASC").
				Limit(sessionsToKick))
			if err == nil {
				s.markLoginSessionTargetsOffline(targets)
			}
		}
	}

	if app.AllowMultiDevice && app.MaxDevices > 0 && deviceID != "" {
		var currentDeviceCount int64
		s.db.Model(&models.Session{}).
			Where("app_id = ? AND user_id = ? AND status = ? AND device_id != ?",
				app.AppID, user.UserID, models.SessionStatusOnline, deviceID).
			Distinct("device_id").
			Count(&currentDeviceCount)

		if int(currentDeviceCount) >= app.MaxDevices {
			var oldestDeviceIDs []string
			s.db.Model(&models.Session{}).
				Where("app_id = ? AND user_id = ? AND status = ? AND device_id != ?",
					app.AppID, user.UserID, models.SessionStatusOnline, deviceID).
				Order("last_heartbeat_at ASC").
				Limit(1).
				Pluck("device_id", &oldestDeviceIDs)

			if len(oldestDeviceIDs) > 0 && oldestDeviceIDs[0] != "" {
				targets, err := s.collectLoginSessionCleanupTargets(
					s.db.Model(&models.Session{}).Where("app_id = ? AND user_id = ? AND device_id = ? AND status = ?",
						app.AppID, user.UserID, oldestDeviceIDs[0], models.SessionStatusOnline))
				if err == nil {
					s.markLoginSessionTargetsOffline(targets)
				}
			}
		}
	}

	if !app.AllowMultiInstance && !app.AllowMultiDevice {
		targets, err := s.collectLoginSessionCleanupTargets(
			s.db.Model(&models.Session{}).Where("app_id = ? AND user_id = ? AND status = ?",
				app.AppID, user.UserID, models.SessionStatusOnline))
		if err == nil {
			s.markLoginSessionTargetsOffline(targets)
		}
	}
}

func (s *ClientAuthService) controlLoginSessionsInTransaction(tx *gorm.DB, app *models.App, user *models.LicenseUser, deviceID string) ([]string, error) {
	if tx == nil || app == nil || user == nil {
		return nil, gorm.ErrInvalidData
	}

	cleanupTokens := make([]string, 0)
	markTargetsOffline := func(targets []loginSessionCleanupTarget) error {
		tokens, err := markLoginSessionTargetsOfflineInTransaction(tx, targets)
		if err != nil {
			return err
		}
		cleanupTokens = append(cleanupTokens, tokens...)
		return nil
	}

	if !app.AllowMultiInstance && deviceID != "" {
		targets, err := s.collectLoginSessionCleanupTargets(
			tx.Model(&models.Session{}).Where("app_id = ? AND user_id = ? AND device_id = ? AND status = ?",
				app.AppID, user.UserID, deviceID, models.SessionStatusOnline))
		if err != nil {
			return nil, err
		}
		if err := markTargetsOffline(targets); err != nil {
			return nil, err
		}
	}

	if app.AllowMultiInstance && app.MaxInstances > 0 {
		var currentOnlineCount int64
		if err := tx.Model(&models.Session{}).
			Where("app_id = ? AND user_id = ? AND status = ?", app.AppID, user.UserID, models.SessionStatusOnline).
			Count(&currentOnlineCount).Error; err != nil {
			return nil, err
		}

		sessionsToKick := int(currentOnlineCount) - (app.MaxInstances - 1)
		if sessionsToKick > 0 {
			targets, err := s.collectLoginSessionCleanupTargets(tx.Model(&models.Session{}).
				Where("app_id = ? AND user_id = ? AND status = ?", app.AppID, user.UserID, models.SessionStatusOnline).
				Order("last_heartbeat_at ASC").
				Limit(sessionsToKick))
			if err != nil {
				return nil, err
			}
			if err := markTargetsOffline(targets); err != nil {
				return nil, err
			}
		}
	}

	if app.AllowMultiDevice && app.MaxDevices > 0 && deviceID != "" {
		var currentDeviceCount int64
		if err := tx.Model(&models.Session{}).
			Where("app_id = ? AND user_id = ? AND status = ? AND device_id != ?",
				app.AppID, user.UserID, models.SessionStatusOnline, deviceID).
			Distinct("device_id").
			Count(&currentDeviceCount).Error; err != nil {
			return nil, err
		}

		if int(currentDeviceCount) >= app.MaxDevices {
			var oldestDeviceIDs []string
			if err := tx.Model(&models.Session{}).
				Where("app_id = ? AND user_id = ? AND status = ? AND device_id != ?",
					app.AppID, user.UserID, models.SessionStatusOnline, deviceID).
				Order("last_heartbeat_at ASC").
				Limit(1).
				Pluck("device_id", &oldestDeviceIDs).Error; err != nil {
				return nil, err
			}

			if len(oldestDeviceIDs) > 0 && oldestDeviceIDs[0] != "" {
				targets, err := s.collectLoginSessionCleanupTargets(
					tx.Model(&models.Session{}).Where("app_id = ? AND user_id = ? AND device_id = ? AND status = ?",
						app.AppID, user.UserID, oldestDeviceIDs[0], models.SessionStatusOnline))
				if err != nil {
					return nil, err
				}
				if err := markTargetsOffline(targets); err != nil {
					return nil, err
				}
			}
		}
	}

	if !app.AllowMultiInstance && !app.AllowMultiDevice {
		targets, err := s.collectLoginSessionCleanupTargets(
			tx.Model(&models.Session{}).Where("app_id = ? AND user_id = ? AND status = ?",
				app.AppID, user.UserID, models.SessionStatusOnline))
		if err != nil {
			return nil, err
		}
		if err := markTargetsOffline(targets); err != nil {
			return nil, err
		}
	}

	return cleanupTokens, nil
}

func (s *ClientAuthService) collectLoginSessionCleanupTargets(query *gorm.DB) ([]loginSessionCleanupTarget, error) {
	var targets []loginSessionCleanupTarget
	if err := query.Select("session_id, session_token").Scan(&targets).Error; err != nil {
		return nil, err
	}
	return targets, nil
}

func (s *ClientAuthService) markLoginSessionTargetsOffline(targets []loginSessionCleanupTarget) {
	if len(targets) == 0 {
		return
	}
	sessionIDs := make([]string, 0, len(targets))
	sessionTokens := make([]string, 0, len(targets))
	for _, target := range targets {
		if target.SessionID != "" {
			sessionIDs = append(sessionIDs, target.SessionID)
		}
		if target.SessionToken != "" {
			sessionTokens = append(sessionTokens, target.SessionToken)
		}
	}
	if len(sessionIDs) == 0 {
		return
	}
	if err := s.db.Model(&models.Session{}).Where("session_id IN ?", sessionIDs).Update("status", models.SessionStatusOffline).Error; err != nil {
		return
	}
	deleteSessionTokenCaches(sessionTokens)
}

func markLoginSessionTargetsOfflineInTransaction(tx *gorm.DB, targets []loginSessionCleanupTarget) ([]string, error) {
	if len(targets) == 0 {
		return nil, nil
	}
	sessionIDs := make([]string, 0, len(targets))
	sessionTokens := make([]string, 0, len(targets))
	for _, target := range targets {
		if target.SessionID != "" {
			sessionIDs = append(sessionIDs, target.SessionID)
		}
		if target.SessionToken != "" {
			sessionTokens = append(sessionTokens, target.SessionToken)
		}
	}
	if len(sessionIDs) == 0 {
		return sessionTokens, nil
	}
	if err := tx.Model(&models.Session{}).Where("session_id IN ?", sessionIDs).Update("status", models.SessionStatusOffline).Error; err != nil {
		return nil, err
	}
	return sessionTokens, nil
}

func generateAccountSessionToken() (string, error) {
	bytes := make([]byte, 32)
	// 必须检查 rand.Read 错误：失败时 buffer 全 0 → 可预测 token
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes), nil
}
