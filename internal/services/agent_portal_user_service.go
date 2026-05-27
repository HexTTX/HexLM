package services

import (
	"errors"
	"time"

	"hexmlm/database/models"
	"hexmlm/internal/kit"

	"gorm.io/gorm"
)

var (
	ErrAgentPortalUserNotFound      = errors.New("agent portal user not found")
	ErrAgentPortalUserConflict      = errors.New("agent portal user conflict")
	ErrAgentPortalUserForbidden     = errors.New("agent portal user forbidden")
	ErrAgentPortalUserUnknownAction = errors.New("agent portal user unknown action")
)

// AgentPortalUserFilters 是代理门户终端用户列表过滤条件。
type AgentPortalUserFilters struct {
	Status  string
	Keyword string
}

// AgentPortalUserListResult 是代理门户终端用户列表查询结果。
type AgentPortalUserListResult struct {
	Total int64
	Items []models.LicenseUser
}

// AgentPortalBatchUserUpdateRequest 是代理门户终端用户批量操作请求。
type AgentPortalBatchUserUpdateRequest struct {
	Action  string
	UserIDs []string
	Value   int
}

// AgentPortalUserService 管理代理门户终端用户 DB 访问。
type AgentPortalUserService struct {
	db *gorm.DB
}

// NewAgentPortalUserService 创建代理门户终端用户服务实例。允许注入 DB，便于测试；无参时使用默认 DB。
func NewAgentPortalUserService(db ...*gorm.DB) *AgentPortalUserService {
	selectedDB := selectServiceDB(db...)
	return &AgentPortalUserService{db: selectedDB}
}

// ListUsers 获取代理终端用户列表。
func (s *AgentPortalUserService) ListUsers(agentID string, appIDs []string, filters AgentPortalUserFilters, page, pageSize int) (*AgentPortalUserListResult, error) {
	if len(appIDs) == 0 {
		return &AgentPortalUserListResult{Items: []models.LicenseUser{}}, nil
	}

	query := s.db.Model(&models.LicenseUser{}).
		Where("license_users.agent_id = ? AND license_users.app_id IN ?", agentID, appIDs)
	query = applyAgentPortalUserStatusFilter(query, filters.Status)

	if filters.Keyword != "" {
		keyword := kit.SanitizeSearchKeyword(filters.Keyword)
		if keyword != "" {
			query = query.Where("license_users.username LIKE ? OR license_users.email LIKE ?", "%"+keyword+"%", "%"+keyword+"%")
		}
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, err
	}

	var users []models.LicenseUser
	if err := query.Order("license_users.created_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&users).Error; err != nil {
		return nil, err
	}

	return &AgentPortalUserListResult{Total: total, Items: users}, nil
}

// CreateUser 创建代理终端用户。
func (s *AgentPortalUserService) CreateUser(user models.LicenseUser) (*models.LicenseUser, error) {
	var count int64
	if err := s.db.Model(&models.LicenseUser{}).
		Where("app_id = ? AND username = ?", user.AppID, user.Username).
		Count(&count).Error; err != nil {
		return nil, err
	}
	if count > 0 {
		return nil, ErrAgentPortalUserConflict
	}

	if err := s.db.Create(&user).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

// GetUser 获取代理名下单个终端用户。
func (s *AgentPortalUserService) GetUser(agentID, userID string) (*models.LicenseUser, error) {
	var user models.LicenseUser
	if err := s.db.Where("user_id = ? AND agent_id = ?", userID, agentID).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrAgentPortalUserNotFound
		}
		return nil, err
	}
	return &user, nil
}

// UpdateUser 更新代理终端用户。
func (s *AgentPortalUserService) UpdateUser(agentID, userID string, updates map[string]interface{}) (*models.LicenseUser, error) {
	user, err := s.GetUser(agentID, userID)
	if err != nil {
		return nil, err
	}
	if len(updates) == 0 {
		return user, nil
	}
	if err := s.db.Model(user).Updates(updates).Error; err != nil {
		return nil, err
	}
	return s.GetUser(agentID, userID)
}

// DeleteUser 删除代理终端用户及其会话 / 云存储。
func (s *AgentPortalUserService) DeleteUser(agentID, userID string) error {
	user, err := s.GetUser(agentID, userID)
	if err != nil {
		return err
	}

	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ?", user.UserID).Delete(&models.Session{}).Error; err != nil {
			return err
		}
		if err := tx.Where("license_user_id = ?", user.UserID).Delete(&models.UserStorage{}).Error; err != nil {
			return err
		}
		return tx.Delete(user).Error
	})
}

// BatchUpdateUsers 批量操作代理终端用户。
func (s *AgentPortalUserService) BatchUpdateUsers(agentID string, appIDs []string, req AgentPortalBatchUserUpdateRequest) error {
	if err := s.ensureUsersInScope(agentID, appIDs, req.UserIDs); err != nil {
		return err
	}

	switch req.Action {
	case "ban":
		return s.updateUsersStatus(agentID, req.UserIDs, models.UserStatusBanned)
	case "unban":
		return s.updateUsersStatus(agentID, req.UserIDs, models.UserStatusActive)
	case "freeze":
		return s.updateUsersStatus(agentID, req.UserIDs, models.UserStatusFrozen)
	case "unfreeze":
		return s.updateUsersStatus(agentID, req.UserIDs, models.UserStatusActive)
	case "delete":
		return s.deleteUsers(agentID, req.UserIDs)
	case "deduct_time":
		return s.db.Model(&models.LicenseUser{}).
			Where("user_id IN ? AND agent_id = ?", req.UserIDs, agentID).
			Update("balance_time", gorm.Expr("CASE WHEN balance_time - ? < 0 THEN 0 ELSE balance_time - ? END", req.Value, req.Value)).Error
	case "add_time":
		return s.db.Model(&models.LicenseUser{}).
			Where("user_id IN ? AND agent_id = ?", req.UserIDs, agentID).
			Update("balance_time", gorm.Expr("balance_time + ?", req.Value)).Error
	case "deduct_points":
		return s.db.Model(&models.LicenseUser{}).
			Where("user_id IN ? AND agent_id = ?", req.UserIDs, agentID).
			Update("balance_points", gorm.Expr("CASE WHEN balance_points - ? < 0 THEN 0 ELSE balance_points - ? END", req.Value, req.Value)).Error
	case "add_points":
		return s.db.Model(&models.LicenseUser{}).
			Where("user_id IN ? AND agent_id = ?", req.UserIDs, agentID).
			Update("balance_points", gorm.Expr("balance_points + ?", req.Value)).Error
	default:
		return ErrAgentPortalUserUnknownAction
	}
}

// UpdatePasswordHash 更新代理终端用户密码 hash。
func (s *AgentPortalUserService) UpdatePasswordHash(agentID, userID, passwordHash string) error {
	user, err := s.GetUser(agentID, userID)
	if err != nil {
		return err
	}
	return s.db.Model(user).Update("password_hash", passwordHash).Error
}

// SetManualResetCode 写入代理终端用户手动重置码。
func (s *AgentPortalUserService) SetManualResetCode(agentID, userID, code string, expiresAt time.Time) error {
	user, err := s.GetUser(agentID, userID)
	if err != nil {
		return err
	}
	return s.db.Model(user).Updates(map[string]interface{}{
		"pending_verify_code":    "MANUAL:" + code,
		"pending_verify_expires": expiresAt,
		"reset_fail_count":       0,
		"reset_locked_until":     nil,
	}).Error
}

func (s *AgentPortalUserService) ensureUsersInScope(agentID string, appIDs []string, userIDs []string) error {
	if len(userIDs) == 0 || len(appIDs) == 0 {
		return ErrAgentPortalUserForbidden
	}

	var validCount int64
	if err := s.db.Model(&models.LicenseUser{}).
		Where("user_id IN ? AND agent_id = ? AND app_id IN ?", userIDs, agentID, appIDs).
		Count(&validCount).Error; err != nil {
		return err
	}
	if validCount != int64(len(userIDs)) {
		return ErrAgentPortalUserForbidden
	}
	return nil
}

func (s *AgentPortalUserService) updateUsersStatus(agentID string, userIDs []string, status string) error {
	return s.db.Model(&models.LicenseUser{}).
		Where("user_id IN ? AND agent_id = ?", userIDs, agentID).
		Update("status", status).Error
}

func (s *AgentPortalUserService) deleteUsers(agentID string, userIDs []string) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id IN ?", userIDs).Delete(&models.Session{}).Error; err != nil {
			return err
		}
		if err := tx.Where("license_user_id IN ?", userIDs).Delete(&models.UserStorage{}).Error; err != nil {
			return err
		}
		return tx.Where("user_id IN ? AND agent_id = ?", userIDs, agentID).Delete(&models.LicenseUser{}).Error
	})
}

func agentPortalUserExpiredCondition() string {
	return "(apps.billing_mode = 'points' AND license_users.balance_points <= 0) OR (apps.billing_mode <> 'points' AND license_users.balance_time <= 0)"
}

func applyAgentPortalUserStatusFilter(query *gorm.DB, status string) *gorm.DB {
	if status == "" || status == "all" {
		return query.Where("license_users.status != ?", models.UserStatusHidden)
	}

	switch status {
	case models.UserStatusActive:
		return query.
			Joins("JOIN apps ON apps.app_id = license_users.app_id").
			Where("license_users.status = ? AND NOT ("+agentPortalUserExpiredCondition()+")", models.UserStatusActive)
	case models.UserStatusExpired:
		return query.
			Joins("JOIN apps ON apps.app_id = license_users.app_id").
			Where("license_users.status = ? OR (license_users.status = ? AND ("+agentPortalUserExpiredCondition()+"))", models.UserStatusExpired, models.UserStatusActive)
	default:
		return query.Where("license_users.status = ?", status)
	}
}
