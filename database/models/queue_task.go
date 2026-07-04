package models

import "time"

// QueueTask 是 SQLite 队列驱动持久化任务的 GORM 模型。
type QueueTask struct {
	ID          string     `gorm:"primaryKey;type:varchar(36)" json:"id"`
	Type        string     `gorm:"size:50;not null;index" json:"type"`
	Payload     string     `gorm:"type:text" json:"payload"`
	MaxRetry    int        `gorm:"default:0" json:"max_retry"`
	RetryCount  int        `gorm:"default:0" json:"retry_count"`
	Status      string     `gorm:"size:20;default:'pending';index" json:"status"`
	LastError   string     `gorm:"type:text" json:"last_error,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
}

// TableName 指定表名。
func (QueueTask) TableName() string {
	return "queue_tasks"
}
