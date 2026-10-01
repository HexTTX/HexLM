package services

import (
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"gorm.io/gorm"
)

// Enterprise admin user names are 2 to 32 characters without spaces.
const (
	minOrgAdminNameRunes = 2
	maxOrgAdminNameRunes = 32
)

// Errors of enterprise admin accounts.
var (
	ErrOrgAdminNotFound    = errors.New("enterprise admin account not found")
	ErrOrgAdminNameInvalid = errors.New("enterprise admin user name is invalid")
	ErrOrgAdminNameTaken   = errors.New("console user name is already used")
	ErrOrgAdminStatus      = errors.New("enterprise admin status must be enabled or disabled")
)

// OrgAdminView is an enterprise admin account as the owner sees it.
type OrgAdminView struct {
	ID          string     `json:"id"`
	Username    string     `json:"username"`
	Status      string     `json:"status"`
	CreatedAt   time.Time  `json:"created_at"`
	LastLoginAt *time.Time `json:"last_login_at"`
}

func orgAdminView(user models.User) OrgAdminView {
	status := user.Status
	if status == "" {
		status = models.AdminAccountStatusEnabled
	}
	return OrgAdminView{ID: user.UserID, Username: user.Username, Status: status, CreatedAt: user.CreatedAt, LastLoginAt: user.LastLoginAt}
}

// orgAdmins selects the enterprise admin accounts of one organization.
func orgAdmins(db *gorm.DB, orgID string) *gorm.DB {
	return db.Model(&models.User{}).Where("role = ? AND organization_id = ?", models.UserRoleOrgAdmin, orgID)
}

// Admins lists the organization's enterprise admin accounts, oldest first.
func (s *OrganizationService) Admins(appID, orgID string) ([]OrgAdminView, error) {
	if _, err := s.Get(appID, orgID); err != nil {
		return nil, err
	}
	var users []models.User
	if err := orgAdmins(s.db, orgID).Order("created_at").Order("username").Find(&users).Error; err != nil {
		return nil, err
	}
	views := make([]OrgAdminView, 0, len(users))
	for _, user := range users {
		views = append(views, orgAdminView(user))
	}
	return views, nil
}

func normalizeOrgAdminName(username string) (string, error) {
	username = strings.TrimSpace(username)
	count := utf8.RuneCountInString(username)
	if count < minOrgAdminNameRunes || count > maxOrgAdminNameRunes {
		return "", ErrOrgAdminNameInvalid
	}
	for _, r := range username {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return "", ErrOrgAdminNameInvalid
		}
	}
	return username, nil
}

// orgAdminNameFree checks a console user name against every admin account, deleted ones included
// since the name stays reserved by the unique index, and every agent.
func orgAdminNameFree(tx *gorm.DB, username string) error {
	var users, agents int64
	if err := tx.Unscoped().Model(&models.User{}).Where("username = ?", username).Count(&users).Error; err != nil {
		return err
	}
	if err := tx.Model(&models.Agent{}).Where("username = ?", username).Count(&agents).Error; err != nil {
		return err
	}
	if users+agents > 0 {
		return ErrOrgAdminNameTaken
	}
	return nil
}

// CreateAdmin opens an enterprise admin account for the organization with a generated password,
// which is returned this once.
func (s *OrganizationService) CreateAdmin(appID, orgID, username string, now time.Time) (*OrgAdminView, string, error) {
	username, err := normalizeOrgAdminName(username)
	if err != nil {
		return nil, "", err
	}
	password, err := kit.GenerateAccountPassword()
	if err != nil {
		return nil, "", err
	}
	hash, err := NewAuthService(s.db).HashPassword(password)
	if err != nil {
		return nil, "", err
	}
	org := orgID
	user := models.User{
		Username: username, PasswordHash: hash, Role: models.UserRoleOrgAdmin, Status: models.AdminAccountStatusEnabled,
		OrganizationID: &org, PasswordChangedAt: &now, CreatedAt: now, UpdatedAt: now,
	}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if _, err := getOrganizationInTx(tx, appID, orgID); err != nil {
			return err
		}
		if err := orgAdminNameFree(tx, username); err != nil {
			return err
		}
		return tx.Create(&user).Error
	})
	if err != nil {
		return nil, "", err
	}
	view := orgAdminView(user)
	return &view, password, nil
}

// orgAdminInTx returns one enterprise admin account of the organization.
func orgAdminInTx(tx *gorm.DB, appID, orgID, adminID string) (*models.User, error) {
	if _, err := getOrganizationInTx(tx, appID, orgID); err != nil {
		return nil, err
	}
	var user models.User
	err := orgAdmins(tx, orgID).Where("user_id = ?", adminID).Take(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrOrgAdminNotFound
	}
	if err != nil {
		return nil, err
	}
	return &user, nil
}

// endOrgAdminSessionsTx signs the accounts out of the console.
func endOrgAdminSessionsTx(tx *gorm.DB, adminIDs []string) error {
	return tx.Model(&models.Session{}).
		Where("app_id = ? AND user_id IN ? AND status = ?", models.AdminConsoleAppID, adminIDs, models.SessionStatusOnline).
		Update("status", models.SessionStatusOffline).Error
}

// ResetAdminPassword gives an enterprise admin account a new generated password, returned this
// once, and signs it out of the console.
func (s *OrganizationService) ResetAdminPassword(appID, orgID, adminID string, now time.Time) (string, error) {
	password, err := kit.GenerateAccountPassword()
	if err != nil {
		return "", err
	}
	hash, err := NewAuthService(s.db).HashPassword(password)
	if err != nil {
		return "", err
	}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		user, err := orgAdminInTx(tx, appID, orgID, adminID)
		if err != nil {
			return err
		}
		if err := tx.Model(&models.User{}).Where("user_id = ?", user.UserID).Updates(map[string]any{
			"password_hash": hash, "password_changed_at": now, "failed_login_count": 0, "updated_at": now,
		}).Error; err != nil {
			return err
		}
		return endOrgAdminSessionsTx(tx, []string{user.UserID})
	})
	if err != nil {
		return "", err
	}
	core.RefreshAdminCache(adminID)
	return password, nil
}

// SetAdminStatus enables or disables an enterprise admin account; disabling signs it out.
func (s *OrganizationService) SetAdminStatus(appID, orgID, adminID, status string, now time.Time) error {
	if status != models.AdminAccountStatusEnabled && status != models.AdminAccountStatusDisabled {
		return ErrOrgAdminStatus
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		user, err := orgAdminInTx(tx, appID, orgID, adminID)
		if err != nil {
			return err
		}
		if err := tx.Model(&models.User{}).Where("user_id = ?", user.UserID).
			Updates(map[string]any{"status": status, "updated_at": now}).Error; err != nil {
			return err
		}
		if status == models.AdminAccountStatusDisabled {
			return endOrgAdminSessionsTx(tx, []string{user.UserID})
		}
		return nil
	})
	if err != nil {
		return err
	}
	core.RefreshAdminCache(adminID)
	return nil
}

// DeleteAdmin removes an enterprise admin account and signs it out. The operation log keeps what it
// did; its user name stays taken.
func (s *OrganizationService) DeleteAdmin(appID, orgID, adminID string) error {
	err := s.db.Transaction(func(tx *gorm.DB) error {
		user, err := orgAdminInTx(tx, appID, orgID, adminID)
		if err != nil {
			return err
		}
		_, err = deleteOrgAdminsTx(tx, tx.Model(&models.Organization{}).Select("organization_id").Where("organization_id = ?", orgID), user.UserID)
		return err
	})
	if err != nil {
		return err
	}
	core.RefreshAdminCache(adminID)
	return nil
}

// deleteOrgAdminsTx removes the enterprise admin accounts of the organizations the query selects,
// or only the accounts named, with their console sessions, and returns their IDs.
func deleteOrgAdminsTx(tx *gorm.DB, orgs *gorm.DB, only ...string) ([]string, error) {
	query := tx.Model(&models.User{}).Where("role = ? AND organization_id IN (?)", models.UserRoleOrgAdmin, orgs)
	if len(only) > 0 {
		query = query.Where("user_id IN ?", only)
	}
	var ids []string
	if err := query.Pluck("user_id", &ids).Error; err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, nil
	}
	if err := endOrgAdminSessionsTx(tx, ids); err != nil {
		return nil, err
	}
	if err := tx.Where("user_id IN ?", ids).Delete(&models.User{}).Error; err != nil {
		return nil, err
	}
	return ids, nil
}
