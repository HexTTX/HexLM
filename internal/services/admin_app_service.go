package services

import (
	"errors"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

var ErrInvalidAppSort = errors.New("invalid app sort order")

type AppSortOrder struct {
	AppID     string
	SortOrder int
}

var (
	ErrInvalidShopAlias = errors.New("invalid shop alias")
	ErrShopAliasTaken   = errors.New("shop alias already taken")
)

// AdminAppStats 描述应用列表统计数据。
type AdminAppStats struct {
	AppID       string
	UserCount   int64
	OnlineCount int64
}

type adminAppLatestVersion struct {
	AppID   string
	Version string
}

// AdminAppDeleteBlockers 描述阻止删除应用的关联数据计数。
type AdminAppDeleteBlockers struct {
	UserCount  int64
	CardCount  int64
	OrderCount int64
}

// AdminAppDeleteSummary 描述强制删除应用后的影响范围。
type AdminAppDeleteSummary struct {
	AppID      string `json:"app_id"`
	AppName    string `json:"app_name"`
	UserCount  int64  `json:"user_count"`
	CardCount  int64  `json:"card_count"`
	OrderCount int64  `json:"order_count"`
}

// AdminAppService 管理后台应用 DB 访问。
type AdminAppService struct {
	db                 *gorm.DB
	fileCleanupService *AppFileCleanupService
}

// NewAdminAppService 创建管理后台应用服务实例。允许注入 DB，便于测试；无参时使用默认 DB。
func NewAdminAppService(db ...*gorm.DB) *AdminAppService {
	selectedDB := selectServiceDB(db...)
	return &AdminAppService{
		db:                 selectedDB,
		fileCleanupService: NewAppFileCleanupService(selectedDB),
	}
}

// CreateApp 创建应用。
func (s *AdminAppService) CreateApp(app *models.App) error {
	// 新应用追加到当前管理员列表末尾（sort_order = 当前最大 + 1），
	// 保证按创建顺序显示而不是插入到列表顶部。
	var maxSortOrder int
	if err := s.db.Model(&models.App{}).
		Where("user_id = ?", app.UserID).
		Select("COALESCE(MAX(sort_order), 0)").
		Scan(&maxSortOrder).Error; err != nil {
		return err
	}
	app.SortOrder = maxSortOrder + 1

	if err := s.db.Create(app).Error; err != nil {
		return err
	}
	link, err := NewShopLinkService(s.db).EnsureDefaultAdminLink(app.AppID, app.UserID)
	if err != nil {
		return err
	}
	app.ShopKey = &link.PublicCode
	return nil
}

// GetAppByID 按应用 ID 读取应用。
func (s *AdminAppService) GetAppByID(appID string) (*models.App, error) {
	var app models.App
	if err := s.db.Where("app_id = ?", appID).First(&app).Error; err != nil {
		return nil, err
	}
	if err := s.ensureShopKey(&app); err != nil {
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
	if err := s.ensureShopKey(&app); err != nil {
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
	if err := s.db.Where("user_id = ?", userID).Order("sort_order asc, created_at desc").Find(&apps).Error; err != nil {
		return nil, err
	}
	if err := s.applyLatestVersions(apps); err != nil {
		return nil, err
	}
	for i := range apps {
		if err := s.ensureShopKey(&apps[i]); err != nil {
			return nil, err
		}
	}
	return apps, nil
}

// SortApps updates the persisted display order for all requested apps.
func (s *AdminAppService) SortApps(userID string, orders []AppSortOrder) error {
	if userID == "" || len(orders) == 0 {
		return ErrInvalidAppSort
	}

	seen := make(map[string]struct{}, len(orders))
	return s.db.Transaction(func(tx *gorm.DB) error {
		for _, order := range orders {
			if order.AppID == "" {
				return ErrInvalidAppSort
			}
			if _, exists := seen[order.AppID]; exists {
				return ErrInvalidAppSort
			}
			seen[order.AppID] = struct{}{}

			result := tx.Model(&models.App{}).
				Where("app_id = ? AND user_id = ?", order.AppID, userID).
				Update("sort_order", order.SortOrder)
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected != 1 {
				return ErrInvalidAppSort
			}
		}
		return nil
	})
}

func (s *AdminAppService) applyLatestVersions(apps []models.App) error {
	if len(apps) == 0 {
		return nil
	}

	appIDs := make([]string, 0, len(apps))
	for _, app := range apps {
		appIDs = append(appIDs, app.AppID)
	}

	var latestVersions []adminAppLatestVersion
	if err := s.db.Model(&models.AppVersion{}).
		Select("app_id, version").
		Where("app_id IN ? AND status = ?", appIDs, models.AppVersionStatusActive).
		Order("app_id ASC, version_code DESC, sort_order DESC, created_at DESC").
		Find(&latestVersions).Error; err != nil {
		return err
	}

	versionByAppID := make(map[string]string, len(latestVersions))
	for _, item := range latestVersions {
		if _, exists := versionByAppID[item.AppID]; !exists {
			versionByAppID[item.AppID] = item.Version
		}
	}

	for i := range apps {
		if version, ok := versionByAppID[apps[i].AppID]; ok && version != "" {
			apps[i].Version = version
		}
	}

	return nil
}

func (s *AdminAppService) ensureShopKey(app *models.App) error {
	link, err := NewShopLinkService(s.db).EnsureDefaultAdminLink(app.AppID, app.UserID)
	if err != nil {
		return err
	}
	app.ShopKey = &link.PublicCode
	if link.LegacyCode != nil && *link.LegacyCode != "" {
		app.LegacyShopKey = link.LegacyCode
	}
	return nil
}

func (s *AdminAppService) RegenerateShopKey(appID, userID string) (*models.App, error) {
	var app models.App
	if err := s.db.Where("app_id = ? AND user_id = ?", appID, userID).First(&app).Error; err != nil {
		return nil, gorm.ErrRecordNotFound
	}
	if _, err := NewShopLinkService(s.db).RegenerateDefaultAdminLink(appID, userID); err != nil {
		return nil, err
	}
	return s.GetAppForUser(appID, userID)
}

func (s *AdminAppService) UpdateShopPublicCode(appID, userID, publicCode string) (*models.App, error) {
	if _, err := NewShopLinkService(s.db).UpdateDefaultAdminPublicCode(appID, userID, publicCode); err != nil {
		return nil, err
	}
	return s.GetAppForUser(appID, userID)
}

func isLegacyShopKey(shopKey string) bool {
	if len(shopKey) != 32 {
		return false
	}
	for _, ch := range shopKey {
		if (ch < '0' || ch > '9') && (ch < 'a' || ch > 'f') {
			return false
		}
	}
	return true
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

func deleteAppLinkedRecords(tx *gorm.DB, appID string) error {
	if tx.Migrator().HasTable(&models.LicenseUser{}) {
		if err := lockLicenseUsersBeforeSessionMutation(tx, "app_id = ?", appID); err != nil {
			return err
		}
	}

	modelsToDelete := []interface{}{
		&models.UserStorage{},
		&models.AppVersion{},
		&models.Session{},
		&models.LicenseUser{},
		&models.Card{},
		&models.Product{},
		&models.Order{},
		&models.CloudConfig{},
		&models.CloudConfigKeyReconciliationCase{},
		&models.Announcement{},
		&models.AnnouncementTask{},
		&models.AnnouncementReceipt{},
		&models.BillingOperation{},
		&models.IPBlacklist{},
		&models.UserBlacklist{},
		&models.DeviceBlacklist{},
		&models.ClientConfigNonce{},
		&models.Coupon{},
		&models.UserCoupon{},
		&models.InviteCode{},
		&models.InviteRecord{},
		&models.Device{},
		&models.UserSecurityQuestion{},
		&models.SecurityQuestionLog{},
		&models.Notification{},
		&models.EmailLog{},
		&models.SMSLog{},
		&models.CloudPushReceipt{},
		&models.CloudFunction{},
		&models.CloudFunctionTriggerReconciliationCase{},
		&models.CloudPush{},
		&models.CloudStorage{},
		&models.Promotion{},
		&models.ShopLink{},
		&models.ErrorCodeMapping{},
		&models.AgentAuditRecord{},
		&models.SupplyOrder{},
		&models.Refund{},
		&models.Statistics{},
		&models.LoginLog{},
		&models.ScriptErrorLog{},
		&models.RegisterLog{},
		&models.AuthQueryLog{},
		&models.TrialRecord{},
		&models.ChangePasswordLog{},
		&models.ForgetPasswordLog{},
		&models.RechargeLog{},
		&models.TransferLog{},
		&models.BalanceLog{},
		&models.ActivationLog{},
		&models.UnbindLog{},
		&models.CompensationRecord{},
		&models.SalesRecord{},
		&models.OrderAuditLog{},
		&models.VerificationCode{},
		&models.OperationLog{},
	}

	for _, model := range modelsToDelete {
		if !tx.Migrator().HasTable(model) {
			continue
		}
		if err := tx.Where("app_id = ?", appID).Delete(model).Error; err != nil {
			return err
		}
	}
	return nil
}

// DeleteAppCascade 级联删除应用及其关联数据。
func (s *AdminAppService) DeleteAppCascade(app *models.App) error {
	if err := s.deleteAppCascadeTransaction(app); err != nil {
		return err
	}
	s.processAppFileCleanupTasksAfterCommit(app.AppID)
	return nil
}

// ProcessAppFileCleanupTasks performs the immediate post-commit cleanup attempt.
func (s *AdminAppService) ProcessAppFileCleanupTasks(appID string) error {
	return s.fileCleanupService.ProcessTasksForApp(appID)
}

func (s *AdminAppService) processAppFileCleanupTasksAfterCommit(appID string) {
	if err := s.ProcessAppFileCleanupTasks(appID); err != nil && kit.Logger != nil {
		kit.Logger.Warn("application file cleanup execution failed after deletion commit; scheduler will retry",
			zap.String("app_id", appID),
			zap.Error(err),
		)
	}
}

// ForceDeleteAppCascade 强制删除应用及关联数据，并返回核心阻断数据摘要。
func (s *AdminAppService) ForceDeleteAppCascade(app *models.App) (AdminAppDeleteSummary, error) {
	blockers, err := s.CountDeleteBlockers(app.AppID)
	if err != nil {
		return AdminAppDeleteSummary{}, err
	}

	summary := AdminAppDeleteSummary{
		AppID:      app.AppID,
		AppName:    app.Name,
		UserCount:  blockers.UserCount,
		CardCount:  blockers.CardCount,
		OrderCount: blockers.OrderCount,
	}
	err = s.deleteAppCascadeTransaction(app)
	if err != nil {
		return AdminAppDeleteSummary{}, err
	}
	s.processAppFileCleanupTasksAfterCommit(app.AppID)
	return summary, nil
}

func (s *AdminAppService) deleteAppCascadeTransaction(app *models.App) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := deleteAppLinkedRecords(tx, app.AppID); err != nil {
			return err
		}
		if _, err := s.fileCleanupService.CreateTasks(tx, app.AppID); err != nil {
			return err
		}
		return tx.Delete(app).Error
	})
}

// CreateOperationLog 写入操作日志。
func (s *AdminAppService) CreateOperationLog(log *models.OperationLog) error {
	return s.db.Create(log).Error
}
