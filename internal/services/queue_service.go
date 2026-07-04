package services

import (
	"encoding/json"
	"time"

	"hexlm/internal/kit/queue"

	"github.com/google/uuid"
)

// QueueService 包装全局队列，提供业务层便捷方法。
type QueueService struct{}

// NewQueueService 创建一个队列服务实例。
func NewQueueService() *QueueService {
	return &QueueService{}
}

// Enqueue 将一个任务加入全局队列。
// 如果队列未初始化，返回 nil（静默降级）。
func (s *QueueService) Enqueue(taskType string, payload interface{}, maxRetry int) error {
	if !queue.IsInitialized() {
		return nil
	}
	var raw json.RawMessage
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		raw = data
	}
	task := queue.Task{
		ID:        uuid.New().String(),
		Type:      taskType,
		Payload:   raw,
		MaxRetry:  maxRetry,
		CreatedAt: time.Now(),
	}
	return queue.Global.Enqueue(task)
}

// IsReady 返回队列是否已初始化可用。
func (s *QueueService) IsReady() bool {
	return queue.IsInitialized()
}

// Len 返回当前 pending 任务数。
func (s *QueueService) Len() int {
	if !queue.IsInitialized() {
		return 0
	}
	return queue.Global.Len()
}
