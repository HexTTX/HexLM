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
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit/queue"

	"github.com/google/uuid"
	"gorm.io/gorm"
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
	// ErrClientAuthUnbindDeviceNotBound indicates an administrative unbind was requested without a current device.
	ErrClientAuthUnbindDeviceNotBound = errors.New("client auth unbind requested without a bound device")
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
