/******************************************************************************
 *  File: database/models/refund_reconciliation_case.go
 *  Description: Data models for refund / reconciliation, providing RefundReconciliationCase
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-30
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

// RefundReconciliationCase preserves historical refund-state anomalies for
// explicit administrator review. Creating a case never changes the order or
// moves money.
type RefundReconciliationCase struct {
	CaseID            string     `gorm:"primaryKey;type:varchar(36);column:case_id" json:"id"`
	OrderID           string     `gorm:"not null;type:varchar(36);column:order_id;index" json:"order_id"`
	OrderNo           string     `gorm:"not null;size:32;column:order_no" json:"order_no"`
	AppID             string     `gorm:"not null;type:varchar(36);column:app_id;index" json:"app_id"`
	OriginalStatus    string     `gorm:"not null;size:20;column:original_status" json:"original_status"`
	PaymentNo         string     `gorm:"size:64;column:payment_no" json:"payment_no"`
	Reason            string     `gorm:"size:255;not null;column:reason" json:"reason"`
	Status            string     `gorm:"size:20;not null;default:'pending';column:status;index" json:"status"`
	RefundID          string     `gorm:"type:varchar(36);column:refund_id;index" json:"refund_id"`
	ExternalReference string     `gorm:"size:128;column:external_reference" json:"external_reference"`
	ResolutionReason  string     `gorm:"size:500;column:resolution_reason" json:"resolution_reason"`
	ResolvedBy        string     `gorm:"type:varchar(36);column:resolved_by" json:"resolved_by"`
	ResolvedAt        *time.Time `gorm:"column:resolved_at" json:"resolved_at"`
	CreatedAt         time.Time  `gorm:"column:created_at" json:"created_at"`
	UpdatedAt         time.Time  `gorm:"column:updated_at" json:"updated_at"`
}

func (RefundReconciliationCase) TableName() string {
	return "refund_reconciliation_cases"
}

func (c *RefundReconciliationCase) BeforeCreate(tx *gorm.DB) error {
	if c.CaseID == "" {
		c.CaseID = uuid.NewString()
	}
	return nil
}

const (
	RefundReconciliationStatusPending  = "pending"
	RefundReconciliationStatusResolved = "resolved"
)
