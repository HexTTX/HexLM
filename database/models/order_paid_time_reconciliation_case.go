/******************************************************************************
 *  File: database/models/order_paid_time_reconciliation_case.go
 *  Description: Data models for order / reconciliation, providing OrderPaidTimeReconciliationCase
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-31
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

// OrderPaidTimeReconciliationCase preserves paid orders whose legacy
// timestamp has no verifiable timezone/source provenance.
type OrderPaidTimeReconciliationCase struct {
	CaseID           string     `gorm:"primaryKey;type:varchar(36);column:case_id" json:"id"`
	OrderID          string     `gorm:"not null;type:varchar(36);column:order_id;uniqueIndex:idx_order_paid_time_reconciliation_order" json:"order_id"`
	OrderNo          string     `gorm:"not null;size:32;column:order_no" json:"order_no"`
	AppID            string     `gorm:"not null;type:varchar(36);column:app_id;index" json:"app_id"`
	OriginalPaidAt   string     `gorm:"not null;size:100;column:original_paid_at" json:"original_paid_at"`
	Reason           string     `gorm:"not null;size:255;column:reason" json:"reason"`
	Status           string     `gorm:"not null;size:20;default:'pending';column:status;index" json:"status"`
	ResolutionReason string     `gorm:"size:500;column:resolution_reason" json:"resolution_reason"`
	ResolvedBy       string     `gorm:"type:varchar(36);column:resolved_by" json:"resolved_by"`
	ResolvedAt       *time.Time `gorm:"column:resolved_at" json:"resolved_at"`
	CreatedAt        time.Time  `gorm:"column:created_at" json:"created_at"`
	UpdatedAt        time.Time  `gorm:"column:updated_at" json:"updated_at"`
}

func (OrderPaidTimeReconciliationCase) TableName() string {
	return "order_paid_time_reconciliation_cases"
}

func (c *OrderPaidTimeReconciliationCase) BeforeCreate(tx *gorm.DB) error {
	if c.CaseID == "" {
		c.CaseID = uuid.NewString()
	}
	return nil
}

const (
	OrderPaidTimeReconciliationStatusPending  = "pending"
	OrderPaidTimeReconciliationStatusResolved = "resolved"
)
