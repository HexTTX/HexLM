package services

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"hexlm/database/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

var (
	ErrAdminAccountNotFound              = errors.New("admin account not found")
	ErrAdminAccountInvalidInput          = errors.New("invalid admin account input")
	ErrAdminAccountCannotDeleteSelf      = errors.New("cannot delete current admin account")
	ErrAdminAccountCannotDeleteLastAdmin = errors.New("cannot delete last login-capable admin account")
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

	items := make([]AdminAccountDTO, 0, len(users))
	for _, user := range users {
		user.EnsureAccountManagementMetadata()
		user.EnsureAvatarMetadata()
		items = append(items, newAdminAccountDTO(user, sessionCounts[user.UserID]))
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
	user.EnsureAccountManagementMetadata()
	user.EnsureAvatarMetadata()
	return newAdminAccountDTO(user, sessionCounts[user.UserID]), nil
}

func (s *AdminAccountService) CreateAccount(input AdminAccountCreateInput, ctx AdminAccountOperationContext) (AdminAccountDTO, error) {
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
		if err := tx.Create(&user).Error; err != nil {
			return err
		}
		return createAdminAccountOperationLog(tx, ctx, "create", user.UserID, fmt.Sprintf("创建账户: %s", user.Username))
	}); err != nil {
		return AdminAccountDTO{}, err
	}

	return s.GetAccount(user.UserID)
}

func (s *AdminAccountService) UpdateAccount(id string, input AdminAccountUpdateInput, ctx AdminAccountOperationContext) (AdminAccountDTO, error) {
	var user models.User
	if err := s.db.Where("user_id = ?", id).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return AdminAccountDTO{}, ErrAdminAccountNotFound
		}
		return AdminAccountDTO{}, err
	}

	if input.DisplayName != nil {
		user.DisplayName = strings.TrimSpace(*input.DisplayName)
	}
	if input.Email != nil {
		user.Email = strings.TrimSpace(*input.Email)
		user.EmailState = models.GenerateAdminAccountEmailState(user.Email)
	}
	if input.Role != nil {
		role := normalizeStoredAdminAccountRole(*input.Role)
		if !models.IsValidAdminAccountRole(role) {
			return AdminAccountDTO{}, fmt.Errorf("%w: invalid role", ErrAdminAccountInvalidInput)
		}
		user.Role = role
	}
	if input.Status != nil {
		status := normalizeAdminAccountStatus(*input.Status)
		if !isValidAdminAccountStatus(status) {
			return AdminAccountDTO{}, fmt.Errorf("%w: invalid status", ErrAdminAccountInvalidInput)
		}
		user.Status = status
	}
	if input.Note != nil {
		user.Note = strings.TrimSpace(*input.Note)
	}
	user.EnsureAccountManagementMetadata()

	if err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(&user).Error; err != nil {
			return err
		}
		return createAdminAccountOperationLog(tx, ctx, "update", user.UserID, fmt.Sprintf("更新账户: %s", user.Username))
	}); err != nil {
		return AdminAccountDTO{}, err
	}

	return s.GetAccount(user.UserID)
}

func (s *AdminAccountService) DeleteAccount(id, currentUserID string, ctx AdminAccountOperationContext) error {
	if id == currentUserID {
		return ErrAdminAccountCannotDeleteSelf
	}

	return s.db.Transaction(func(tx *gorm.DB) error {
		var user models.User
		if err := tx.Where("user_id = ?", id).First(&user).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrAdminAccountNotFound
			}
			return err
		}

		if models.IsLoginCapableAdminRole(user.Role) {
			var remaining int64
			if err := tx.Model(&models.User{}).
				Where("user_id <> ? AND role IN ?", id, []string{models.UserRoleAdmin, models.UserRoleSuperAdmin}).
				Count(&remaining).Error; err != nil {
				return err
			}
			if remaining == 0 {
				return ErrAdminAccountCannotDeleteLastAdmin
			}
		}

		if err := tx.Delete(&user).Error; err != nil {
			return err
		}
		return createAdminAccountOperationLog(tx, ctx, "delete", user.UserID, fmt.Sprintf("删除账户: %s", user.Username))
	})
}

func (s *AdminAccountService) CreateOperationLog(log *models.OperationLog) error {
	if log.LogID == "" {
		log.LogID = uuid.New().String()
	}
	return s.db.Create(log).Error
}

func (s *AdminAccountService) findAccount(id string) (models.User, error) {
	var user models.User
	if err := s.db.Where("user_id = ?", id).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return models.User{}, ErrAdminAccountNotFound
		}
		return models.User{}, err
	}
	return user, nil
}

func (s *AdminAccountService) countActiveSessionsByUser() (map[string]int64, error) {
	type sessionCount struct {
		UserID string
		Count  int64
	}

	var rows []sessionCount
	if err := s.db.Model(&models.Session{}).
		Select("user_id, COUNT(*) AS count").
		Where("status = ?", models.SessionStatusOnline).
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

func applyAdminAccountFilters(query *gorm.DB, filters AdminAccountListFilters) *gorm.DB {
	if keyword := strings.TrimSpace(filters.Keyword); keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where("username LIKE ? OR display_name LIKE ? OR email LIKE ?", like, like, like)
	}

	if status := normalizeAdminAccountStatus(filters.Status); status != "" && status != "all" {
		query = query.Where("status = ?", status)
	}

	if role := normalizeStoredAdminAccountRole(filters.Role); role != "" && role != "all" {
		if role == models.UserRoleSuperAdmin {
			query = query.Where("role = ? OR (role = ? AND username = ?)", models.UserRoleSuperAdmin, models.UserRoleAdmin, "admin")
		} else {
			query = query.Where("role = ?", role)
		}
	}

	return query
}

func newAdminAccountDTO(user models.User, activeSessions int64) AdminAccountDTO {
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
		passwordState = "需重置"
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
		TwoFactorEnabled:    false,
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
