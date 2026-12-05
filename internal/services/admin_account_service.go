/******************************************************************************
 *  File: internal/services/admin_account_service.go
 *  Description: Business service for admin / service, providing AdminAccountAvatar and related types
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-06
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
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

var (
	ErrAdminAccountNotFound                     = errors.New("admin account not found")
	ErrAdminAccountForbidden                    = errors.New("admin account management requires super-admin")
	ErrAdminAccountInvalidInput                 = errors.New("invalid admin account input")
	ErrAdminAccountCannotDeleteSelf             = errors.New("cannot delete current admin account")
	ErrAdminAccountCannotDeleteLastAdmin        = errors.New("cannot delete last login-capable admin account")
	ErrAdminAccountCannotRemoveLastSuperAdmin   = errors.New("cannot remove last enabled super-admin")
	ErrAdminAccountEmailMissing                 = errors.New("admin account email is missing")
	ErrAdminAccountEmailVerificationUnavailable = errors.New("admin account email verification is unavailable")
)

type AdminAccountAvatar struct {
	Seed     string `json:"seed"`
	Color    string `json:"color"`
	Initials string `json:"initials"`
}

type AdminAccountDTO struct {
	ID                  string             `json:"id"`
	Username            string             `json:"username"`
	DisplayName         string             `json:"display_name"`
	Email               string             `json:"email"`
	Role                string             `json:"role"`
	Status              string             `json:"status"`
	EmailState          string             `json:"email_state"`
	ActiveSessions      int64              `json:"active_sessions"`
	CreatedAt           time.Time          `json:"created_at"`
	LastLoginAt         *time.Time         `json:"last_login_at"`
	LastChangedAt       time.Time          `json:"last_changed_at"`
	TwoFactorEnabled    bool               `json:"two_factor_enabled"`
	PasswordState       string             `json:"password_state"`
	FailedLoginCount    int                `json:"failed_login_count"`
	LockedReason        string             `json:"locked_reason"`
	LastSuccessLogin    string             `json:"last_success_login"`
	LastFailedLogin     string             `json:"last_failed_login"`
	Note                string             `json:"note"`
	ForcePasswordChange bool               `json:"force_password_change"`
	LastLoginIP         string             `json:"last_login_ip"`
	LastFailedLoginIP   string             `json:"last_failed_login_ip"`
	LockedAt            *time.Time         `json:"locked_at"`
	PasswordChangedAt   *time.Time         `json:"password_changed_at"`
	Avatar              AdminAccountAvatar `json:"avatar"`
}

type AdminAccountListResult struct {
	Total int64             `json:"total"`
	Items []AdminAccountDTO `json:"items"`
}

type AdminAccountListFilters struct {
	Keyword string
	Role    string
	Status  string
}

type AdminAccountCreateInput struct {
	Username    string
	Password    string
	DisplayName string
	Email       string
	Role        string
	Status      string
	Note        string
}

type AdminAccountUpdateInput struct {
	DisplayName *string
	Email       *string
	Role        *string
	Status      *string
	Note        *string
}

type AdminAccountOperationContext struct {
	UserID    string
	IP        string
	UserAgent string
}

type AdminAccountSessionDTO struct {
	ID              string    `json:"id"`
	AppID           string    `json:"app_id"`
	DeviceID        string    `json:"device_id"`
	DeviceInfo      string    `json:"device_info"`
	IP              string    `json:"ip"`
	Location        string    `json:"location"`
	Carrier         string    `json:"carrier"`
	UserAgent       string    `json:"user_agent"`
	Status          string    `json:"status"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
	LastHeartbeatAt time.Time `json:"last_heartbeat_at"`
}

type AdminAccountAuditLogListResult struct {
	Total int64                     `json:"total"`
	Items []AdminAccountAuditLogDTO `json:"items"`
}

type AdminAccountAuditLogDTO struct {
	models.OperationLog
	Location string `json:"location"`
	Carrier  string `json:"carrier"`
}

type AdminAccountService struct {
	db *gorm.DB
}

func NewAdminAccountService(db ...*gorm.DB) *AdminAccountService {
	return &AdminAccountService{db: selectServiceDB(db...)}
}

func (s *AdminAccountService) ListAccounts(filters AdminAccountListFilters) (AdminAccountListResult, error) {
	query := applyAdminAccountFilters(s.db.Model(&models.User{}), filters)

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return AdminAccountListResult{}, err
	}

	var users []models.User
	if err := query.Order("created_at ASC, username ASC").Find(&users).Error; err != nil {
		return AdminAccountListResult{}, err
	}

	sessionCounts, err := s.countActiveSessionsByUser()
	if err != nil {
		return AdminAccountListResult{}, err
	}
	userIDs := make([]string, 0, len(users))
	for _, user := range users {
		userIDs = append(userIDs, user.UserID)
	}
	twoFactorMap := NewMFAService(s.db).HasTwoFactorEnabledMap(userIDs)

	items := make([]AdminAccountDTO, 0, len(users))
	for _, user := range users {
		user.EnsureAccountManagementMetadata()
		user.EnsureAvatarMetadata()
		items = append(items, newAdminAccountDTO(user, sessionCounts[user.UserID], twoFactorMap[user.UserID]))
	}

	return AdminAccountListResult{
		Total: total,
		Items: items,
	}, nil
}

func (s *AdminAccountService) GetAccount(id string) (AdminAccountDTO, error) {
	user, err := s.findAccount(id)
	if err != nil {
		return AdminAccountDTO{}, err
	}

	sessionCounts, err := s.countActiveSessionsByUser()
	if err != nil {
		return AdminAccountDTO{}, err
	}
	twoFactorMap := NewMFAService(s.db).HasTwoFactorEnabledMap([]string{user.UserID})
	user.EnsureAccountManagementMetadata()
	user.EnsureAvatarMetadata()
	return newAdminAccountDTO(user, sessionCounts[user.UserID], twoFactorMap[user.UserID]), nil
}

// RequireSuperAdmin confirms that the current persisted account can manage system accounts.
func (s *AdminAccountService) RequireSuperAdmin(userID string) error {
	return requireAdminAccountSuperAdmin(s.db, userID)
}

func (s *AdminAccountService) CreateAccount(input AdminAccountCreateInput, ctx AdminAccountOperationContext) (AdminAccountDTO, error) {
	if err := s.RequireSuperAdmin(ctx.UserID); err != nil {
		return AdminAccountDTO{}, err
	}

	username := strings.TrimSpace(input.Username)
	if username == "" {
		return AdminAccountDTO{}, fmt.Errorf("%w: username is required", ErrAdminAccountInvalidInput)
	}

	authService := NewAuthService(s.db)
	if ok, message := authService.ValidatePassword(input.Password); !ok {
		return AdminAccountDTO{}, fmt.Errorf("%w: %s", ErrAdminAccountInvalidInput, message)
	}

	role := normalizeStoredAdminAccountRole(input.Role)
	if !models.IsValidAdminAccountRole(role) {
		return AdminAccountDTO{}, fmt.Errorf("%w: invalid role", ErrAdminAccountInvalidInput)
	}

	status := normalizeAdminAccountStatus(input.Status)
	if !isValidAdminAccountStatus(status) {
		return AdminAccountDTO{}, fmt.Errorf("%w: invalid status", ErrAdminAccountInvalidInput)
	}

	passwordHash, err := authService.HashPassword(input.Password)
	if err != nil {
		return AdminAccountDTO{}, err
	}

	now := time.Now()
	user := models.User{
		Username:          username,
		Email:             strings.TrimSpace(input.Email),
		PasswordHash:      passwordHash,
		Role:              role,
		DisplayName:       strings.TrimSpace(input.DisplayName),
		Status:            status,
		EmailState:        models.GenerateAdminAccountEmailState(input.Email),
		Note:              strings.TrimSpace(input.Note),
		PasswordChangedAt: &now,
	}
	user.EnsureAccountManagementMetadata()
	user.EnsureAvatarMetadata()

	if err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := requireAdminAccountSuperAdmin(tx, ctx.UserID); err != nil {
			return err
		}
		if err := tx.Create(&user).Error; err != nil {
			return err
		}
		return createAdminAccountOperationLog(tx, ctx, "create", user.UserID, fmt.Sprintf("创建账户: %s", user.Username))
	}); err != nil {
		return AdminAccountDTO{}, err
	}

	return s.GetAccount(user.UserID)
}

func (s *AdminAccountService) UpdateAccount(id string, input AdminAccountUpdateInput, ctx AdminAccountOperationContext) (AdminAccountDTO, error) { // NOSONAR: permission and audit branches form one mutation contract.
	var updatedUser models.User
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := requireAdminAccountSuperAdmin(tx, ctx.UserID); err != nil {
			return err
		}

		var user models.User
		if err := tx.Where(systemAccountScope, id, models.UserRoleOrgAdmin).First(&user).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrAdminAccountNotFound
			}
			return err
		}
		original := user
		if input.DisplayName != nil {
			user.DisplayName = strings.TrimSpace(*input.DisplayName)
		}
		if input.Email != nil {
			updatedEmail := strings.TrimSpace(*input.Email)
			if updatedEmail != user.Email {
				user.EmailState = models.EmailStateAfterEmailChange(updatedEmail)
			}
			user.Email = updatedEmail
		}
		if input.Role != nil {
			role := normalizeStoredAdminAccountRole(*input.Role)
			if !models.IsValidAdminAccountRole(role) {
				return fmt.Errorf("%w: invalid role", ErrAdminAccountInvalidInput)
			}
			user.Role = role
		}
		if input.Status != nil {
			status := normalizeAdminAccountStatus(*input.Status)
			if !isValidAdminAccountStatus(status) {
				return fmt.Errorf("%w: invalid status", ErrAdminAccountInvalidInput)
			}
			user.Status = status
		}
		if input.Note != nil {
			user.Note = strings.TrimSpace(*input.Note)
		}
		user.EnsureAccountManagementMetadata()
		if isEnabledSuperAdmin(original) && !isEnabledSuperAdmin(user) {
			if err := ensureEnabledSuperAdminRemains(tx, user.UserID); err != nil {
				return err
			}
		}
		securityChanged := input.Role != nil || input.Status != nil
		if err := tx.Save(&user).Error; err != nil {
			return err
		}
		if securityChanged {
			if err := revokeAdminAccountSessionsInTx(tx, user.UserID); err != nil {
				return err
			}
		}
		updatedUser = user
		return createAdminAccountOperationLog(tx, ctx, "update", user.UserID, fmt.Sprintf("更新账户: %s", user.Username))
	}, &sql.TxOptions{Isolation: sql.LevelSerializable}); err != nil {
		return AdminAccountDTO{}, err
	}
	core.RefreshAdminCache(updatedUser.UserID)
	if input.Status != nil && updatedUser.Status == models.AdminAccountStatusDisabled {
		_ = NewSystemWebhookService(s.db).PublishBusinessEvent(NewSystemWebhookBusinessEvent(
			SystemWebhookEventUserDisabled, updatedUser.UserID, "管理员账户已停用", "管理员账户已被停用",
			map[string]string{"user_id": updatedUser.UserID, "username": updatedUser.Username, "role": updatedUser.Role},
		))
	}

	return s.GetAccount(updatedUser.UserID)
}

func (s *AdminAccountService) DeleteAccount(id string, ctx AdminAccountOperationContext) error { // NOSONAR: last-admin protection and session cleanup share one transaction.
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := requireAdminAccountSuperAdmin(tx, ctx.UserID); err != nil {
			return err
		}
		if id == ctx.UserID {
			return ErrAdminAccountCannotDeleteSelf
		}
		var user models.User
		if err := tx.Where(systemAccountScope, id, models.UserRoleOrgAdmin).First(&user).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrAdminAccountNotFound
			}
			return err
		}

		if isEnabledSuperAdmin(user) {
			if err := ensureEnabledSuperAdminRemains(tx, user.UserID); err != nil {
				return err
			}
		}
		if user.Role == models.UserRoleAdmin || user.Role == models.UserRoleSuperAdmin {
			var remaining int64
			if err := tx.Model(&models.User{}).
				Where("user_id <> ? AND role IN ? AND (status = ? OR status = '')", id, []string{models.UserRoleAdmin, models.UserRoleSuperAdmin}, models.AdminAccountStatusEnabled).
				Count(&remaining).Error; err != nil {
				return err
			}
			if remaining == 0 {
				return ErrAdminAccountCannotDeleteLastAdmin
			}
		}

		if err := tx.Where("app_id = ? AND user_id = ?", models.AdminConsoleAppID, user.UserID).Delete(&models.Session{}).Error; err != nil {
			return err
		}
		if err := tx.Delete(&user).Error; err != nil {
			return err
		}
		return createAdminAccountOperationLog(tx, ctx, "delete", user.UserID, fmt.Sprintf("删除账户: %s", user.Username))
	}, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	core.RefreshAdminCache(id)
	return nil
}

func (s *AdminAccountService) ResetPassword(id, newPassword string, ctx AdminAccountOperationContext) error {
	if err := s.RequireSuperAdmin(ctx.UserID); err != nil {
		return err
	}

	authService := NewAuthService(s.db)
	if ok, message := authService.ValidatePassword(newPassword); !ok {
		return fmt.Errorf("%w: %s", ErrAdminAccountInvalidInput, message)
	}

	passwordHash, err := authService.HashPassword(newPassword)
	if err != nil {
		return err
	}

	err = s.db.Transaction(func(tx *gorm.DB) error {
		if err := requireAdminAccountSuperAdmin(tx, ctx.UserID); err != nil {
			return err
		}
		var user models.User
		if err := tx.Where(systemAccountScope, id, models.UserRoleOrgAdmin).First(&user).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrAdminAccountNotFound
			}
			return err
		}

		now := time.Now()
		if err := tx.Model(&user).Updates(map[string]interface{}{
			"password_hash":         passwordHash,
			"password_changed_at":   &now,
			"force_password_change": false,
			"failed_login_count":    0,
		}).Error; err != nil {
			return err
		}
		if err := revokeAdminAccountSessionsInTx(tx, user.UserID); err != nil {
			return err
		}
		return createAdminAccountOperationLog(tx, ctx, "reset_password", user.UserID, fmt.Sprintf("重置账户密码: %s", user.Username))
	})
	if err != nil {
		return err
	}
	core.RefreshAdminCache(id)
	return nil
}

func (s *AdminAccountService) SetForcePasswordChange(id string, force bool, ctx AdminAccountOperationContext) error {
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := requireAdminAccountSuperAdmin(tx, ctx.UserID); err != nil {
			return err
		}
		var user models.User
		if err := tx.Where(systemAccountScope, id, models.UserRoleOrgAdmin).First(&user).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrAdminAccountNotFound
			}
			return err
		}

		if err := tx.Model(&user).Update("force_password_change", force).Error; err != nil {
			return err
		}
		return createAdminAccountOperationLog(tx, ctx, "force_password_change", user.UserID, fmt.Sprintf("设置强制改密: %s", user.Username))
	}); err != nil {
		return err
	}
	core.RefreshAdminCache(id)
	return nil
}

func (s *AdminAccountService) UnlockAccount(id string, ctx AdminAccountOperationContext) error {
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := requireAdminAccountSuperAdmin(tx, ctx.UserID); err != nil {
			return err
		}
		var user models.User
		if err := tx.Where(systemAccountScope, id, models.UserRoleOrgAdmin).First(&user).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrAdminAccountNotFound
			}
			return err
		}

		if err := tx.Model(&user).Updates(map[string]interface{}{
			"status":             models.AdminAccountStatusEnabled,
			"locked_at":          nil,
			"locked_reason":      "无",
			"failed_login_count": 0,
		}).Error; err != nil {
			return err
		}
		return createAdminAccountOperationLog(tx, ctx, "unlock", user.UserID, fmt.Sprintf("解锁账户: %s", user.Username))
	}); err != nil {
		return err
	}
	core.RefreshAdminCache(id)
	return nil
}

func (s *AdminAccountService) SendVerificationEmail(id string, ctx AdminAccountOperationContext) error {
	if err := requireAdminAccountSuperAdmin(s.db, ctx.UserID); err != nil {
		return err
	}
	user, err := s.findAccount(id)
	if err != nil {
		return err
	}
	if strings.TrimSpace(user.Email) == "" {
		return ErrAdminAccountEmailMissing
	}
	return ErrAdminAccountEmailVerificationUnavailable
}

func (s *AdminAccountService) ListAccountSessions(id string, ctx AdminAccountOperationContext) ([]AdminAccountSessionDTO, error) {
	if err := s.RequireSuperAdmin(ctx.UserID); err != nil {
		return nil, err
	}
	if _, err := s.findAccount(id); err != nil {
		return nil, err
	}

	if _, err := CleanupAdminSessionsForUser(s.db, id, time.Now()); err != nil && kit.Logger != nil {
		kit.Logger.Warn("清理账户过期会话失败", zap.String("user_id", id), zap.Error(err))
	}

	var sessions []models.Session
	if err := s.db.Where(serviceAppUserScope, models.AdminConsoleAppID, id).Order(serviceCreatedAtDescSessionOrder).Find(&sessions).Error; err != nil {
		return nil, err
	}

	items := make([]AdminAccountSessionDTO, 0, len(sessions))
	for _, session := range sessions {
		items = append(items, newAdminAccountSessionDTO(session))
	}
	return items, nil
}

func (s *AdminAccountService) ListAccountAuditLogs(id string, limit int, ctx AdminAccountOperationContext) (AdminAccountAuditLogListResult, error) {
	if err := s.RequireSuperAdmin(ctx.UserID); err != nil {
		return AdminAccountAuditLogListResult{}, err
	}
	if _, err := s.findAccount(id); err != nil {
		return AdminAccountAuditLogListResult{}, err
	}
	if limit < 1 || limit > 50 {
		limit = 10
	}

	query := s.db.Model(&models.OperationLog{}).
		Where(
			"module = ? AND (target_id = ? OR (action IN ? AND detail LIKE ?))",
			"account",
			id,
			[]string{"mcp_token_create", "mcp_token_reveal", "mcp_token_revoke"},
			fmt.Sprintf("%%account_id=%s,%%", id),
		)
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return AdminAccountAuditLogListResult{}, err
	}

	var items []models.OperationLog
	if err := query.Order("created_at DESC, log_id ASC").Limit(limit).Find(&items).Error; err != nil {
		return AdminAccountAuditLogListResult{}, err
	}
	return AdminAccountAuditLogListResult{Total: total, Items: newAdminAccountAuditLogDTOs(items)}, nil
}

// ListMCPTokenMetadata returns safe MCP token metadata for an account and
// records that an account administrator viewed the integration credentials.
func (s *AdminAccountService) ListMCPTokenMetadata(id string, ctx AdminAccountOperationContext) ([]MCPTokenMetadata, error) {
	var tokens []MCPTokenMetadata
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := requireAdminAccountSuperAdmin(tx, ctx.UserID); err != nil {
			return err
		}
		if _, err := findAdminAccountByID(tx, id); err != nil {
			return err
		}

		var err error
		tokens, err = NewMCPTokenService(tx).ListByOwner(id)
		if err != nil {
			return err
		}
		return createAdminAccountOperationLog(tx, ctx, "mcp_token_view", id, fmt.Sprintf("查看 MCP Token 列表: %d 个", len(tokens)))
	})
	return tokens, err
}

// IssueMCPToken creates an independently revocable MCP credential for a
// managed account. The bearer value is intentionally available only to the
// immediate caller through IssuedMCPToken.Plaintext.
func (s *AdminAccountService) IssueMCPToken(id string, input MCPTokenIssueInput, ctx AdminAccountOperationContext) (IssuedMCPToken, error) {
	var issued IssuedMCPToken
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := requireAdminAccountSuperAdmin(tx, ctx.UserID); err != nil {
			return err
		}
		if _, err := findAdminAccountByID(tx, id); err != nil {
			return err
		}

		input.OwnerUserID = id
		var err error
		issued, err = NewMCPTokenService(tx).Issue(input)
		if err != nil {
			return err
		}
		if err := createAdminAccountOperationLog(tx, ctx, "mcp_token_create", issued.Token.ID, fmt.Sprintf("创建 MCP Token: account_id=%s, id=%s, prefix=%s", id, issued.Token.ID, issued.Token.Prefix)); err != nil {
			return err
		}
		return createAdminAccountOperationLog(tx, ctx, "mcp_token_reveal", issued.Token.ID, fmt.Sprintf("展示 MCP Token: account_id=%s, id=%s, prefix=%s", id, issued.Token.ID, issued.Token.Prefix))
	})
	return issued, err
}

// RevokeMCPToken permanently disables a credential belonging to the managed
// account and records only its safe identifier and prefix in the audit trail.
func (s *AdminAccountService) RevokeMCPToken(id, tokenID string, ctx AdminAccountOperationContext) (MCPTokenMetadata, error) {
	var revoked MCPTokenMetadata
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := requireAdminAccountSuperAdmin(tx, ctx.UserID); err != nil {
			return err
		}
		if _, err := findAdminAccountByID(tx, id); err != nil {
			return err
		}

		var err error
		revoked, err = NewMCPTokenService(tx).Revoke(id, tokenID)
		if err != nil {
			return err
		}
		return createAdminAccountOperationLog(tx, ctx, "mcp_token_revoke", revoked.ID, fmt.Sprintf("撤销 MCP Token: account_id=%s, id=%s, prefix=%s", id, revoked.ID, revoked.Prefix))
	})
	return revoked, err
}

func revokeAdminAccountSessionsInTx(tx *gorm.DB, userID string) error {
	return tx.Model(&models.Session{}).
		Where("app_id = ? AND user_id = ? AND status = ?", models.AdminConsoleAppID, userID, models.SessionStatusOnline).
		Update("status", models.SessionStatusOffline).Error
}

func (s *AdminAccountService) RevokeAllAccountSessions(id string, ctx AdminAccountOperationContext) (int64, error) {
	returning := int64(0)
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := requireAdminAccountSuperAdmin(tx, ctx.UserID); err != nil {
			return err
		}
		user, err := findAdminAccountByID(tx, id)
		if err != nil {
			return err
		}

		result := tx.Model(&models.Session{}).
			Where("app_id = ? AND user_id = ? AND status = ?", models.AdminConsoleAppID, id, models.SessionStatusOnline).
			Update("status", models.SessionStatusOffline)
		if result.Error != nil {
			return result.Error
		}
		returning = result.RowsAffected
		return createAdminAccountOperationLog(tx, ctx, "revoke_sessions", user.UserID, fmt.Sprintf("撤销账户会话: %s", user.Username))
	})
	return returning, err
}

func (s *AdminAccountService) RevokeAccountSession(id, sessionID string, ctx AdminAccountOperationContext) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := requireAdminAccountSuperAdmin(tx, ctx.UserID); err != nil {
			return err
		}
		user, err := findAdminAccountByID(tx, id)
		if err != nil {
			return err
		}

		result := tx.Model(&models.Session{}).
			Where("app_id = ? AND user_id = ? AND session_id = ?", models.AdminConsoleAppID, id, sessionID).
			Update("status", models.SessionStatusOffline)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrAdminAccountNotFound
		}
		return createAdminAccountOperationLog(tx, ctx, "revoke_session", user.UserID, fmt.Sprintf("撤销账户会话: %s", user.Username))
	})
}

func (s *AdminAccountService) findAccount(id string) (models.User, error) {
	return findAdminAccountByID(s.db, id)
}

func findAdminAccountByID(db *gorm.DB, id string) (models.User, error) {
	var user models.User
	if err := db.Where(systemAccountScope, id, models.UserRoleOrgAdmin).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return models.User{}, ErrAdminAccountNotFound
		}
		return models.User{}, err
	}
	return user, nil
}

func requireAdminAccountSuperAdmin(db *gorm.DB, userID string) error {
	var user models.User
	if err := db.Where(serviceUserIDScope, strings.TrimSpace(userID)).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrAdminAccountForbidden
		}
		return err
	}
	if !isEnabledSuperAdmin(user) {
		return ErrAdminAccountForbidden
	}
	return nil
}

func isEnabledSuperAdmin(user models.User) bool {
	return normalizeAdminAccountRole(user) == models.UserRoleSuperAdmin &&
		normalizeAdminAccountStatus(user.Status) == models.AdminAccountStatusEnabled &&
		models.IsLoginCapableAdminRole(normalizeAdminAccountRole(user))
}

func ensureEnabledSuperAdminRemains(tx *gorm.DB, excludedUserID string) error {
	var remaining int64
	if err := tx.Model(&models.User{}).
		Where("user_id <> ? AND (role = ? OR (role = ? AND username = ?)) AND (status = ? OR status = '')", excludedUserID, models.UserRoleSuperAdmin, models.UserRoleAdmin, "admin", models.AdminAccountStatusEnabled).
		Count(&remaining).Error; err != nil {
		return err
	}
	if remaining == 0 {
		return ErrAdminAccountCannotRemoveLastSuperAdmin
	}
	return nil
}

func (s *AdminAccountService) countActiveSessionsByUser() (map[string]int64, error) {
	type sessionCount struct {
		UserID string
		Count  int64
	}

	var rows []sessionCount
	if err := s.db.Model(&models.Session{}).
		Select("user_id, COUNT(*) AS count").
		Where("app_id = ? AND status = ? AND last_heartbeat_at >= ?", models.AdminConsoleAppID, models.SessionStatusOnline, AdminSessionExpireCutoff(time.Now())).
		Group("user_id").
		Scan(&rows).Error; err != nil {
		return nil, err
	}

	counts := make(map[string]int64, len(rows))
	for _, row := range rows {
		counts[row.UserID] = row.Count
	}
	return counts, nil
}

// systemAccountScope finds one system account; enterprise admin accounts belong to the enterprise
// page and never show here.
const systemAccountScope = "user_id = ? AND (role IS NULL OR role <> ?)"

func applyAdminAccountFilters(query *gorm.DB, filters AdminAccountListFilters) *gorm.DB {
	query = query.Where("role IS NULL OR role <> ?", models.UserRoleOrgAdmin)
	if keyword := strings.TrimSpace(filters.Keyword); keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where("username LIKE ? OR display_name LIKE ? OR email LIKE ?", like, like, like)
	}

	if status := strings.TrimSpace(filters.Status); status != "" && status != "all" {
		query = query.Where("status = ?", normalizeAdminAccountStatus(status))
	}

	if role := strings.TrimSpace(filters.Role); role != "" && role != "all" {
		role = normalizeStoredAdminAccountRole(role)
		if role == models.UserRoleSuperAdmin {
			query = query.Where("role = ? OR (role = ? AND username = ?)", models.UserRoleSuperAdmin, models.UserRoleAdmin, "admin")
		} else {
			query = query.Where("role = ?", role)
		}
	}

	return query
}

func newAdminAccountDTO(user models.User, activeSessions int64, twoFactorEnabled bool) AdminAccountDTO {
	user.EnsureAccountManagementMetadata()
	user.EnsureAvatarMetadata()

	lastSuccessLogin := "无"
	if user.LastLoginAt != nil {
		lastSuccessLogin = user.LastLoginAt.Format("2006-01-02 15:04")
	}

	lastFailedLogin := "无"
	if user.LastFailedLoginAt != nil {
		lastFailedLogin = user.LastFailedLoginAt.Format("2006-01-02 15:04")
	}

	passwordState := "正常"
	if user.ForcePasswordChange {
		passwordState = "需重置" // #nosec G101 -- user-facing password state label, not a credential
	}

	return AdminAccountDTO{
		ID:                  user.UserID,
		Username:            user.Username,
		DisplayName:         user.DisplayName,
		Email:               user.Email,
		Role:                normalizeAdminAccountRole(user),
		Status:              user.Status,
		EmailState:          user.EmailState,
		ActiveSessions:      activeSessions,
		CreatedAt:           user.CreatedAt,
		LastLoginAt:         user.LastLoginAt,
		LastChangedAt:       user.UpdatedAt,
		TwoFactorEnabled:    twoFactorEnabled,
		PasswordState:       passwordState,
		FailedLoginCount:    user.FailedLoginCount,
		LockedReason:        user.LockedReason,
		LastSuccessLogin:    lastSuccessLogin,
		LastFailedLogin:     lastFailedLogin,
		Note:                user.Note,
		ForcePasswordChange: user.ForcePasswordChange,
		LastLoginIP:         user.LastLoginIP,
		LastFailedLoginIP:   user.LastFailedLoginIP,
		LockedAt:            user.LockedAt,
		PasswordChangedAt:   user.PasswordChangedAt,
		Avatar: AdminAccountAvatar{
			Seed:     user.AvatarSeed,
			Color:    user.AvatarColor,
			Initials: user.AvatarInitials,
		},
	}
}

func newAdminAccountSessionDTO(session models.Session) AdminAccountSessionDTO {
	metadata := ResolveIPDisplayMetadata(session.IP)
	deviceInfo := strings.TrimSpace(session.DeviceInfo)
	if deviceInfo == "" {
		deviceInfo = summarizeBrowserDeviceInfo(session.UserAgent)
	}
	return AdminAccountSessionDTO{
		ID:              session.SessionID,
		AppID:           session.AppID,
		DeviceID:        session.DeviceID,
		DeviceInfo:      deviceInfo,
		IP:              session.IP,
		Location:        metadata.Location,
		Carrier:         metadata.Carrier,
		UserAgent:       session.UserAgent,
		Status:          session.Status,
		CreatedAt:       session.CreatedAt,
		UpdatedAt:       session.UpdatedAt,
		LastHeartbeatAt: session.LastHeartbeatAt,
	}
}

// summarizeBrowserDeviceInfo derives a short "Browser / OS" label for console sessions
// created from browsers, which do not report terminal SDK device identifiers.
func summarizeBrowserDeviceInfo(userAgent string) string {
	ua := strings.TrimSpace(userAgent)
	if ua == "" {
		return ""
	}
	lower := strings.ToLower(ua)

	var browser string
	switch {
	case strings.Contains(lower, "edg/") || strings.Contains(lower, "edga/") || strings.Contains(lower, "edgios/"):
		browser = "Edge"
	case strings.Contains(lower, "opr/") || strings.Contains(lower, "opera"):
		browser = "Opera"
	case strings.Contains(lower, "firefox/") || strings.Contains(lower, "fxios/"):
		browser = "Firefox"
	case strings.Contains(lower, "chrome/") || strings.Contains(lower, "crios/"):
		browser = "Chrome"
	case strings.Contains(lower, "safari/"):
		browser = "Safari"
	case strings.Contains(lower, "curl/"):
		browser = "curl"
	}

	var osName string
	switch {
	case strings.Contains(lower, "iphone"):
		osName = "iPhone"
	case strings.Contains(lower, "ipad"):
		osName = "iPad"
	case strings.Contains(lower, "android"):
		osName = "Android"
	case strings.Contains(lower, "windows"):
		osName = "Windows"
	case strings.Contains(lower, "macintosh") || strings.Contains(lower, "mac os x"):
		osName = "macOS"
	case strings.Contains(lower, "cros"):
		osName = "ChromeOS"
	case strings.Contains(lower, "linux"):
		osName = "Linux"
	}

	switch {
	case browser != "" && osName != "":
		return browser + " / " + osName
	case browser != "":
		return browser
	default:
		return osName
	}
}

func newAdminAccountAuditLogDTOs(logs []models.OperationLog) []AdminAccountAuditLogDTO {
	items := make([]AdminAccountAuditLogDTO, 0, len(logs))
	for _, log := range logs {
		metadata := ResolveIPDisplayMetadata(log.IP)
		items = append(items, AdminAccountAuditLogDTO{
			OperationLog: log,
			Location:     metadata.Location,
			Carrier:      metadata.Carrier,
		})
	}
	return items
}

func normalizeAdminAccountRole(user models.User) string {
	if user.Role == models.UserRoleAdmin && user.Username == "admin" {
		return models.UserRoleSuperAdmin
	}
	if user.Role == "" {
		return models.UserRoleAdmin
	}
	return user.Role
}

func normalizeStoredAdminAccountRole(role string) string {
	role = strings.TrimSpace(role)
	if role == "" {
		return models.UserRoleAdmin
	}
	return role
}

func normalizeAdminAccountStatus(status string) string {
	status = strings.TrimSpace(status)
	if status == "" {
		return models.AdminAccountStatusEnabled
	}
	return status
}

func isValidAdminAccountStatus(status string) bool {
	switch status {
	case models.AdminAccountStatusEnabled,
		models.AdminAccountStatusDisabled,
		models.AdminAccountStatusLocked,
		models.AdminAccountStatusPending:
		return true
	default:
		return false
	}
}

func createAdminAccountOperationLog(tx *gorm.DB, ctx AdminAccountOperationContext, action, targetID, detail string) error {
	log := models.OperationLog{
		LogID:     uuid.New().String(),
		UserID:    strings.TrimSpace(ctx.UserID),
		Module:    "account",
		Action:    action,
		TargetID:  targetID,
		Detail:    detail,
		IP:        strings.TrimSpace(ctx.IP),
		UserAgent: strings.TrimSpace(ctx.UserAgent),
		Success:   true,
	}
	if log.UserID == "" {
		log.UserID = "system"
	}
	return tx.Create(&log).Error
}
