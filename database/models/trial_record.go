package models

import (
	"time"
)

// TrialRecord 试用记录模型
type TrialRecord struct {
	ID        uint       `gorm:"primaryKey;autoIncrement" json:"id"`
	CreatedAt time.Time  `gorm:"column:created_at" json:"created_at"`
	UpdatedAt time.Time  `gorm:"column:updated_at" json:"updated_at"`
	DeletedAt *time.Time `gorm:"index;column:deleted_at" json:"-"`

	AppID    string `gorm:"index:idx_trial_app_device;index:idx_trial_app_ip;not null;size:36;column:app_id" json:"app_id"`
	DeviceID string `gorm:"index:idx_trial_app_device;size:100;column:device_id" json:"device_id"`
	IP       string `gorm:"index:idx_trial_app_ip;size:50;column:ip" json:"ip"`
	Username string `gorm:"size:50;column:username" json:"username"`
	Email    string `gorm:"size:100;column:email" json:"email"`
	Phone    string `gorm:"size:20;column:phone" json:"phone"`
}

// TableName 指定表名
func (TrialRecord) TableName() string {
	return "trial_records"
}
