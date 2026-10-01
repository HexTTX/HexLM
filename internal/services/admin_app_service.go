/******************************************************************************
 *  File: internal/services/admin_app_service.go
 *  Description: Business service for admin / application / service, providing AdminAppService and related types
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
	"errors"
	"fmt"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/termsession"

	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrInvalidAppSort = errors.New("invalid app sort order")

type AppSortOrder struct {
	AppID     string
	SortOrder int
}

var (
	ErrInvalidShopAlias    = errors.New("invalid shop alias")
	ErrShopAliasTaken      = errors.New("shop alias already taken")
	ErrAppDeleteInProgress = errors.New("another deletion of the application is in progress")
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

// AdminAppDeleteBlockers counts what keeps a line from being deleted right now: another
// deletion of the same line still holding its lifecycle claim.
type AdminAppDeleteBlockers struct {
	ActiveClaimCount int64 `json:"active_claim_count"`
}

// Total is the number of blockers.
func (b AdminAppDeleteBlockers) Total() int64 {
	return b.ActiveClaimCount
}

// AppDeleteConflictError preserves typed conflict handling for the API
// while keeping the public payload limited to aggregate blocker counts.
type AppDeleteConflictError struct {
	Blockers AdminAppDeleteBlockers
}

func (e *AppDeleteConflictError) Error() string {
	return fmt.Sprintf("%v: %d blockers", ErrAppDeleteInProgress, e.Blockers.Total())
}

func (e *AppDeleteConflictError) Unwrap() error {
	return ErrAppDeleteInProgress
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

// WithContext returns an immutable request-scoped service instance.
func (s *AdminAppService) WithContext(ctx context.Context) *AdminAppService {
	if ctx == nil {
		return s
	}
	scoped := *s
	scoped.db = s.db.WithContext(ctx)
	return &scoped
}

// CreateApp 创建应用。
func (s *AdminAppService) CreateApp(app *models.App) error {
	// 新应用追加到当前管理员列表末尾（sort_order = 当前最大 + 1），
	// 保证按创建顺序显示而不是插入到列表顶部。
	var maxSortOrder int
	if err := s.db.Model(&models.App{}).
		Where(serviceUserIDScope, app.UserID).
		Select("COALESCE(MAX(sort_order), 0)").
		Scan(&maxSortOrder).Error; err != nil {
		return err
	}
	app.SortOrder = maxSortOrder + 1

	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(app).Error; err != nil {
			return err
		}
		link, err := NewShopLinkService(tx).EnsureDefaultAdminLink(app.AppID, app.UserID)
		if err != nil {
			return err
		}
		app.ShopKey = &link.PublicCode
		return nil
	})
}

// GetAppByID 按应用 ID 读取应用。
func (s *AdminAppService) GetAppByID(appID string) (*models.App, error) {
	var app models.App
	if err := s.db.Where(serviceAppIDScope, appID).First(&app).Error; err != nil {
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
	if err := s.db.Where(serviceAppUserScope, appID, userID).First(&app).Error; err != nil {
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
		Where(serviceAppIDScope, appID).
		Find(&exists).Error
	return exists, err
}

// ListAppsForUser 列出当前管理员的应用。
func (s *AdminAppService) ListAppsForUser(userID string) ([]models.App, error) {
	var apps []models.App
	if err := s.db.Where(serviceUserIDScope, userID).Order("sort_order asc, created_at desc").Find(&apps).Error; err != nil {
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
func (s *AdminAppService) SortApps(userID string, orders []AppSortOrder) error { // NOSONAR: each update remains in one transaction to preserve ordering guarantees.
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
				Where(serviceAppUserScope, order.AppID, userID).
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
	if err := s.db.Model(&models.Version{}).
		Select("app_id, version_number AS version").
		Where(serviceAppIDsStatusScope, appIDs, models.VersionStatusActive).
		Order("app_id ASC, version_code DESC").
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
			apps[i].LatestVersion = version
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
	if err := s.db.Where(serviceAppUserScope, appID, userID).First(&app).Error; err != nil {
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

// GetAppStats counts the identities and the online terminal sessions of each line, one entry per
// requested line.
func (s *AdminAppService) GetAppStats(appIDs []string, now time.Time) ([]AdminAppStats, error) {
	if len(appIDs) == 0 {
		return nil, nil
	}
	type appCount struct {
		AppID string
		Count int64
	}
	var users []appCount
	if err := s.db.Model(&models.EndUser{}).Select("app_id, COUNT(*) AS count").
		Where("app_id IN ?", appIDs).Group("app_id").Scan(&users).Error; err != nil {
		return nil, err
	}
	online := CountOnlineSessions(appIDs, now)
	stats := make([]AdminAppStats, len(appIDs))
	index := make(map[string]int, len(appIDs))
	for i, appID := range appIDs {
		stats[i].AppID = appID
		index[appID] = i
	}
	for _, row := range users {
		stats[index[row.AppID]].UserCount = row.Count
	}
	for appID, count := range online {
		stats[index[appID]].OnlineCount = count
	}
	return stats, nil
}

// UpdateApp 更新应用字段。
func (s *AdminAppService) UpdateApp(app *models.App, updates map[string]interface{}) error {
	return s.db.Model(app).Updates(updates).Error
}

// SaveApp 保存应用。
func (s *AdminAppService) SaveApp(app *models.App) error {
	return s.db.Save(app).Error
}

// UpdateAppStatus changes a line's status and returns the rows affected. Any status but active
// closes the line's gate: every device chain of the line is revoked and its live sessions end on
// the spot. A terminal that only sends heartbeats would otherwise keep its session alive past the
// closing, and one holding a chain could rebuild its session once the line opens again.
func (s *AdminAppService) UpdateAppStatus(appID, userID, status string) (int64, error) {
	result := s.db.Model(&models.App{}).Where(serviceAppUserScope, appID, userID).Update("status", status)
	if result.Error != nil || result.RowsAffected == 0 || status == models.AppStatusActive {
		return result.RowsAffected, result.Error
	}
	now := time.Now()
	// The chains go first, so a failure never leaves a session that could rebuild itself.
	if _, err := NewDeviceChainService(s.db).RevokeLineChains(appID, now); err != nil {
		return result.RowsAffected, err
	}
	termsession.Default().End(termsession.Match{AppIDs: []string{appID}}, termsession.EndGateClosed, now)
	return result.RowsAffected, nil
}

func deleteAppLinkedRecords(tx *gorm.DB, appID string) error {
	modelsToDelete := []interface{}{
		&models.Version{},
		&models.CoinSpend{},
		&models.TimeSpend{},
		&models.ReissueCredential{},
		&models.BootNonce{},
		&models.PushMessage{},
		&models.PushSend{},
		&models.ReachSceneText{},
		&models.VerifyCode{},
		&models.CodeSendLog{},
		&models.OAuthBinding{},
		&models.RiskSignal{},
		&models.SeatLog{},
		&models.SeatGrant{},
		&models.Organization{},
		&models.EnforcementRecord{},
		&models.RedeemCode{},
		&models.Purchase{},
		&models.Entitlement{},
		&models.Credential{},
		&models.EndUser{},
		&models.CloudFunction{},
		&models.CloudFunctionTriggerReconciliationCase{},
		&models.CloudStorage{},
		&models.CloudVarEntry{},
		&models.LinkHostEntry{},
		&models.CredHostEntry{},
		&models.TelemetryEvent{},
		&models.ShopAnnouncement{},
		&models.SignupPolicy{},
		&models.StorePolicy{},
		&models.LevelPolicy{},
		&models.EditionBase{},
		&models.Edition{},
		&models.ShopLink{},
		&models.CardFetchRecord{},
		&models.LoginLog{},
		&models.ScriptErrorLog{},
		&models.OperationLog{},
	}

	// Enterprise admin accounts hang off the line's organizations, which go below.
	if tx.Migrator().HasTable(&models.Organization{}) && tx.Migrator().HasTable(&models.User{}) {
		orgs := tx.Model(&models.Organization{}).Select("organization_id").Where(serviceAppIDScope, appID)
		if _, err := deleteOrgAdminsTx(tx, orgs); err != nil {
			return err
		}
	}
	for _, model := range modelsToDelete {
		if !tx.Migrator().HasTable(model) {
			continue
		}
		if err := tx.Where(serviceAppIDScope, appID).Delete(model).Error; err != nil {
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
	termsession.Default().Remove(termsession.Match{AppIDs: []string{app.AppID}})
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

func (s *AdminAppService) deleteAppCascadeTransaction(app *models.App) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		current, err := lockAppForCascadeDelete(tx, app)
		if err != nil {
			return err
		}
		blockers, err := countAdminAppDeleteBlockers(tx, current.AppID, time.Now().UTC())
		if err != nil {
			return err
		}
		if current.LifecycleState == "deleting" {
			blockers.ActiveClaimCount++
		}
		if blockers.Total() > 0 {
			return &AppDeleteConflictError{Blockers: blockers}
		}
		if err := markAppDeleting(tx, &current); err != nil {
			return err
		}
		return deleteAppCascadeRecords(tx, s.fileCleanupService, app.AppID, &current)
	})
}

func lockAppForCascadeDelete(tx *gorm.DB, app *models.App) (models.App, error) {
	var current models.App
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where(serviceAppUserScope, app.AppID, app.UserID).
		First(&current).Error
	return current, err
}

func markAppDeleting(tx *gorm.DB, current *models.App) error {
	result := tx.Model(&models.App{}).
		Where("app_id = ? AND user_id = ? AND lifecycle_state <> ?", current.AppID, current.UserID, "deleting").
		Updates(map[string]interface{}{
			"lifecycle_state":            "deleting",
			"lifecycle_fence":            gorm.Expr("lifecycle_fence + 1"),
			"lifecycle_claim_token":      "",
			"lifecycle_claimed_at":       nil,
			"lifecycle_claim_expires_at": nil,
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return &AppDeleteConflictError{Blockers: AdminAppDeleteBlockers{ActiveClaimCount: 1}}
	}
	return nil
}

func deleteAppCascadeRecords(tx *gorm.DB, cleanupService *AppFileCleanupService, appID string, current *models.App) error {
	if err := deleteAppLinkedRecords(tx, appID); err != nil {
		return err
	}
	if _, err := cleanupService.CreateTasks(tx, appID); err != nil {
		return err
	}
	result := tx.Delete(current)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func countAdminAppDeleteBlockers(tx *gorm.DB, appID string, now time.Time) (AdminAppDeleteBlockers, error) {
	return countAdminAppLifecycleClaims(tx, appID, now, AdminAppDeleteBlockers{})
}

func countAdminAppLifecycleClaims(tx *gorm.DB, appID string, now time.Time, blockers AdminAppDeleteBlockers) (AdminAppDeleteBlockers, error) {
	if !tx.Migrator().HasTable(&models.App{}) {
		return blockers, nil
	}
	var claims int64
	if err := tx.Model(&models.App{}).
		Where("app_id = ? AND lifecycle_claim_token <> '' AND lifecycle_claim_expires_at > ?", appID, now).
		Count(&claims).Error; err != nil {
		return blockers, err
	}
	blockers.ActiveClaimCount += claims
	return blockers, nil
}

// CreateOperationLog 写入操作日志。
func (s *AdminAppService) CreateOperationLog(log *models.OperationLog) error {
	return s.db.Create(log).Error
}
