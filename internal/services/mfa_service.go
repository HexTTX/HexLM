package services

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	mfaTOTPIssuer          = "HexLM"
	mfaTOTPSetupTTL        = 10 * time.Minute
	mfaLoginChallengeTTL   = 5 * time.Minute
	mfaPasskeyChallengeTTL = 5 * time.Minute
	mfaMaxLoginAttempts    = 5
	mfaMaxPasskeysPerUser  = 10

	mfaCachePrefixTOTPSetup    = "mfa:totp_setup:"
	mfaCachePrefixLogin        = "mfa:login:"
	mfaCounterPrefixLogin      = "mfa:login_attempts:"
	mfaCachePrefixPasskeyReg   = "mfa:passkey_reg:"
	mfaCachePrefixPasskeyLogin = "mfa:passkey_login:"
)

// mfaChallengeMu serializes local fallback cache consumption when GlobalCacheManager is not configured.
var mfaChallengeMu sync.Mutex

// MFAPrincipal uniquely identifies a console account across admin/org-admin users and agents.
type MFAPrincipal struct {
	Type        string
	ID          string
	Username    string
	DisplayName string
}

func (p MFAPrincipal) cacheKey() string {
	return p.Type + ":" + p.ID
}

// MFAPasskeyDTO represents a registered passkey returned to the profile UI.
type MFAPasskeyDTO struct {
	ID             string     `json:"id"`
	Name           string     `json:"name"`
	Transports     []string   `json:"transports"`
	BackupEligible bool       `json:"backup_eligible"`
	BackupState    bool       `json:"backup_state"`
	LastUsedAt     *time.Time `json:"last_used_at,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
}

// MFASecurityStatusDTO summarizes TOTP and passkey enrollment for the profile UI.
type MFASecurityStatusDTO struct {
	TOTPEnabled            bool            `json:"totp_enabled"`
	TOTPEnabledAt          *time.Time      `json:"totp_enabled_at,omitempty"`
	TOTPLastUsedAt         *time.Time      `json:"totp_last_used_at,omitempty"`
	RecoveryCodesRemaining int             `json:"recovery_codes_remaining"`
	Passkeys               []MFAPasskeyDTO `json:"passkeys"`
}

// MFATOTPSetupDTO holds the secret and otpauth URI generated when starting TOTP enrollment.
type MFATOTPSetupDTO struct {
	Secret      string `json:"secret"`
	OTPAuthURI  string `json:"otpauth_uri"`
	Issuer      string `json:"issuer"`
	AccountName string `json:"account_name"`
}

// MFAPasskeyRegistrationPayload is sent by the browser after navigator.credentials.create.
type MFAPasskeyRegistrationPayload struct {
	ChallengeID       string   `json:"challenge_id"`
	Name              string   `json:"name"`
	ClientDataJSON    string   `json:"client_data_json"`
	AttestationObject string   `json:"attestation_object"`
	Transports        []string `json:"transports"`
}

// MFAPasskeyAssertionPayload is sent by the browser after navigator.credentials.get.
type MFAPasskeyAssertionPayload struct {
	ChallengeID       string `json:"challenge_id"`
	CredentialID      string `json:"credential_id"`
	ClientDataJSON    string `json:"client_data_json"`
	AuthenticatorData string `json:"authenticator_data"`
	Signature         string `json:"signature"`
}

// MFAServiceError carries an HTTP status code and user-facing Chinese error message.
type MFAServiceError struct {
	Code    int
	Message string
}

func (e *MFAServiceError) Error() string {
	return e.Message
}

type storedRecoveryCode struct {
	Hash   string     `json:"hash"`
	UsedAt *time.Time `json:"used_at,omitempty"`
}

type cachedTOTPSetup struct {
	Secret string `json:"secret"`
}

type cachedMFALoginChallenge struct {
	PrincipalType       string `json:"principal_type"`
	PrincipalID         string `json:"principal_id"`
	Username            string `json:"username"`
	Email               string `json:"email"`
	Role                string `json:"role"`
	IsAgent             bool   `json:"is_agent"`
	ForcePasswordChange bool   `json:"force_password_change"`
	ExpiresAtUnix       int64  `json:"expires_at_unix"`
}

type cachedPasskeyRegChallenge struct {
	PrincipalType string `json:"principal_type"`
	PrincipalID   string `json:"principal_id"`
	Challenge     string `json:"challenge"`
	RPID          string `json:"rp_id"`
	ExpiresAtUnix int64  `json:"expires_at_unix"`
}

type cachedPasskeyLoginChallenge struct {
	Challenge     string `json:"challenge"`
	RPID          string `json:"rp_id"`
	ExpiresAtUnix int64  `json:"expires_at_unix"`
}

func consumeMFAChallenge[T any](cacheKey string, dest *T) (bool, error) {
	if cache := kit.GlobalCacheManager(); cache != nil {
		ctx := context.Background()
		if err := cache.Get(ctx, cacheKey, dest); err != nil {
			return false, err
		}
		return cache.CompareAndDelete(ctx, cacheKey, *dest)
	}
	mfaChallengeMu.Lock()
	defer mfaChallengeMu.Unlock()
	if err := core.CacheGet(cacheKey, dest); err != nil {
		return false, err
	}
	_ = core.CacheDelete(cacheKey)
	return true, nil
}

func consumeExpectedMFAChallenge[T any](cacheKey string, expected T) (bool, error) {
	if cache := kit.GlobalCacheManager(); cache != nil {
		return cache.CompareAndDelete(context.Background(), cacheKey, expected)
	}
	mfaChallengeMu.Lock()
	defer mfaChallengeMu.Unlock()
	var current T
	if err := core.CacheGet(cacheKey, &current); err != nil {
		return false, err
	}
	_ = core.CacheDelete(cacheKey)
	return true, nil
}

// MFAService manages console TOTP, one-time recovery codes, and WebAuthn passkeys.
type MFAService struct {
	db  *gorm.DB
	now func() time.Time
}

// NewMFAService constructs an MFAService backed by db (or the default global DB when nil).
func NewMFAService(db ...*gorm.DB) *MFAService {
	return &MFAService{
		db:  selectServiceDB(db...),
		now: time.Now,
	}
}

func randomURLSafeToken(byteLen int) (string, error) {
	buf := make([]byte, byteLen)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func (s *MFAService) hasMFATables() bool {
	if s.db == nil {
		return false
	}
	return s.db.Migrator().HasTable(&models.ConsoleTOTPCredential{}) && s.db.Migrator().HasTable(&models.ConsolePasskey{})
}

// IsTOTPEnabled reports whether the given console principal has active TOTP 2FA.
func (s *MFAService) IsTOTPEnabled(principal MFAPrincipal) bool {
	if s.db == nil || !s.db.Migrator().HasTable(&models.ConsoleTOTPCredential{}) {
		return false
	}
	var count int64
	if err := s.db.Model(&models.ConsoleTOTPCredential{}).
		Where("principal_type = ? AND principal_id = ? AND enabled = ?", principal.Type, principal.ID, true).
		Count(&count).Error; err != nil {
		return false
	}
	return count > 0
}

// HasAnyEnabledPasskey reports whether at least one active console account has a registered passkey.
func (s *MFAService) HasAnyEnabledPasskey() bool {
	if s.db == nil || !s.db.Migrator().HasTable(&models.ConsolePasskey{}) {
		return false
	}
	var passkeys []models.ConsolePasskey
	if err := s.db.Select("principal_type", "principal_id").Find(&passkeys).Error; err != nil || len(passkeys) == 0 {
		return false
	}
	userIDs := make([]string, 0)
	agentIDs := make([]string, 0)
	for _, pk := range passkeys {
		switch pk.PrincipalType {
		case models.ConsoleMFAPrincipalUser:
			userIDs = append(userIDs, pk.PrincipalID)
		case models.ConsoleMFAPrincipalAgent:
			agentIDs = append(agentIDs, pk.PrincipalID)
		}
	}
	if len(userIDs) > 0 {
		var count int64
		if err := s.db.Model(&models.User{}).
			Where("user_id IN ? AND (status = '' OR status = ?)", userIDs, models.AdminAccountStatusEnabled).
			Count(&count).Error; err == nil && count > 0 {
			return true
		}
	}
	if len(agentIDs) > 0 {
		var count int64
		if err := s.db.Model(&models.Agent{}).
			Where("agent_id IN ? AND status = ?", agentIDs, models.AgentStatusActive).
			Count(&count).Error; err == nil && count > 0 {
			return true
		}
	}
	return false
}

// HasTwoFactorEnabledMap returns which admin user IDs have TOTP or at least one passkey enabled.
func (s *MFAService) HasTwoFactorEnabledMap(userIDs []string) map[string]bool {
	result := make(map[string]bool, len(userIDs))
	if s.db == nil || len(userIDs) == 0 {
		return result
	}
	if s.db.Migrator().HasTable(&models.ConsoleTOTPCredential{}) {
		var totpIDs []string
		if err := s.db.Model(&models.ConsoleTOTPCredential{}).
			Where("principal_type = ? AND principal_id IN ? AND enabled = ?", models.ConsoleMFAPrincipalUser, userIDs, true).
			Pluck("principal_id", &totpIDs).Error; err == nil {
			for _, id := range totpIDs {
				result[id] = true
			}
		}
	}
	if s.db.Migrator().HasTable(&models.ConsolePasskey{}) {
		var passkeyIDs []string
		if err := s.db.Model(&models.ConsolePasskey{}).
			Distinct("principal_id").
			Where("principal_type = ? AND principal_id IN ?", models.ConsoleMFAPrincipalUser, userIDs).
			Pluck("principal_id", &passkeyIDs).Error; err == nil {
			for _, id := range passkeyIDs {
				result[id] = true
			}
		}
	}
	return result
}

// GetSecurityStatus returns the current TOTP status, remaining recovery code count, and passkey list.
func (s *MFAService) GetSecurityStatus(principal MFAPrincipal) (*MFASecurityStatusDTO, error) {
	status := &MFASecurityStatusDTO{
		Passkeys: []MFAPasskeyDTO{},
	}
	if !s.hasMFATables() {
		return status, nil
	}

	var totp models.ConsoleTOTPCredential
	if err := s.db.Where("principal_type = ? AND principal_id = ?", principal.Type, principal.ID).
		First(&totp).Error; err == nil && totp.Enabled {
		status.TOTPEnabled = true
		status.TOTPEnabledAt = totp.EnabledAt
		status.TOTPLastUsedAt = totp.LastUsedAt
		status.RecoveryCodesRemaining = countRemainingRecoveryCodes(totp.RecoveryCodesJSON)
	} else if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	var passkeys []models.ConsolePasskey
	if err := s.db.Where("principal_type = ? AND principal_id = ?", principal.Type, principal.ID).
		Order("created_at DESC").
		Find(&passkeys).Error; err != nil {
		return nil, err
	}
	for _, pk := range passkeys {
		status.Passkeys = append(status.Passkeys, toMFAPasskeyDTO(pk))
	}
	return status, nil
}

// BeginTOTPSetup creates a pending TOTP secret in cache and returns provisioning details for QR display.
func (s *MFAService) BeginTOTPSetup(principal MFAPrincipal) (*MFATOTPSetupDTO, *MFAServiceError) {
	if s.IsTOTPEnabled(principal) {
		return nil, &MFAServiceError{Code: 400, Message: "一次性验证密码已开启，如需重置请先关闭"}
	}
	secret, err := kit.GenerateTOTPSecret()
	if err != nil {
		return nil, &MFAServiceError{Code: 500, Message: "生成验证器密钥失败"}
	}
	if err := core.CacheSet(mfaCachePrefixTOTPSetup+principal.cacheKey(), cachedTOTPSetup{Secret: secret}, mfaTOTPSetupTTL); err != nil {
		return nil, &MFAServiceError{Code: 500, Message: "保存验证器配置缓存失败"}
	}
	accountName := strings.TrimSpace(principal.Username)
	if accountName == "" {
		accountName = principal.ID
	}
	return &MFATOTPSetupDTO{
		Secret:      secret,
		OTPAuthURI:  kit.BuildTOTPURI(mfaTOTPIssuer, accountName, secret),
		Issuer:      mfaTOTPIssuer,
		AccountName: accountName,
	}, nil
}

// ConfirmTOTPSetup verifies the initial 6-digit code, persists the encrypted secret, and returns 8 one-time recovery codes.
func (s *MFAService) ConfirmTOTPSetup(principal MFAPrincipal, code string) ([]string, *MFAServiceError) {
	var pending cachedTOTPSetup
	if err := core.CacheGet(mfaCachePrefixTOTPSetup+principal.cacheKey(), &pending); err != nil || strings.TrimSpace(pending.Secret) == "" {
		return nil, &MFAServiceError{Code: 400, Message: "验证器绑定会话已过期，请重新获取二维码"}
	}

	now := s.now().UTC()
	step, ok := kit.VerifyTOTPCode(pending.Secret, code, now, kit.TOTPDefaultSkewSteps, 0)
	if !ok {
		return nil, &MFAServiceError{Code: 400, Message: "一次性验证码不正确，请检查设备时间后重试"}
	}

	sealedSecret, err := kit.EncryptBoundKey(pending.Secret, "console_totp", principal.cacheKey(), "secret")
	if err != nil {
		return nil, &MFAServiceError{Code: 500, Message: "加密验证器密钥失败"}
	}

	recoveryCodes, hashedJSON, err := buildRecoveryCodesPayload()
	if err != nil {
		return nil, &MFAServiceError{Code: 500, Message: "生成恢复码失败"}
	}

	err = s.db.Transaction(func(tx *gorm.DB) error {
		var existing models.ConsoleTOTPCredential
		findErr := tx.Where("principal_type = ? AND principal_id = ?", principal.Type, principal.ID).First(&existing).Error
		if errors.Is(findErr, gorm.ErrRecordNotFound) {
			row := models.ConsoleTOTPCredential{
				ID:                uuid.NewString(),
				PrincipalType:     principal.Type,
				PrincipalID:       principal.ID,
				SecretEncrypted:   sealedSecret,
				Enabled:           true,
				RecoveryCodesJSON: hashedJSON,
				LastUsedStep:      step,
				EnabledAt:         &now,
				LastUsedAt:        &now,
				CreatedAt:         now,
				UpdatedAt:         now,
			}
			return tx.Create(&row).Error
		}
		if findErr != nil {
			return findErr
		}
		existing.SecretEncrypted = sealedSecret
		existing.Enabled = true
		existing.RecoveryCodesJSON = hashedJSON
		existing.LastUsedStep = step
		existing.EnabledAt = &now
		existing.LastUsedAt = &now
		existing.UpdatedAt = now
		return tx.Save(&existing).Error
	})
	if err != nil {
		return nil, &MFAServiceError{Code: 500, Message: "保存一次性验证密码配置失败"}
	}

	_ = core.CacheDelete(mfaCachePrefixTOTPSetup + principal.cacheKey())
	return recoveryCodes, nil
}

// DisableTOTP disables TOTP for principal after confirming either the current password or a valid TOTP/recovery code.
func (s *MFAService) DisableTOTP(principal MFAPrincipal, password, code string) *MFAServiceError {
	if !s.IsTOTPEnabled(principal) {
		return &MFAServiceError{Code: 400, Message: "一次性验证密码尚未开启"}
	}
	if err := s.verifySensitiveActionAuth(principal, password, code); err != nil {
		return err
	}
	if err := s.db.Where("principal_type = ? AND principal_id = ?", principal.Type, principal.ID).
		Delete(&models.ConsoleTOTPCredential{}).Error; err != nil {
		return &MFAServiceError{Code: 500, Message: "关闭一次性验证密码失败"}
	}
	return nil
}

// RegenerateRecoveryCodes replaces existing recovery codes with 8 fresh ones after confirming identity.
func (s *MFAService) RegenerateRecoveryCodes(principal MFAPrincipal, password, code string) ([]string, *MFAServiceError) {
	if !s.IsTOTPEnabled(principal) {
		return nil, &MFAServiceError{Code: 400, Message: "请先开启一次性验证密码"}
	}
	if err := s.verifySensitiveActionAuth(principal, password, code); err != nil {
		return nil, err
	}
	recoveryCodes, hashedJSON, err := buildRecoveryCodesPayload()
	if err != nil {
		return nil, &MFAServiceError{Code: 500, Message: "生成恢复码失败"}
	}
	now := s.now().UTC()
	if err := s.db.Model(&models.ConsoleTOTPCredential{}).
		Where("principal_type = ? AND principal_id = ?", principal.Type, principal.ID).
		Updates(map[string]any{
			"recovery_codes_json": hashedJSON,
			"updated_at":          now,
		}).Error; err != nil {
		return nil, &MFAServiceError{Code: 500, Message: "更新恢复码失败"}
	}
	return recoveryCodes, nil
}

func (s *MFAService) verifySensitiveActionAuth(principal MFAPrincipal, password, code string) *MFAServiceError {
	cleanCode := strings.TrimSpace(code)
	if cleanCode != "" {
		if ok, err := s.VerifyTOTPOrRecoveryCode(principal, cleanCode); err != nil {
			return &MFAServiceError{Code: 500, Message: "校验验证码失败"}
		} else if ok {
			return nil
		}
		return &MFAServiceError{Code: 400, Message: "一次性验证码或恢复码无效"}
	}
	if strings.TrimSpace(password) != "" {
		if ok, err := s.verifyPrincipalPassword(principal, password); err != nil {
			return &MFAServiceError{Code: 500, Message: "校验当前密码失败"}
		} else if ok {
			return nil
		}
		return &MFAServiceError{Code: 400, Message: "当前密码错误"}
	}
	return &MFAServiceError{Code: 400, Message: "请输入当前密码或一次性验证码以确认身份"}
}

func (s *MFAService) verifyPrincipalPassword(principal MFAPrincipal, password string) (bool, error) {
	switch principal.Type {
	case models.ConsoleMFAPrincipalUser:
		var user models.User
		if err := s.db.Select("password_hash").Where("user_id = ?", principal.ID).First(&user).Error; err != nil {
			return false, err
		}
		return bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)) == nil, nil
	case models.ConsoleMFAPrincipalAgent:
		var agent models.Agent
		if err := s.db.Select("password_hash").Where("agent_id = ?", principal.ID).First(&agent).Error; err != nil {
			return false, err
		}
		return bcrypt.CompareHashAndPassword([]byte(agent.PasswordHash), []byte(password)) == nil, nil
	default:
		return false, fmt.Errorf("unknown principal type %q", principal.Type)
	}
}

// VerifyTOTPOrRecoveryCode validates either a 6-digit TOTP code (enforcing replay protection)
// or one of the unused recovery codes (consuming it on success).
func (s *MFAService) VerifyTOTPOrRecoveryCode(principal MFAPrincipal, code string) (bool, error) {
	var cred models.ConsoleTOTPCredential
	if err := s.db.Where("principal_type = ? AND principal_id = ? AND enabled = ?", principal.Type, principal.ID, true).
		First(&cred).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, nil
		}
		return false, err
	}

	secret, err := kit.DecryptBoundKey(cred.SecretEncrypted, "console_totp", principal.cacheKey(), "secret")
	if err != nil {
		return false, err
	}
	now := s.now().UTC()
	if step, ok := kit.VerifyTOTPCode(secret, code, now, kit.TOTPDefaultSkewSteps, cred.LastUsedStep); ok {
		// Conditional update ensures two concurrent submissions of the same TOTP window cannot both succeed.
		res := s.db.Model(&models.ConsoleTOTPCredential{}).
			Where("id = ? AND last_used_step < ?", cred.ID, step).
			Updates(map[string]any{
				"last_used_step": step,
				"last_used_at":   now,
				"updated_at":     now,
			})
		if res.Error != nil {
			return false, res.Error
		}
		return res.RowsAffected == 1, nil
	}

	// Fallback to one-time recovery code matching under a row lock so concurrent replays cannot
	// consume the same recovery code twice.
	var consumed bool
	err = s.db.Transaction(func(tx *gorm.DB) error {
		var locked models.ConsoleTOTPCredential
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND enabled = ?", cred.ID, true).
			First(&locked).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			return err
		}
		var stored []storedRecoveryCode
		if err := json.Unmarshal([]byte(locked.RecoveryCodesJSON), &stored); err != nil {
			return nil
		}
		candidateHash := kit.HashRecoveryCode(code)
		matchedIdx := -1
		for i := range stored {
			if stored[i].UsedAt != nil {
				continue
			}
			if subtle.ConstantTimeCompare([]byte(stored[i].Hash), []byte(candidateHash)) == 1 {
				matchedIdx = i
				break
			}
		}
		if matchedIdx < 0 {
			return nil
		}
		stored[matchedIdx].UsedAt = &now
		updatedJSON, err := json.Marshal(stored)
		if err != nil {
			return err
		}
		res := tx.Model(&models.ConsoleTOTPCredential{}).
			Where("id = ? AND recovery_codes_json = ?", locked.ID, locked.RecoveryCodesJSON).
			Updates(map[string]any{
				"recovery_codes_json": string(updatedJSON),
				"last_used_at":        now,
				"updated_at":          now,
			})
		if res.Error != nil {
			return res.Error
		}
		consumed = res.RowsAffected == 1
		return nil
	})
	if err != nil {
		return false, err
	}
	return consumed, nil
}

// IssueMFALoginChallenge caches a short-lived pending 2FA challenge after password verification succeeds.
func (s *MFAService) IssueMFALoginChallenge(loginResult *LoginResult) (string, error) {
	token, err := randomURLSafeToken(32)
	if err != nil {
		return "", err
	}
	principalType := models.ConsoleMFAPrincipalUser
	if loginResult.IsAgent {
		principalType = models.ConsoleMFAPrincipalAgent
	}
	entry := cachedMFALoginChallenge{
		PrincipalType:       principalType,
		PrincipalID:         loginResult.UserID,
		Username:            loginResult.Username,
		Email:               loginResult.Email,
		Role:                loginResult.Role,
		IsAgent:             loginResult.IsAgent,
		ForcePasswordChange: loginResult.ForcePasswordChange,
		ExpiresAtUnix:       s.now().Add(mfaLoginChallengeTTL).UnixNano(),
	}
	if err := core.CacheSet(mfaCachePrefixLogin+token, entry, mfaLoginChallengeTTL); err != nil {
		return "", err
	}
	return token, nil
}

// CompleteMFALogin verifies a pending 2FA token + TOTP/recovery code and reloads the account's live login state.
func (s *MFAService) CompleteMFALogin(mfaToken, code string) (*LoginResult, *MFAServiceError) {
	cleanToken := strings.TrimSpace(mfaToken)
	if cleanToken == "" {
		return nil, &MFAServiceError{Code: 400, Message: "二次验证会话无效，请重新登录"}
	}
	cacheKey := mfaCachePrefixLogin + cleanToken
	attemptKey := mfaCounterPrefixLogin + cleanToken
	var pending cachedMFALoginChallenge
	if err := core.CacheGet(cacheKey, &pending); err != nil || pending.PrincipalID == "" {
		return nil, &MFAServiceError{Code: 401, Message: "二次验证已过期，请重新输入账号密码"}
	}

	remaining := mfaLoginChallengeTTL
	if pending.ExpiresAtUnix > 0 {
		remaining = time.Unix(0, pending.ExpiresAtUnix).Sub(s.now())
	}
	if remaining <= 0 {
		_ = core.CacheDelete(cacheKey)
		_ = kit.Shared().Forget(context.Background(), attemptKey)
		return nil, &MFAServiceError{Code: 401, Message: "二次验证已过期，请重新输入账号密码"}
	}

	ctx := context.Background()
	if currentAttempts, countErr := kit.Shared().Count(ctx, attemptKey); countErr != nil {
		return nil, &MFAServiceError{Code: 500, Message: "验证失败，请稍后再试"}
	} else if currentAttempts >= mfaMaxLoginAttempts {
		_ = core.CacheDelete(cacheKey)
		_ = kit.Shared().Forget(ctx, attemptKey)
		return nil, &MFAServiceError{Code: 401, Message: "验证码连续错误次数过多，请重新登录"}
	}

	principal := MFAPrincipal{Type: pending.PrincipalType, ID: pending.PrincipalID, Username: pending.Username}
	ok, err := s.VerifyTOTPOrRecoveryCode(principal, code)
	if err != nil {
		return nil, &MFAServiceError{Code: 500, Message: "验证失败，请稍后再试"}
	}
	if !ok {
		// Track failed guesses in an atomic shared counter bound to the remaining challenge lifetime
		// instead of rewriting the challenge entry, which would both race and extend the 5-minute TTL.
		attempts, hitErr := kit.Shared().Incr(ctx, attemptKey, remaining)
		if hitErr != nil {
			return nil, &MFAServiceError{Code: 500, Message: "验证失败，请稍后再试"}
		}
		if attempts >= mfaMaxLoginAttempts {
			_ = core.CacheDelete(cacheKey)
			_ = kit.Shared().Forget(ctx, attemptKey)
			return nil, &MFAServiceError{Code: 401, Message: "验证码连续错误次数过多，请重新登录"}
		}
		return nil, &MFAServiceError{Code: 401, Message: "一次性验证码或恢复码错误，请重试"}
	}

	consumed, consumeErr := consumeExpectedMFAChallenge(cacheKey, pending)
	if consumeErr != nil || !consumed {
		return nil, &MFAServiceError{Code: 401, Message: "二次验证已过期，请重新输入账号密码"}
	}
	_ = kit.Shared().Forget(ctx, attemptKey)
	return s.loadActiveLoginResult(pending.PrincipalType, pending.PrincipalID)
}

// BeginPasskeyRegistration creates WebAuthn PublicKeyCredentialCreationOptions for the current principal.
func (s *MFAService) BeginPasskeyRegistration(principal MFAPrincipal, rpID string) (string, map[string]any, *MFAServiceError) {
	var existing []models.ConsolePasskey
	if err := s.db.Where("principal_type = ? AND principal_id = ?", principal.Type, principal.ID).
		Find(&existing).Error; err != nil {
		return "", nil, &MFAServiceError{Code: 500, Message: "读取通行密钥列表失败"}
	}
	if len(existing) >= mfaMaxPasskeysPerUser {
		return "", nil, &MFAServiceError{Code: 400, Message: fmt.Sprintf("每个账号最多绑定 %d 个通行密钥", mfaMaxPasskeysPerUser)}
	}

	challenge, err := randomURLSafeToken(32)
	if err != nil {
		return "", nil, &MFAServiceError{Code: 500, Message: "生成通行密钥挑战失败"}
	}
	challengeID, err := randomURLSafeToken(24)
	if err != nil {
		return "", nil, &MFAServiceError{Code: 500, Message: "生成通行密钥会话失败"}
	}

	if err := core.CacheSet(mfaCachePrefixPasskeyReg+challengeID, cachedPasskeyRegChallenge{
		PrincipalType: principal.Type,
		PrincipalID:   principal.ID,
		Challenge:     challenge,
		RPID:          rpID,
		ExpiresAtUnix: s.now().Add(mfaPasskeyChallengeTTL).UnixNano(),
	}, mfaPasskeyChallengeTTL); err != nil {
		return "", nil, &MFAServiceError{Code: 500, Message: "保存通行密钥注册会话失败"}
	}

	exclude := make([]map[string]any, 0, len(existing))
	for _, pk := range existing {
		item := map[string]any{
			"type": "public-key",
			"id":   pk.CredentialID,
		}
		if transports := splitTransports(pk.Transports); len(transports) > 0 {
			item["transports"] = transports
		}
		exclude = append(exclude, item)
	}

	displayName := strings.TrimSpace(principal.DisplayName)
	if displayName == "" {
		displayName = principal.Username
	}
	userHandle := base64.RawURLEncoding.EncodeToString([]byte(principal.Type + ":" + principal.ID))

	options := map[string]any{
		"challenge": challenge,
		"rp": map[string]any{
			"id":   rpID,
			"name": mfaTOTPIssuer,
		},
		"user": map[string]any{
			"id":          userHandle,
			"name":        principal.Username,
			"displayName": displayName,
		},
		"pubKeyCredParams": []map[string]any{
			{"type": "public-key", "alg": kit.COSEAlgES256},
			{"type": "public-key", "alg": kit.COSEAlgEdDSA},
			{"type": "public-key", "alg": kit.COSEAlgRS256},
		},
		"timeout":     60000,
		"attestation": "none",
		"authenticatorSelection": map[string]any{
			"residentKey":        "required",
			"requireResidentKey": true,
			"userVerification":   "preferred",
		},
		"excludeCredentials": exclude,
	}
	return challengeID, options, nil
}

// FinishPasskeyRegistration verifies the browser's WebAuthn registration response and stores the passkey.
func (s *MFAService) FinishPasskeyRegistration(principal MFAPrincipal, allowedOrigins []string, payload MFAPasskeyRegistrationPayload) (*MFAPasskeyDTO, *MFAServiceError) {
	cacheKey := mfaCachePrefixPasskeyReg + strings.TrimSpace(payload.ChallengeID)
	var pending cachedPasskeyRegChallenge
	if err := core.CacheGet(cacheKey, &pending); err != nil || pending.Challenge == "" {
		return nil, &MFAServiceError{Code: 400, Message: "通行密钥注册会话已过期，请重试"}
	}
	if pending.PrincipalType != principal.Type || pending.PrincipalID != principal.ID {
		return nil, &MFAServiceError{Code: 403, Message: "通行密钥注册会话与当前账号不匹配"}
	}
	if pending.ExpiresAtUnix > 0 && s.now().UnixNano() > pending.ExpiresAtUnix {
		_ = core.CacheDelete(cacheKey)
		return nil, &MFAServiceError{Code: 400, Message: "通行密钥注册会话已过期，请重试"}
	}
	consumed, consumeErr := consumeExpectedMFAChallenge(cacheKey, pending)
	if consumeErr != nil || !consumed {
		return nil, &MFAServiceError{Code: 400, Message: "通行密钥注册会话已过期，请重试"}
	}

	clientDataBytes, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(payload.ClientDataJSON))
	if err != nil {
		return nil, &MFAServiceError{Code: 400, Message: "无效的通行密钥客户端数据"}
	}
	attestationBytes, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(payload.AttestationObject))
	if err != nil {
		return nil, &MFAServiceError{Code: 400, Message: "无效的通行密钥证明数据"}
	}

	parsed, err := kit.VerifyWebAuthnRegistration(pending.Challenge, pending.RPID, allowedOrigins, clientDataBytes, attestationBytes)
	if err != nil {
		return nil, &MFAServiceError{Code: 400, Message: "通行密钥校验失败：" + err.Error()}
	}

	var dupCount int64
	if err := s.db.Model(&models.ConsolePasskey{}).Where("credential_id = ?", parsed.CredentialID).Count(&dupCount).Error; err != nil {
		return nil, &MFAServiceError{Code: 500, Message: "检查通行密钥状态失败"}
	}
	if dupCount > 0 {
		return nil, &MFAServiceError{Code: 409, Message: "该通行密钥已经注册"}
	}

	name := strings.TrimSpace(payload.Name)
	if name == "" {
		name = "通行密钥"
	}
	if len([]rune(name)) > 64 {
		name = string([]rune(name)[:64])
	}

	now := s.now().UTC()
	row := models.ConsolePasskey{
		ID:             uuid.NewString(),
		PrincipalType:  principal.Type,
		PrincipalID:    principal.ID,
		Name:           name,
		CredentialID:   parsed.CredentialID,
		PublicKeyCOSE:  base64.RawURLEncoding.EncodeToString(parsed.PublicKeyCOSE),
		Algorithm:      parsed.Algorithm,
		SignCount:      parsed.SignCount,
		Transports:     strings.Join(sanitizeTransports(payload.Transports), ","),
		AAGUID:         parsed.AAGUID,
		BackupEligible: parsed.BackupEligible,
		BackupState:    parsed.BackupState,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if err := s.db.Create(&row).Error; err != nil {
		return nil, &MFAServiceError{Code: 500, Message: "保存通行密钥失败"}
	}
	dto := toMFAPasskeyDTO(row)
	return &dto, nil
}

// DeletePasskey removes a passkey owned by principal.
func (s *MFAService) DeletePasskey(principal MFAPrincipal, passkeyID string) *MFAServiceError {
	res := s.db.Where("id = ? AND principal_type = ? AND principal_id = ?", strings.TrimSpace(passkeyID), principal.Type, principal.ID).
		Delete(&models.ConsolePasskey{})
	if res.Error != nil {
		return &MFAServiceError{Code: 500, Message: "删除通行密钥失败"}
	}
	if res.RowsAffected == 0 {
		return &MFAServiceError{Code: 404, Message: "通行密钥不存在"}
	}
	return nil
}

// BeginPasskeyLogin creates WebAuthn PublicKeyCredentialRequestOptions for passwordless console login.
func (s *MFAService) BeginPasskeyLogin(usernameHint, rpID string) (string, map[string]any, *MFAServiceError) {
	if !s.HasAnyEnabledPasskey() {
		return "", nil, &MFAServiceError{Code: 400, Message: "当前尚未启用通行密钥登录"}
	}
	challenge, err := randomURLSafeToken(32)
	if err != nil {
		return "", nil, &MFAServiceError{Code: 500, Message: "生成登录挑战失败"}
	}
	challengeID, err := randomURLSafeToken(24)
	if err != nil {
		return "", nil, &MFAServiceError{Code: 500, Message: "生成登录会话失败"}
	}
	if err := core.CacheSet(mfaCachePrefixPasskeyLogin+challengeID, cachedPasskeyLoginChallenge{
		Challenge:     challenge,
		RPID:          rpID,
		ExpiresAtUnix: s.now().Add(mfaPasskeyChallengeTTL).UnixNano(),
	}, mfaPasskeyChallengeTTL); err != nil {
		return "", nil, &MFAServiceError{Code: 500, Message: "保存通行密钥登录会话失败"}
	}

	options := map[string]any{
		"challenge":        challenge,
		"rpId":             rpID,
		"timeout":          60000,
		"userVerification": "required",
	}
	// If the user already typed a username, narrow allowCredentials to that account's passkeys when present;
	// otherwise leave allowCredentials omitted for discoverable (resident) passkey selection.
	if hint := strings.TrimSpace(usernameHint); hint != "" {
		if allow := s.findAllowCredentialsForUsername(hint); len(allow) > 0 {
			options["allowCredentials"] = allow
		}
	}
	return challengeID, options, nil
}

func (s *MFAService) findAllowCredentialsForUsername(username string) []map[string]any {
	var principalType, principalID string
	var user models.User
	if err := s.db.Select("user_id").Where("username = ?", username).First(&user).Error; err == nil {
		principalType = models.ConsoleMFAPrincipalUser
		principalID = user.UserID
	} else {
		var agent models.Agent
		if err := s.db.Select("agent_id").Where("username = ?", username).First(&agent).Error; err == nil {
			principalType = models.ConsoleMFAPrincipalAgent
			principalID = agent.AgentID
		}
	}
	if principalID == "" {
		return nil
	}
	var passkeys []models.ConsolePasskey
	if err := s.db.Where("principal_type = ? AND principal_id = ?", principalType, principalID).Find(&passkeys).Error; err != nil || len(passkeys) == 0 {
		return nil
	}
	out := make([]map[string]any, 0, len(passkeys))
	for _, pk := range passkeys {
		item := map[string]any{
			"type": "public-key",
			"id":   pk.CredentialID,
		}
		if transports := splitTransports(pk.Transports); len(transports) > 0 {
			item["transports"] = transports
		}
		out = append(out, item)
	}
	return out
}

// FinishPasskeyLogin verifies the WebAuthn assertion and resolves the active console account.
func (s *MFAService) FinishPasskeyLogin(allowedOrigins []string, payload MFAPasskeyAssertionPayload) (*LoginResult, *MFAServiceError) {
	cacheKey := mfaCachePrefixPasskeyLogin + strings.TrimSpace(payload.ChallengeID)
	var pending cachedPasskeyLoginChallenge
	consumed, err := consumeMFAChallenge(cacheKey, &pending)
	if err != nil || !consumed || pending.Challenge == "" {
		return nil, &MFAServiceError{Code: 401, Message: "通行密钥登录会话已过期，请重试"}
	}
	if pending.ExpiresAtUnix > 0 && s.now().UnixNano() > pending.ExpiresAtUnix {
		return nil, &MFAServiceError{Code: 401, Message: "通行密钥登录会话已过期，请重试"}
	}

	credID := strings.TrimSpace(payload.CredentialID)
	if credID == "" {
		return nil, &MFAServiceError{Code: 400, Message: "缺少通行密钥标识"}
	}
	var pk models.ConsolePasskey
	if err := s.db.Where("credential_id = ?", credID).First(&pk).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, &MFAServiceError{Code: 401, Message: "未找到对应的通行密钥"}
		}
		return nil, &MFAServiceError{Code: 500, Message: "查询通行密钥失败"}
	}

	coseBytes, err := base64.RawURLEncoding.DecodeString(pk.PublicKeyCOSE)
	if err != nil {
		return nil, &MFAServiceError{Code: 500, Message: "通行密钥公钥数据损坏"}
	}
	clientDataBytes, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(payload.ClientDataJSON))
	if err != nil {
		return nil, &MFAServiceError{Code: 400, Message: "无效的通行密钥客户端数据"}
	}
	authDataBytes, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(payload.AuthenticatorData))
	if err != nil {
		return nil, &MFAServiceError{Code: 400, Message: "无效的通行密钥认证数据"}
	}
	sigBytes, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(payload.Signature))
	if err != nil {
		return nil, &MFAServiceError{Code: 400, Message: "无效的通行密钥签名"}
	}

	newSignCount, backupState, err := kit.VerifyWebAuthnAssertion(
		pending.Challenge,
		pending.RPID,
		allowedOrigins,
		coseBytes,
		pk.SignCount,
		clientDataBytes,
		authDataBytes,
		sigBytes,
	)
	if err != nil {
		return nil, &MFAServiceError{Code: 401, Message: "通行密钥验证失败，请重试"}
	}

	loginResult, svcErr := s.loadActiveLoginResult(pk.PrincipalType, pk.PrincipalID)
	if svcErr != nil {
		return nil, svcErr
	}

	now := s.now().UTC()
	_ = s.db.Model(&models.ConsolePasskey{}).Where("id = ?", pk.ID).Updates(map[string]any{
		"sign_count":   newSignCount,
		"backup_state": backupState,
		"last_used_at": now,
		"updated_at":   now,
	}).Error

	return loginResult, nil
}

func (s *MFAService) loadActiveLoginResult(principalType, principalID string) (*LoginResult, *MFAServiceError) {
	switch principalType {
	case models.ConsoleMFAPrincipalUser:
		var user models.User
		if err := s.db.Where("user_id = ?", principalID).First(&user).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, &MFAServiceError{Code: 401, Message: "账号不存在或已被删除"}
			}
			return nil, &MFAServiceError{Code: 500, Message: "查询账号信息失败"}
		}
		if loginErr := validateAdminAccountLoginState(user); loginErr != nil {
			return nil, &MFAServiceError{Code: loginErr.Code, Message: loginErr.Message}
		}
		return &LoginResult{
			UserID:              user.UserID,
			Username:            user.Username,
			Email:               user.Email,
			Role:                user.Role,
			IsAgent:             false,
			ForcePasswordChange: user.ForcePasswordChange,
		}, nil

	case models.ConsoleMFAPrincipalAgent:
		var agent models.Agent
		if err := s.db.Where("agent_id = ?", principalID).First(&agent).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, &MFAServiceError{Code: 401, Message: "代理账号不存在"}
			}
			return nil, &MFAServiceError{Code: 500, Message: "查询代理账号失败"}
		}
		if agent.Status != models.AgentStatusActive {
			return nil, &MFAServiceError{Code: 403, Message: "代理账号尚未启用，请联系管理员激活后再登录"}
		}
		return &LoginResult{
			UserID:    agent.AgentID,
			Username:  agent.Username,
			Email:     agent.Email,
			Role:      models.UserRoleAgent,
			IsAgent:   true,
			AgentInfo: &agent,
		}, nil

	default:
		return nil, &MFAServiceError{Code: 401, Message: "无效的账号类型"}
	}
}

func buildRecoveryCodesPayload() ([]string, string, error) {
	plain, err := kit.GenerateRecoveryCodes(kit.RecoveryCodeCount)
	if err != nil {
		return nil, "", err
	}
	stored := make([]storedRecoveryCode, 0, len(plain))
	for _, code := range plain {
		stored = append(stored, storedRecoveryCode{Hash: kit.HashRecoveryCode(code)})
	}
	encoded, err := json.Marshal(stored)
	if err != nil {
		return nil, "", err
	}
	return plain, string(encoded), nil
}

func countRemainingRecoveryCodes(rawJSON string) int {
	if strings.TrimSpace(rawJSON) == "" {
		return 0
	}
	var stored []storedRecoveryCode
	if err := json.Unmarshal([]byte(rawJSON), &stored); err != nil {
		return 0
	}
	remaining := 0
	for _, item := range stored {
		if item.UsedAt == nil {
			remaining++
		}
	}
	return remaining
}

func toMFAPasskeyDTO(pk models.ConsolePasskey) MFAPasskeyDTO {
	return MFAPasskeyDTO{
		ID:             pk.ID,
		Name:           pk.Name,
		Transports:     splitTransports(pk.Transports),
		BackupEligible: pk.BackupEligible,
		BackupState:    pk.BackupState,
		LastUsedAt:     pk.LastUsedAt,
		CreatedAt:      pk.CreatedAt,
	}
}

func splitTransports(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return []string{}
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func sanitizeTransports(transports []string) []string {
	allowed := map[string]struct{}{
		"usb": {}, "nfc": {}, "ble": {}, "internal": {}, "hybrid": {}, "smart-card": {},
	}
	seen := make(map[string]struct{}, len(transports))
	out := make([]string, 0, len(transports))
	for _, t := range transports {
		norm := strings.ToLower(strings.TrimSpace(t))
		if _, ok := allowed[norm]; !ok {
			continue
		}
		if _, dup := seen[norm]; dup {
			continue
		}
		seen[norm] = struct{}{}
		out = append(out, norm)
	}
	return out
}
