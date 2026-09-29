/******************************************************************************
 *  File: internal/services/cloud_push.go
 *  Description: Business service for cloud, providing CloudPushScheduler and related types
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
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/kit/alert"

	"gorm.io/gorm"
)

const (
	CloudPushCheckInterval = 30 * time.Second
	CloudPushBatchSize     = 100

	CloudPushTargetAll    = "all"
	CloudPushTargetUser   = "user"
	CloudPushTargetDevice = "device"

	CloudPushFailureReasonUnsupportedTargetType = "unsupported_target_type"
	CloudPushFailureReasonInvalidTargetValue    = "invalid_target_value"
)

var (
	ErrCloudPushNotFound          = errors.New("cloud push not found")
	ErrCloudPushStatusInvalid     = errors.New("cloud push status invalid")
	ErrCloudPushTargetUnsupported = errors.New("cloud push target type unsupported")
	ErrCloudPushTargetInvalid     = errors.New("cloud push target value invalid")
)

// ValidateCloudPushTarget accepts only target types with a client delivery implementation.
func ValidateCloudPushTarget(push *models.CloudPush) error {
	if push == nil {
		return ErrCloudPushTargetInvalid
	}

	targetValue := strings.TrimSpace(push.TargetValue)
	switch push.TargetType {
	case CloudPushTargetAll:
		if targetValue != "" {
			return ErrCloudPushTargetInvalid
		}
	case CloudPushTargetUser, CloudPushTargetDevice:
		if len(splitCSVValues(push.TargetValue)) == 0 {
			return ErrCloudPushTargetInvalid
		}
	default:
		return ErrCloudPushTargetUnsupported
	}

	return nil
}

type CloudPushScheduler struct {
	ticker   *time.Ticker
	stopChan chan struct{}
	ctx      context.Context
	cancel   context.CancelFunc
}

// CloudPushDispatchService 管理云推送定时扫描与派发 DB 访问。
type CloudPushDispatchService struct {
	db *gorm.DB
}

// NewCloudPushDispatchService 创建云推送派发服务实例。允许注入 DB，便于测试；无参时使用默认 DB。
func NewCloudPushDispatchService(db ...*gorm.DB) *CloudPushDispatchService {
	return &CloudPushDispatchService{db: selectServiceDB(db...)}
}

// WithContext returns a service whose database work honors the supplied request context.
func (s *CloudPushDispatchService) WithContext(ctx context.Context) *CloudPushDispatchService {
	if ctx == nil {
		return s
	}
	return &CloudPushDispatchService{db: s.db.WithContext(ctx)}
}

func StartCloudPushScheduler() {
	ctx, cancel := context.WithCancel(context.Background())
	scheduler := &CloudPushScheduler{
		ticker:   time.NewTicker(CloudPushCheckInterval),
		stopChan: make(chan struct{}),
		ctx:      ctx,
		cancel:   cancel,
	}
	if !serviceSchedulerWaits.begin("cloud_push", func() {
		cancel()
		close(scheduler.stopChan)
	}) {
		cancel()
		kit.SugaredLogger.Warn("cloud push scheduler already running")
		return
	}
	go func() {
		defer serviceSchedulerWaits.finish("cloud_push")
		scheduler.run()
	}()
	kit.SugaredLogger.Info("cloud push scheduler started, interval: %v", CloudPushCheckInterval)
}

func StopCloudPushScheduler() {
	serviceSchedulerWaits.stop("cloud_push")
	kit.SugaredLogger.Info("cloud push scheduler stopped")
}

func WaitCloudPushScheduler(ctx context.Context) error {
	return serviceSchedulerWaits.wait("cloud_push", ctx)
}

func (s *CloudPushScheduler) run() {
	defer func() {
		s.cancel()
		if r := recover(); r != nil {
			s.handlePanic(r)
		}
		s.ticker.Stop()
	}()

	for {
		select {
		case <-s.ticker.C:
			select {
			case <-s.stopChan:
				return
			default:
			}
			if err := ProcessDueCloudPushesWithContext(s.ctx); err != nil {
				kit.SugaredLogger.Error("failed to process scheduled cloud pushes: %v", err)
			}
		case <-s.stopChan:
			return
		}
	}
}

func (s *CloudPushScheduler) handlePanic(r interface{}) {
	if kit.SugaredLogger != nil {
		kit.SugaredLogger.Errorf("cloud push scheduler panicked: %v", r)
	}
	alert.SendEvent("system.scheduler_panic", alert.LevelCritical,
		"scheduler_panic:cloud_push",
		"cloud push scheduler panic",
		fmt.Sprintf("云推送调度器 goroutine panic，已停止，到期推送将无法自动派发，需运维介入: %v", r),
		alert.Field{Key: "scheduler", Value: "cloud_push"},
		alert.Field{Key: "panic", Value: fmt.Sprintf("%v", r)},
	)
}

// ProcessDueCloudPushesWithContext processes due cloud pushes with an explicitly owned context.
func ProcessDueCloudPushesWithContext(ctx context.Context) error {
	return NewCloudPushDispatchService().WithContext(ctx).ProcessDueCloudPushes()
}

// ProcessDueCloudPushes 处理到期云推送任务。
func (s *CloudPushDispatchService) ProcessDueCloudPushes() error {
	var pushes []models.CloudPush
	if err := s.db.
		Where("status = ? AND scheduled_at IS NOT NULL AND scheduled_at <= ?", models.CloudPushStatusPending, time.Now()).
		Order("scheduled_at ASC").
		Limit(CloudPushBatchSize).
		Find(&pushes).Error; err != nil {
		return err
	}

	if len(pushes) == 0 {
		return nil
	}

	kit.SugaredLogger.Info("found %d scheduled cloud pushes to process", len(pushes))

	processed := 0
	var dispatchErr error
	for _, push := range pushes {
		if _, err := s.DispatchCloudPushByID(push.ID); err != nil {
			if errors.Is(err, ErrCloudPushStatusInvalid) || errors.Is(err, ErrCloudPushNotFound) {
				continue
			}
			kit.SugaredLogger.Error("failed to dispatch cloud push %s: %v", push.ID, err)
			dispatchErr = errors.Join(dispatchErr, fmt.Errorf("cloud push %s: %w", push.ID, err))
			continue
		}
		processed++
	}

	if processed > 0 {
		kit.SugaredLogger.Info("successfully dispatched %d scheduled cloud pushes", processed)
	}

	return dispatchErr
}

// DispatchCloudPushByID 按 ID 派发云推送。
func (s *CloudPushDispatchService) DispatchCloudPushByID(id string) (int64, error) {
	var targetCount int64
	var targetValidationErr error

	err := s.db.Transaction(func(tx *gorm.DB) error {
		var err error
		targetCount, targetValidationErr, err = s.dispatchCloudPushInTransaction(tx, id)
		return err
	})
	if err != nil {
		return targetCount, err
	}

	return targetCount, targetValidationErr
}

func (s *CloudPushDispatchService) dispatchCloudPushInTransaction(tx *gorm.DB, id string) (int64, error, error) {
	push, err := loadPendingCloudPush(tx, id)
	if err != nil {
		return 0, nil, err
	}

	targetValidationErr, err := validateAndMarkCloudPushTarget(tx, push)
	if err != nil {
		return 0, nil, err
	}
	if targetValidationErr != nil {
		return 0, targetValidationErr, nil
	}

	targetCount, err := calculateCloudPushTargetCount(tx, push)
	if err != nil {
		return 0, nil, err
	}
	if err := markCloudPushSent(tx, push, targetCount); err != nil {
		return targetCount, nil, err
	}
	return targetCount, nil, nil
}

func loadPendingCloudPush(tx *gorm.DB, id string) (*models.CloudPush, error) {
	var push models.CloudPush
	if err := tx.Where("id = ?", id).First(&push).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrCloudPushNotFound
		}
		return nil, err
	}
	if push.Status != models.CloudPushStatusPending {
		return nil, ErrCloudPushStatusInvalid
	}
	return &push, nil
}

func validateAndMarkCloudPushTarget(tx *gorm.DB, push *models.CloudPush) (error, error) {
	validationErr := ValidateCloudPushTarget(push)
	if validationErr == nil {
		return nil, nil
	}
	if err := markCloudPushTargetValidationFailure(tx, push, validationErr); err != nil {
		return nil, err
	}
	return validationErr, nil
}

func markCloudPushSent(tx *gorm.DB, push *models.CloudPush, targetCount int64) error {
	result := tx.Model(&models.CloudPush{}).
		Where("id = ? AND status = ?", push.ID, models.CloudPushStatusPending).
		Updates(map[string]interface{}{
			"status":        models.CloudPushStatusSent,
			"sent_at":       time.Now(),
			"total_count":   targetCount,
			"success_count": targetCount,
			"fail_count":    0,
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrCloudPushStatusInvalid
	}
	return nil
}

func markCloudPushTargetValidationFailure(tx *gorm.DB, push *models.CloudPush, validationErr error) error {
	failureReason := CloudPushFailureReasonInvalidTargetValue
	if errors.Is(validationErr, ErrCloudPushTargetUnsupported) {
		failureReason = CloudPushFailureReasonUnsupportedTargetType
	}

	result := tx.Model(&models.CloudPush{}).
		Where("id = ? AND status = ?", push.ID, models.CloudPushStatusPending).
		Updates(map[string]interface{}{
			"status":         models.CloudPushStatusFailed,
			"failure_reason": failureReason,
			"total_count":    0,
			"success_count":  0,
			"fail_count":     0,
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrCloudPushStatusInvalid
	}
	return nil
}

func calculateCloudPushTargetCount(tx *gorm.DB, push *models.CloudPush) (int64, error) {
	var targetCount int64

	switch push.TargetType {
	case CloudPushTargetAll:
		if err := reachableEndUsers(tx, push.AppID).Count(&targetCount).Error; err != nil {
			return 0, err
		}
	case CloudPushTargetUser:
		targetCount = int64(len(uniqueCSVValues(splitCSVValues(push.TargetValue))))
	case CloudPushTargetDevice:
		// A device target names the identifiers terminals report; the identities bound to those
		// devices by a live chain are the audience.
		var fingerprints []string
		for _, reported := range splitCSVValues(push.TargetValue) {
			if fingerprint, err := kit.DeviceFingerprint(reported); err == nil {
				fingerprints = append(fingerprints, fingerprint)
			}
		}
		if len(fingerprints) == 0 {
			return 0, nil
		}
		devices := tx.Model(&models.Device{}).Select("device_id").Where("fingerprint_hash IN ?", fingerprints)
		if err := tx.Model(&models.ReissueCredential{}).
			Where("app_id = ? AND device_id IN (?) AND revoked_at IS NULL AND expires_at > ?", push.AppID, devices, time.Now()).
			Distinct("end_user_id").
			Count(&targetCount).Error; err != nil {
			return 0, err
		}
	}

	return targetCount, nil
}

func splitCSVValues(value string) []string {
	if value == "" {
		return nil
	}

	parts := strings.Split(value, ",")
	result := make([]string, 0, len(parts))
	for _, item := range parts {
		trimmed := strings.TrimSpace(item)
		if trimmed != "" {
			result = append(result, trimmed)
		}
	}

	return result
}

func uniqueCSVValues(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}
