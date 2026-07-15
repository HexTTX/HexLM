package services

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"go.uber.org/zap"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"gorm.io/gorm"
)

// ── 对外暴露的任务类型 ──

type OutboxTaskType string

const (
	TaskEmailVerify OutboxTaskType = "email_verify" // 邮箱验证码
	TaskEmailReset  OutboxTaskType = "email_reset"  // 邮箱重置密码
	TaskSMSVerify   OutboxTaskType = "sms_verify"   // 短信验证码
	TaskSMSReset    OutboxTaskType = "sms_reset"    // 短信重置密码
)

type OutboxTaskPayload struct {
	Code  string `json:"code,omitempty"`   // 验证码
	Token string `json:"token,omitempty"`  // 重置令牌
	TplID string `json:"tpl_id,omitempty"` // 短信模板ID
	Extra string `json:"extra,omitempty"`  // 附加信息
}

// ── 接口 ──

type OutboxService struct {
	db *gorm.DB
}

func NewOutboxService(db *gorm.DB) *OutboxService {
	return &OutboxService{db: db}
}

func (s *OutboxService) Enqueue(ctx context.Context, taskType OutboxTaskType, recipient string, payload OutboxTaskPayload) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	task := models.OutboxTask{
		Type:      string(taskType),
		Recipient: recipient,
		Payload:   string(data),
		Status:    "pending",
	}
	return s.db.WithContext(ctx).Create(&task).Error
}

// ProcessNext 以事务方式领取一个待处理任务
func (s *OutboxService) ProcessNext(ctx context.Context) (*models.OutboxTask, error) {
	var task models.OutboxTask
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("status = ? AND (scheduled_at IS NULL OR scheduled_at <= ?)", "pending", time.Now()).
			Order("created_at ASC").Limit(1).First(&task).Error; err != nil {
			return err
		}
		return tx.Model(&task).Update("status", "processing").Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &task, err
}

// Complete 标记完成
func (s *OutboxService) Complete(ctx context.Context, id string) error {
	return s.db.WithContext(ctx).Model(&models.OutboxTask{}).
		Where("id = ?", id).
		Updates(map[string]interface{}{
			"status":       "completed",
			"completed_at": time.Now(),
		}).Error
}

// Fail 标记失败（可重试）
func (s *OutboxService) Fail(ctx context.Context, id string, errMsg string) error {
	var task models.OutboxTask
	if err := s.db.WithContext(ctx).First(&task, "id = ?", id).Error; err != nil {
		return err
	}
	updates := map[string]interface{}{
		"last_error": errMsg,
		"status":     "failed",
	}
	if task.RetryCount < task.MaxRetries {
		updates["status"] = "pending"
		updates["retry_count"] = task.RetryCount + 1
	}
	return s.db.WithContext(ctx).Model(&task).Updates(updates).Error
}

// PendingCount 返回待处理任务数
func (s *OutboxService) PendingCount(ctx context.Context) (int64, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&models.OutboxTask{}).
		Where("status = ?", "pending").Count(&count).Error
	return count, err
}

// ── Worker ──

// OutboxHandler 处理单个任务的回调
type OutboxHandler func(ctx context.Context, task *models.OutboxTask) error

// StartWorker 启动后台轮询 worker
func (s *OutboxService) StartWorker(ctx context.Context, interval time.Duration, handler OutboxHandler) {
	if interval <= 0 {
		interval = 5 * time.Second
	}
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				task, err := s.ProcessNext(ctx)
				if err != nil {
					kit.Logger.Error("outbox: process next failed", zap.Error(err))
					continue
				}
				if task == nil {
					continue
				}
				if err := handler(ctx, task); err != nil {
					kit.Logger.Error("outbox: handler failed", zap.String("task_id", task.ID), zap.Error(err))
					if failErr := s.Fail(ctx, task.ID, err.Error()); failErr != nil {
						kit.Logger.Error("outbox: failed to persist task failure", zap.Error(failErr))
					}
				} else {
					if completeErr := s.Complete(ctx, task.ID); completeErr != nil {
						kit.Logger.Error("outbox: failed to complete task", zap.Error(completeErr))
					}
				}
			}
		}
	}()
	kit.Logger.Info("outbox worker started", zap.Duration("interval", interval))
}
