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
)

var (
	ErrCloudPushNotFound      = errors.New("cloud push not found")
	ErrCloudPushStatusInvalid = errors.New("cloud push status invalid")
)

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

func ProcessDueCloudPushes() error {
	return ProcessDueCloudPushesWithContext(context.Background())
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
	for _, push := range pushes {
		if _, err := s.DispatchCloudPushByID(push.ID); err != nil {
			if errors.Is(err, ErrCloudPushStatusInvalid) || errors.Is(err, ErrCloudPushNotFound) {
				continue
			}
			kit.SugaredLogger.Error("failed to dispatch cloud push %s: %v", push.ID, err)
			continue
		}
		processed++
	}

	if processed > 0 {
		kit.SugaredLogger.Info("successfully dispatched %d scheduled cloud pushes", processed)
	}

	return nil
}

func DispatchCloudPushByID(id string) (int64, error) {
	return DispatchCloudPushByIDWithContext(context.Background(), id)
}

// DispatchCloudPushByIDWithContext dispatches a cloud push with an explicitly owned context.
func DispatchCloudPushByIDWithContext(ctx context.Context, id string) (int64, error) {
	return NewCloudPushDispatchService().WithContext(ctx).DispatchCloudPushByID(id)
}

// DispatchCloudPushByID 按 ID 派发云推送。
func (s *CloudPushDispatchService) DispatchCloudPushByID(id string) (int64, error) {
	var targetCount int64

	err := s.db.Transaction(func(tx *gorm.DB) error {
		var push models.CloudPush
		if err := tx.Where("id = ?", id).First(&push).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrCloudPushNotFound
			}
			return err
		}

		if push.Status != models.CloudPushStatusPending {
			return ErrCloudPushStatusInvalid
		}

		targetCount = calculateCloudPushTargetCount(tx, &push)
		now := time.Now()

		result := tx.Model(&models.CloudPush{}).
			Where("id = ? AND status = ?", push.ID, models.CloudPushStatusPending).
			Updates(map[string]interface{}{
				"status":        models.CloudPushStatusSent,
				"sent_at":       now,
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
	})

	return targetCount, err
}

func calculateCloudPushTargetCount(tx *gorm.DB, push *models.CloudPush) int64 {
	var targetCount int64

	switch push.TargetType {
	case "all":
		tx.Model(&models.LicenseUser{}).
			Where("app_id = ? AND status = ?", push.AppID, "active").
			Count(&targetCount)
	case "user":
		targetCount = int64(len(splitCSVValues(push.TargetValue)))
	case "device":
		deviceIDs := splitCSVValues(push.TargetValue)
		if len(deviceIDs) == 0 {
			return 0
		}
		tx.Model(&models.Session{}).
			Where("app_id = ? AND device_id IN ?", push.AppID, deviceIDs).
			Distinct("user_id").
			Count(&targetCount)
	case "tag":
		targetCount = 0
	}

	return targetCount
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
