package services

import (
	"time"

	"hexlm/database/models"

	"gorm.io/gorm"
)

type AdminAccountAvatar struct {
	Seed     string `json:"seed"`
	Color    string `json:"color"`
	Initials string `json:"initials"`
}

type AdminAccountDTO struct {
	ID               string             `json:"id"`
	Username         string             `json:"username"`
	DisplayName      string             `json:"display_name"`
	Email            string             `json:"email"`
	Role             string             `json:"role"`
	Status           string             `json:"status"`
	EmailState       string             `json:"email_state"`
	ActiveSessions   int64              `json:"active_sessions"`
	CreatedAt        time.Time          `json:"created_at"`
	LastLoginAt      *time.Time         `json:"last_login_at"`
	LastChangedAt    time.Time          `json:"last_changed_at"`
	TwoFactorEnabled bool               `json:"two_factor_enabled"`
	PasswordState    string             `json:"password_state"`
	FailedLoginCount int                `json:"failed_login_count"`
	LockedReason     string             `json:"locked_reason"`
	LastSuccessLogin string             `json:"last_success_login"`
	LastFailedLogin  string             `json:"last_failed_login"`
	Note             string             `json:"note"`
	Avatar           AdminAccountAvatar `json:"avatar"`
}

type AdminAccountListResult struct {
	Total int64             `json:"total"`
	Items []AdminAccountDTO `json:"items"`
}

type AdminAccountService struct {
	db *gorm.DB
}

func NewAdminAccountService(db ...*gorm.DB) *AdminAccountService {
	return &AdminAccountService{db: selectServiceDB(db...)}
}

func (s *AdminAccountService) ListAccounts() (AdminAccountListResult, error) {
	var users []models.User
	if err := s.db.Order("created_at ASC, username ASC").Find(&users).Error; err != nil {
		return AdminAccountListResult{}, err
	}

	sessionCounts, err := s.countActiveSessionsByUser()
	if err != nil {
		return AdminAccountListResult{}, err
	}

	items := make([]AdminAccountDTO, 0, len(users))
	for _, user := range users {
		user.EnsureAvatarMetadata()
		items = append(items, newAdminAccountDTO(user, sessionCounts[user.UserID]))
	}

	return AdminAccountListResult{
		Total: int64(len(items)),
		Items: items,
	}, nil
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

func newAdminAccountDTO(user models.User, activeSessions int64) AdminAccountDTO {
	emailState := "missing"
	if user.Email != "" {
		emailState = "verified"
	}

	lastSuccessLogin := "无"
	if user.LastLoginAt != nil {
		lastSuccessLogin = user.LastLoginAt.Format("2006-01-02 15:04")
	}

	displayName := user.Username
	if user.Username == "admin" && user.Role == models.UserRoleAdmin {
		displayName = "系统管理员"
	}

	return AdminAccountDTO{
		ID:               user.UserID,
		Username:         user.Username,
		DisplayName:      displayName,
		Email:            user.Email,
		Role:             normalizeAdminAccountRole(user.Role),
		Status:           "enabled",
		EmailState:       emailState,
		ActiveSessions:   activeSessions,
		CreatedAt:        user.CreatedAt,
		LastLoginAt:      user.LastLoginAt,
		LastChangedAt:    user.UpdatedAt,
		TwoFactorEnabled: false,
		PasswordState:    "正常",
		FailedLoginCount: 0,
		LockedReason:     "无",
		LastSuccessLogin: lastSuccessLogin,
		LastFailedLogin:  "无",
		Note:             "",
		Avatar: AdminAccountAvatar{
			Seed:     user.AvatarSeed,
			Color:    user.AvatarColor,
			Initials: user.AvatarInitials,
		},
	}
}

func normalizeAdminAccountRole(role string) string {
	switch role {
	case models.UserRoleAdmin:
		return "super_admin"
	case models.UserRoleAgent:
		return "admin"
	default:
		return "admin"
	}
}
