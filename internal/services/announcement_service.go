/******************************************************************************
 *  File: internal/services/announcement_service.go
 *  Description: Business service for announcement / service, providing ClientAnnouncementAudience and related types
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
	"errors"
	"time"

	"hexlm/database/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrAnnouncementNotAvailable      = errors.New("announcement not available")
	ErrAnnouncementTaskStateConflict = errors.New("announcement task state conflict")
	ErrAnnouncementTaskInvalidTarget = errors.New("announcement task invalid target")
)

// ClientAnnouncementAudience identifies the client context used for target filtering.
type ClientAnnouncementAudience struct {
	UserID  string
	Version string
}

// AnnouncementFilters 管理后台公告筛选条件。
type AnnouncementFilters struct {
	AppID  string
	Status string
	Type   string
}

// AnnouncementListResult 公告列表结果。
type AnnouncementListResult struct {
	Total int64
	Items []models.Announcement
}

// AnnouncementReceiptResult 客户端公告回执处理结果。
type AnnouncementReceiptResult struct {
	AnnouncementID string
	Read           bool
	Confirmed      bool
}

// AnnouncementService 公告 DB 访问。
type AnnouncementService struct {
	db *gorm.DB
}

// NewAnnouncementService 创建公告服务实例。允许注入 DB，便于测试；无参时使用默认 DB。
func NewAnnouncementService(db ...*gorm.DB) *AnnouncementService {
	selectedDB := selectServiceDB(db...)
	return &AnnouncementService{db: selectedDB}
}

// ListAnnouncements 查询管理后台公告列表。
func (s *AnnouncementService) ListAnnouncements(userID string, filters AnnouncementFilters, page, pageSize int) (*AnnouncementListResult, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	query := s.applyAnnouncementFilters(s.db.Model(&models.Announcement{}).Where(serviceUserIDScope, userID), filters)

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, err
	}

	var items []models.Announcement
	if err := query.Order("pinned DESC, priority DESC, created_at DESC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&items).Error; err != nil {
		return nil, err
	}

	return &AnnouncementListResult{Total: total, Items: items}, nil
}

// GetAnnouncementForUser 读取管理员名下公告。
func (s *AnnouncementService) GetAnnouncementForUser(id, userID string) (*models.Announcement, error) {
	var item models.Announcement
	if err := s.db.Where("announcement_id = ? AND user_id = ?", id, userID).First(&item).Error; err != nil {
		return nil, err
	}
	return &item, nil
}

// CreateAnnouncement 创建公告。
func (s *AnnouncementService) CreateAnnouncement(item *models.Announcement) error {
	return s.db.Create(item).Error
}

// UpdateAnnouncement 更新公告并重新读取。
func (s *AnnouncementService) UpdateAnnouncement(item *models.Announcement, updates map[string]interface{}) (*models.Announcement, error) {
	updates, err := allowUpdateFields(updates,
		"title", "content", "type", "priority", "status", "expires_at", "pinned",
		"target_users", "target_version", "trigger_type", "trigger_value", "idle_minutes", "category",
	)
	if err != nil {
		return nil, err
	}
	if status, ok := updates["status"].(string); ok && status == models.AnnouncementStatusPublished && item.PublishedAt == nil {
		updates["published_at"] = time.Now()
	}
	if err := s.db.Model(item).Updates(updates).Error; err != nil {
		return nil, err
	}
	if err := s.db.Where("announcement_id = ?", item.AnnouncementID).First(item).Error; err != nil {
		return nil, err
	}
	return item, nil
}

// DeleteAnnouncement 删除公告。
func (s *AnnouncementService) DeleteAnnouncement(item *models.Announcement) error {
	return s.db.Delete(item).Error
}

// PublishAnnouncement 发布公告。
func (s *AnnouncementService) PublishAnnouncement(item *models.Announcement, now time.Time) error {
	return s.db.Model(item).Updates(map[string]interface{}{
		"status":       models.AnnouncementStatusPublished,
		"published_at": now,
	}).Error
}

// ListClientAnnouncements 查询客户端可见公告。
func (s *AnnouncementService) ListClientAnnouncements(appID string, now time.Time) ([]models.Announcement, error) {
	return s.ListClientAnnouncementsForAudience(appID, now, ClientAnnouncementAudience{})
}

// ListClientAnnouncementsForAudience limits results to the requested client's audience.
func (s *AnnouncementService) ListClientAnnouncementsForAudience(appID string, now time.Time, audience ClientAnnouncementAudience) ([]models.Announcement, error) {
	var items []models.Announcement
	query := s.db.Where("app_id = ? AND status = ?", appID, models.AnnouncementStatusPublished)
	query = applyAnnouncementAudience(query, audience)
	if err := query.
		Where("expires_at IS NULL OR expires_at > ?", now).
		Order("pinned DESC, priority DESC, published_at DESC").
		Limit(20).
		Find(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}

// MarkClientAnnouncementReceipt 创建或更新客户端公告阅读 / 确认回执。
func (s *AnnouncementService) MarkClientAnnouncementReceipt(appID, userID, announcementID string, confirm bool, now time.Time) (*AnnouncementReceiptResult, error) {
	var result AnnouncementReceiptResult
	err := s.db.Transaction(func(tx *gorm.DB) error {
		announcement, err := findPublishedAnnouncement(tx, appID, announcementID, now)
		if err != nil {
			return err
		}

		receipt, err := lockAnnouncementReceipt(tx, announcementID, userID)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			receipt, err = createAnnouncementReceipt(tx, announcement, appID, userID, confirm, now)
		} else if err == nil {
			err = updateAnnouncementReceipt(tx, announcement, receipt, confirm, now)
		}
		if err != nil {
			return err
		}

		result = AnnouncementReceiptResult{
			AnnouncementID: announcementID,
			Read:           true,
			Confirmed:      confirm || receipt.ConfirmedAt != nil,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &result, nil
}

func findPublishedAnnouncement(tx *gorm.DB, appID, announcementID string, now time.Time) (*models.Announcement, error) {
	var announcement models.Announcement
	err := tx.Where("announcement_id = ? AND app_id = ? AND status = ?", announcementID, appID, models.AnnouncementStatusPublished).
		Where("expires_at IS NULL OR expires_at > ?", now).
		First(&announcement).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrAnnouncementNotAvailable
	}
	if err != nil {
		return nil, err
	}
	return &announcement, nil
}

func lockAnnouncementReceipt(tx *gorm.DB, announcementID, userID string) (*models.AnnouncementReceipt, error) {
	var receipt models.AnnouncementReceipt
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("announcement_id = ? AND user_id = ?", announcementID, userID).
		First(&receipt).Error
	if err != nil {
		return nil, err
	}
	return &receipt, nil
}

func createAnnouncementReceipt(tx *gorm.DB, announcement *models.Announcement, appID, userID string, confirm bool, now time.Time) (*models.AnnouncementReceipt, error) {
	receipt := &models.AnnouncementReceipt{
		AppID:          appID,
		AnnouncementID: announcement.AnnouncementID,
		UserID:         userID,
		ReadAt:         &now,
	}
	if confirm {
		receipt.ConfirmedAt = &now
	}
	if err := tx.Create(receipt).Error; err != nil {
		return nil, err
	}
	if err := tx.Model(announcement).Update("view_count", gorm.Expr("view_count + ?", 1)).Error; err != nil {
		return nil, err
	}
	return receipt, nil
}

func updateAnnouncementReceipt(tx *gorm.DB, announcement *models.Announcement, receipt *models.AnnouncementReceipt, confirm bool, now time.Time) error {
	if receipt.ReadAt == nil {
		readResult := tx.Model(&models.AnnouncementReceipt{}).
			Where("receipt_id = ? AND read_at IS NULL", receipt.ReceiptID).
			Update("read_at", now)
		if readResult.Error != nil {
			return readResult.Error
		}
		if readResult.RowsAffected == 1 {
			if err := tx.Model(announcement).Update("view_count", gorm.Expr("view_count + ?", 1)).Error; err != nil {
				return err
			}
		}
	}

	updates := map[string]interface{}{}
	if confirm && receipt.ConfirmedAt == nil {
		updates["confirmed_at"] = now
	}
	if len(updates) == 0 {
		return nil
	}
	if err := tx.Model(receipt).Updates(updates).Error; err != nil {
		return err
	}
	return tx.Where("receipt_id = ?", receipt.ReceiptID).First(receipt).Error
}

// ListAppAnnouncements 查询指定应用公告列表。
func (s *AnnouncementService) ListAppAnnouncements(appID, status string, page, pageSize int) (*AnnouncementListResult, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	query := s.db.Model(&models.Announcement{}).Where(serviceAppIDScope, appID)
	if status != "" && status != "all" {
		query = query.Where(serviceStatusScope, status)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, err
	}

	var items []models.Announcement
	if err := query.Order("pinned DESC, priority DESC, created_at DESC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&items).Error; err != nil {
		return nil, err
	}

	return &AnnouncementListResult{Total: total, Items: items}, nil
}

// ListAppAnnouncementTasks 查询指定应用公告任务列表。
func (s *AnnouncementService) ListAppAnnouncementTasks(appID, status string) ([]models.AnnouncementTask, error) {
	query := s.db.Model(&models.AnnouncementTask{}).Where(serviceAppIDScope, appID)
	if status != "" && status != "all" {
		query = query.Where(serviceStatusScope, status)
	}

	var items []models.AnnouncementTask
	if err := query.Order("scheduled_at ASC").Find(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}

// CreateAnnouncementTask 创建公告任务。
func (s *AnnouncementService) CreateAnnouncementTask(task *models.AnnouncementTask) error {
	return s.db.Create(task).Error
}

// GetAnnouncementTaskForUser 读取管理员名下公告任务。
func (s *AnnouncementService) GetAnnouncementTaskForUser(id, userID string) (*models.AnnouncementTask, error) {
	var task models.AnnouncementTask
	if err := s.db.Where("task_id = ? AND user_id = ?", id, userID).First(&task).Error; err != nil {
		return nil, err
	}
	return &task, nil
}

func (s *AnnouncementService) PauseAnnouncementTask(task *models.AnnouncementTask) error {
	return updateAnnouncementTaskState(s.db, task, []string{models.AnnouncementTaskStatusPending, models.AnnouncementTaskStatusSending}, models.AnnouncementTaskStatusPaused)
}

func (s *AnnouncementService) ResumeAnnouncementTask(task *models.AnnouncementTask) error {
	return updateAnnouncementTaskState(s.db, task, []string{models.AnnouncementTaskStatusPaused}, models.AnnouncementTaskStatusPending)
}

func (s *AnnouncementService) RetryAnnouncementTask(task *models.AnnouncementTask) error {
	return updateAnnouncementTask(s.db, task, []string{models.AnnouncementTaskStatusFailed}, map[string]interface{}{
		"status":      models.AnnouncementTaskStatusPending,
		"fail_reason": "",
		"progress":    0,
	})
}

func (s *AnnouncementService) MarkAnnouncementTaskSending(task *models.AnnouncementTask) error {
	return updateAnnouncementTask(s.db, task, []string{models.AnnouncementTaskStatusPending}, map[string]interface{}{
		"status":   models.AnnouncementTaskStatusSending,
		"progress": 0,
	})
}

func (s *AnnouncementService) CompleteAnnouncementTask(task *models.AnnouncementTask, targetCount int64, now time.Time) error {
	return updateAnnouncementTask(s.db, task, []string{models.AnnouncementTaskStatusSending}, map[string]interface{}{
		"status":       models.AnnouncementTaskStatusCompleted,
		"progress":     100,
		"sent_at":      now,
		"target_count": targetCount,
	})
}

func (s *AnnouncementService) FailAnnouncementTask(task *models.AnnouncementTask, reason string) error {
	updates := map[string]interface{}{"status": models.AnnouncementTaskStatusFailed}
	if reason != "" {
		updates["fail_reason"] = reason
	}
	return updateAnnouncementTask(s.db, task, []string{models.AnnouncementTaskStatusSending}, updates)
}

// ReconcileAnnouncementTask marks a task whose publish succeeded but whose
// completion bookkeeping failed. It deliberately does not return to pending,
// preventing a retry from publishing a duplicate announcement.
func (s *AnnouncementService) ReconcileAnnouncementTask(task *models.AnnouncementTask, reason string) error {
	updates := map[string]interface{}{"status": models.AnnouncementTaskStatusReconciling}
	if reason != "" {
		updates["fail_reason"] = reason
	}
	return updateAnnouncementTask(s.db, task, []string{models.AnnouncementTaskStatusSending}, updates)
}

func updateAnnouncementTaskState(db *gorm.DB, task *models.AnnouncementTask, from []string, to string) error {
	return updateAnnouncementTask(db, task, from, map[string]interface{}{"status": to})
}

func updateAnnouncementTask(db *gorm.DB, task *models.AnnouncementTask, from []string, updates map[string]interface{}) error {
	if task == nil {
		return ErrAnnouncementTaskStateConflict
	}
	result := db.Model(&models.AnnouncementTask{}).
		Where("task_id = ? AND status IN ?", task.TaskID, from).
		Updates(updates)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrAnnouncementTaskStateConflict
	}
	return nil
}

// ExecuteAnnouncementTask 统计目标用户并创建已发布公告记录。
func (s *AnnouncementService) ExecuteAnnouncementTask(task *models.AnnouncementTask, now time.Time) (int64, error) { // NOSONAR: audience selection and task-state transitions remain auditable in one flow.
	if task == nil {
		return 0, ErrAnnouncementTaskInvalidTarget
	}
	var targetCount int64
	query := s.db.Model(&models.LicenseUser{}).
		Where("app_id = ? AND status != ?", task.AppID, models.UserStatusBanned)
	query, hasTargets, err := s.applyAnnouncementTaskTarget(query, task)
	if err != nil {
		return 0, err
	}
	if !hasTargets {
		return 0, nil
	}

	if err := query.Count(&targetCount).Error; err != nil {
		return 0, err
	}

	announcement := models.Announcement{
		AppID:         task.AppID,
		UserID:        task.UserID,
		Title:         task.Title,
		Content:       task.Content,
		Category:      task.Category,
		Type:          task.Type,
		TargetUsers:   task.Target,
		TargetVersion: task.TargetVersion,
		Priority:      1,
		Status:        models.AnnouncementStatusPublished,
		PublishedAt:   &now,
	}
	if err := s.db.Create(&announcement).Error; err != nil {
		return 0, err
	}

	return targetCount, nil
}

func (s *AnnouncementService) applyAnnouncementTaskTarget(query *gorm.DB, task *models.AnnouncementTask) (*gorm.DB, bool, error) {
	switch task.Target {
	case "all":
		return query, true, nil
	case "vip":
		return query.Where("is_vip = ?", true), true, nil
	case "online", "version":
		condition := serviceStatusScope
		value := interface{}(models.SessionStatusOnline)
		if task.Target == "version" {
			if task.TargetVersion == "" {
				return nil, false, ErrAnnouncementTaskInvalidTarget
			}
			condition = "version = ?"
			value = task.TargetVersion
		}
		userIDs, err := s.distinctSessionUserIDs(task.AppID, condition, value)
		if err != nil {
			return nil, false, err
		}
		if len(userIDs) == 0 {
			return query, false, nil
		}
		return query.Where(serviceUserIDsScope, userIDs), true, nil
	default:
		return nil, false, ErrAnnouncementTaskInvalidTarget
	}
}

// DeleteAnnouncementTask 删除公告任务。
func (s *AnnouncementService) DeleteAnnouncementTask(task *models.AnnouncementTask) error {
	return s.db.Delete(task).Error
}

func (s *AnnouncementService) applyAnnouncementFilters(query *gorm.DB, filters AnnouncementFilters) *gorm.DB {
	if filters.AppID != "" {
		query = query.Where(serviceAppIDScope, filters.AppID)
	}
	if filters.Status != "" && filters.Status != "all" {
		query = query.Where(serviceStatusScope, filters.Status)
	}
	if filters.Type != "" && filters.Type != "all" {
		query = query.Where("type = ?", filters.Type)
	}
	return query
}

func (s *AnnouncementService) distinctSessionUserIDs(appID, condition string, args ...interface{}) ([]string, error) {
	query := s.db.Model(&models.Session{}).Where(serviceAppIDScope, appID)
	query = query.Where(condition, args...)

	var userIDs []string
	if err := query.Distinct().Pluck("user_id", &userIDs).Error; err != nil {
		return nil, err
	}
	return userIDs, nil
}

func applyAnnouncementAudience(query *gorm.DB, audience ClientAnnouncementAudience) *gorm.DB {
	visibility := "(target_users = ? OR target_users = ''"
	args := []interface{}{"all"}
	if audience.UserID != "" {
		visibility += " OR (target_users = ? AND EXISTS (SELECT 1 FROM license_users lu WHERE lu.user_id = ? AND lu.app_id = announcements.app_id AND lu.status != ? AND lu.vip_level > ?))"
		args = append(args, "vip", audience.UserID, models.UserStatusBanned, 0)
		visibility += " OR (target_users = ? AND EXISTS (SELECT 1 FROM sessions se WHERE se.user_id = ? AND se.app_id = announcements.app_id AND se.status = ?))"
		args = append(args, "online", audience.UserID, models.SessionStatusOnline)
	}
	if audience.Version != "" {
		visibility += " OR (target_users = ? AND target_version = ?)"
		args = append(args, "version", audience.Version)
	}
	visibility += ")"
	return query.Where(visibility, args...)
}
