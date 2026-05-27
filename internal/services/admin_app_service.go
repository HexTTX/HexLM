package services

import (
	"time"

	"hexmlm/database/models"

	"gorm.io/gorm"
)

// AdminAppStats 描述应用列表统计数据。
type AdminAppStats struct {
	AppID       string
	UserCount   int64
	OnlineCount int64
}

// AdminAppDeleteBlockers 描述阻止删除应用的关联数据计数。
type AdminAppDeleteBlockers struct {
	UserCount  int64
	CardCount  int64
	OrderCount int64
}

// AdminAppService 管理后台应用 DB 访问。
type AdminAppService struct {
	db *gorm.DB
}

// NewAdminAppService 创建管理后台应用服务实例。允许注入 DB，便于测试；无参时使用默认 DB。
func NewAdminAppService(db ...*gorm.DB) *AdminAppService {
	selectedDB := selectServiceDB(db...)
	return &AdminAppService{db: selectedDB}
}

// CreateApp 创建应用。
func (s *AdminAppService) CreateApp(app *models.App) error {
	return s.db.Create(app).Error
}

// GetAppByID 按应用 ID 读取应用。
func (s *AdminAppService) GetAppByID(appID string) (*models.App, error) {
	var app models.App
	if err := s.db.Where("app_id = ?", appID).First(&app).Error; err != nil {
		return nil, err
	}
	return &app, nil
}

// GetAppForUser 读取当前管理员名下的应用。
func (s *AdminAppService) GetAppForUser(appID, userID string) (*models.App, error) {
	var app models.App
	if err := s.db.Where("app_id = ? AND user_id = ?", appID, userID).First(&app).Error; err != nil {
		return nil, err
	}
	return &app, nil
}

// AppExists 检查应用是否存在。
func (s *AdminAppService) AppExists(appID string) (bool, error) {
	var exists bool
	err := s.db.Model(&models.App{}).
		Select("COUNT(1) > 0").
		Where("app_id = ?", appID).
		Find(&exists).Error
	return exists, err
}

// ListAppsForUser 列出当前管理员的应用。
func (s *AdminAppService) ListAppsForUser(userID string) ([]models.App, error) {
	var apps []models.App
	if err := s.db.Where("user_id = ?", userID).Order("created_at desc").Find(&apps).Error; err != nil {
		return nil, err
	}
	return apps, nil
}

// GetAppStats 批量统计应用授权用户数和在线会话数。
func (s *AdminAppService) GetAppStats(appIDs []string, cutoff time.Time) ([]AdminAppStats, error) {
	var stats []AdminAppStats
	if len(appIDs) == 0 {
		return stats, nil
	}

	err := s.db.Raw(`
		SELECT
			l.app_id,
			COUNT(DISTINCT l.user_id) as user_count,
			COUNT(DISTINCT CASE
				WHEN s.status = ? AND s.last_heartbeat_at > ?
				THEN s.session_id
			END) as online_count
		FROM license_users l
		LEFT JOIN sessions s ON l.user_id = s.user_id AND l.app_id = s.app_id
		WHERE l.app_id IN ? AND l.deleted_at IS NULL
		GROUP BY l.app_id
	`, models.SessionStatusOnline, cutoff, appIDs).Scan(&stats).Error
	return stats, err
}

// GetOnlineCount 获取应用在线人数。
func (s *AdminAppService) GetOnlineCount(appID string, heartbeatInterval int) (int64, error) {
	if heartbeatInterval <= 0 {
		heartbeatInterval = 60
	}
	timeout := heartbeatInterval * 2
	cutoff := time.Now().Add(-time.Duration(timeout) * time.Second)

	var count int64
	err := s.db.Model(&models.Session{}).
		Where("app_id = ? AND status = ? AND last_heartbeat_at > ?",
			appID, models.SessionStatusOnline, cutoff).
		Count(&count).Error
	return count, err
}

// UpdateApp 更新应用字段。
func (s *AdminAppService) UpdateApp(app *models.App, updates map[string]interface{}) error {
	return s.db.Model(app).Updates(updates).Error
}

// SaveApp 保存应用。
func (s *AdminAppService) SaveApp(app *models.App) error {
	return s.db.Save(app).Error
}

// UpdateAppStatus 更新应用状态，返回影响行数。
func (s *AdminAppService) UpdateAppStatus(appID, userID, status string) (int64, error) {
	result := s.db.Model(&models.App{}).Where("app_id = ? AND user_id = ?", appID, userID).Update("status", status)
	return result.RowsAffected, result.Error
}

// CountDeleteBlockers 统计阻止删除应用的关联数据。
func (s *AdminAppService) CountDeleteBlockers(appID string) (AdminAppDeleteBlockers, error) {
	var blockers AdminAppDeleteBlockers
	if err := s.db.Model(&models.LicenseUser{}).Where("app_id = ?", appID).Count(&blockers.UserCount).Error; err != nil {
		return blockers, err
	}
	if err := s.db.Model(&models.Card{}).Where("app_id = ?", appID).Count(&blockers.CardCount).Error; err != nil {
		return blockers, err
	}
	if err := s.db.Model(&models.Order{}).Where("app_id = ?", appID).Count(&blockers.OrderCount).Error; err != nil {
		return blockers, err
	}
	return blockers, nil
}

// DeleteAppCascade 级联删除应用及其关联数据。
func (s *AdminAppService) DeleteAppCascade(app *models.App) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("app_id = ?", app.AppID).Delete(&models.UserStorage{}).Error; err != nil {
			return err
		}
		if err := tx.Where("app_id = ?", app.AppID).Delete(&models.AppVersion{}).Error; err != nil {
			return err
		}
		if err := tx.Where("app_id = ?", app.AppID).Delete(&models.Session{}).Error; err != nil {
			return err
		}
		if err := tx.Where("app_id = ?", app.AppID).Delete(&models.LicenseUser{}).Error; err != nil {
			return err
		}
		if err := tx.Where("app_id = ?", app.AppID).Delete(&models.Card{}).Error; err != nil {
			return err
		}
		if err := tx.Where("app_id = ?", app.AppID).Delete(&models.Product{}).Error; err != nil {
			return err
		}
		if err := tx.Where("app_id = ?", app.AppID).Delete(&models.Order{}).Error; err != nil {
			return err
		}
		if err := tx.Where("app_id = ?", app.AppID).Delete(&models.CloudConfig{}).Error; err != nil {
			return err
		}
		if err := tx.Where("app_id = ?", app.AppID).Delete(&models.Announcement{}).Error; err != nil {
			return err
		}
		if err := tx.Where("app_id = ?", app.AppID).Delete(&models.AnnouncementTask{}).Error; err != nil {
			return err
		}

		tx.Where("app_id = ?", app.AppID).Delete(&models.IPBlacklist{})
		tx.Where("app_id = ?", app.AppID).Delete(&models.UserBlacklist{})
		tx.Where("app_id = ?", app.AppID).Delete(&models.DeviceBlacklist{})
		tx.Where("app_id = ?", app.AppID).Delete(&models.Coupon{})
		tx.Where("app_id = ?", app.AppID).Delete(&models.UserCoupon{})
		tx.Where("app_id = ?", app.AppID).Delete(&models.InviteCode{})
		tx.Where("app_id = ?", app.AppID).Delete(&models.InviteRecord{})
		tx.Where("app_id = ?", app.AppID).Delete(&models.Device{})
		tx.Where("app_id = ?", app.AppID).Delete(&models.UserSecurityQuestion{})
		tx.Where("app_id = ?", app.AppID).Delete(&models.SecurityQuestionLog{})
		tx.Where("app_id = ?", app.AppID).Delete(&models.Notification{})
		tx.Where("app_id = ?", app.AppID).Delete(&models.EmailLog{})
		tx.Where("app_id = ?", app.AppID).Delete(&models.SMSLog{})
		tx.Where("app_id = ?", app.AppID).Delete(&models.CloudPushReceipt{})
		tx.Where("app_id = ?", app.AppID).Delete(&models.ErrorCodeMapping{})
		tx.Where("app_id = ?", app.AppID).Delete(&models.AgentAuditRecord{})
		tx.Where("app_id = ?", app.AppID).Delete(&models.SupplyOrder{})
		tx.Where("app_id = ?", app.AppID).Delete(&models.Refund{})
		tx.Where("app_id = ?", app.AppID).Delete(&models.Statistics{})
		tx.Where("app_id = ?", app.AppID).Delete(&models.LoginLog{})
		tx.Where("app_id = ?", app.AppID).Delete(&models.ScriptErrorLog{})
		tx.Where("app_id = ?", app.AppID).Delete(&models.RegisterLog{})
		tx.Where("app_id = ?", app.AppID).Delete(&models.AuthQueryLog{})
		tx.Where("app_id = ?", app.AppID).Delete(&models.TrialRecord{})
		tx.Where("app_id = ?", app.AppID).Delete(&models.ChangePasswordLog{})
		tx.Where("app_id = ?", app.AppID).Delete(&models.ForgetPasswordLog{})
		tx.Where("app_id = ?", app.AppID).Delete(&models.RechargeLog{})
		tx.Where("app_id = ?", app.AppID).Delete(&models.TransferLog{})
		tx.Where("app_id = ?", app.AppID).Delete(&models.BalanceLog{})
		tx.Where("app_id = ?", app.AppID).Delete(&models.OrderAuditLog{})
		tx.Where("app_id = ?", app.AppID).Delete(&models.VerificationCode{})
		tx.Where("app_id = ?", app.AppID).Delete(&models.OperationLog{})

		return tx.Delete(app).Error
	})
}

// CreateOperationLog 写入操作日志。
func (s *AdminAppService) CreateOperationLog(log *models.OperationLog) error {
	return s.db.Create(log).Error
}
