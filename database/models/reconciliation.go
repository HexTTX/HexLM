/******************************************************************************
 *  File: database/models/reconciliation.go
 *  Description: Data models for reconciliation, providing PaymentReconciliationState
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

package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// PaymentReconciliationState records the latest reconciliation task outcome.
type PaymentReconciliationState struct {
	ID           string     `gorm:"primaryKey;type:varchar(36);column:id" json:"id"`
	TaskName     string     `gorm:"uniqueIndex;size:64;not null;column:task_name" json:"task_name"`
	Status       string     `gorm:"size:20;not null;column:status" json:"status"`
	StartedAt    time.Time  `gorm:"column:started_at" json:"started_at"`
	FinishedAt   *time.Time `gorm:"column:finished_at" json:"finished_at"`
	TotalChecked int        `gorm:"column:total_checked" json:"total_checked"`
	SyncedCount  int        `gorm:"column:synced_count" json:"synced_count"`
	FixedCount   int        `gorm:"column:fixed_count" json:"fixed_count"`
	ErrorCount   int        `gorm:"column:error_count" json:"error_count"`
	ErrorSummary string     `gorm:"size:500;column:error_summary" json:"error_summary"`
	CreatedAt    time.Time  `gorm:"column:created_at" json:"created_at"`
	UpdatedAt    time.Time  `gorm:"column:updated_at" json:"updated_at"`
}

func (PaymentReconciliationState) TableName() string {
	return "payment_reconciliation_states"
}

func (s *PaymentReconciliationState) BeforeCreate(tx *gorm.DB) error {
	if s.ID == "" {
		s.ID = uuid.New().String()
	}
	return nil
}

const (
	PaymentReconciliationTaskOrders = "orders"

	PaymentReconciliationStatusRunning = "running"
	PaymentReconciliationStatusSuccess = "success"
	PaymentReconciliationStatusFailed  = "failed"
)
