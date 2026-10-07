/******************************************************************************
 *  File: database/models/app_file_cleanup_task.go
 *  Description: Data models for application / task, providing AppFileCleanupTask
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-22
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// What a cleanup task removes: a line's hosted files, one identity's, or one file. A file task
// names the object in ResourceKey and its identity in ResourcePath; a person task names the identity
// in ResourceKey.
const (
	AppFileCleanupResourceDataHost     = "data_host"
	AppFileCleanupResourceDataHostUser = "data_host_user"
	AppFileCleanupResourceDataHostFile = "data_host_file"
)

const (
	AppFileCleanupStatusPending    = "pending"
	AppFileCleanupStatusProcessing = "processing"
	AppFileCleanupStatusFailed     = "failed"
	AppFileCleanupStatusTerminal   = "terminal"
	AppFileCleanupStatusCompleted  = "completed"
)

// AppFileCleanupTask records post-delete cleanup of files a line owned.
type AppFileCleanupTask struct {
	ID        string    `gorm:"primaryKey;type:varchar(36)" json:"id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	AppID        string `gorm:"uniqueIndex:idx_app_file_cleanup_tasks_app_resource,priority:1;index;not null;type:varchar(36)" json:"app_id"`
	ResourceType string `gorm:"uniqueIndex:idx_app_file_cleanup_tasks_app_resource,priority:2;index;not null;size:32" json:"resource_type"`
	ResourceKey  string `gorm:"uniqueIndex:idx_app_file_cleanup_tasks_app_resource,priority:3;index;not null;default:'';size:128" json:"resource_key"`
	ResourcePath string `gorm:"size:500;not null;default:''" json:"resource_path"`
	Status       string `gorm:"index:idx_app_file_cleanup_tasks_due,priority:1;not null;size:16" json:"status"`

	AttemptCount      int        `gorm:"not null;default:0" json:"attempt_count"`
	NextAttemptAt     time.Time  `gorm:"index:idx_app_file_cleanup_tasks_due,priority:2;not null" json:"next_attempt_at"`
	ProcessingStarted *time.Time `gorm:"column:processing_started_at;index" json:"processing_started_at,omitempty"`
	LastError         string     `gorm:"type:text;not null" json:"last_error,omitempty"`
	CompletedAt       *time.Time `json:"completed_at,omitempty"`
}

func (AppFileCleanupTask) TableName() string {
	return "app_file_cleanup_tasks"
}

func (task *AppFileCleanupTask) BeforeCreate(tx *gorm.DB) error {
	if task.ID == "" {
		task.ID = uuid.New().String()
	}
	return nil
}
