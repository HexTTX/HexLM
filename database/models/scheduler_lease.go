package models

import "time"

// SchedulerLease records the current owner of a cluster-wide scheduler task.
type SchedulerLease struct {
	TaskName  string    `gorm:"primaryKey;size:64;column:task_name" json:"task_name"`
	OwnerID   string    `gorm:"size:64;not null;column:owner_id" json:"owner_id"`
	ExpiresAt time.Time `gorm:"index;column:expires_at" json:"expires_at"`
	UpdatedAt time.Time `gorm:"column:updated_at" json:"updated_at"`
}

func (SchedulerLease) TableName() string { return "scheduler_leases" }
