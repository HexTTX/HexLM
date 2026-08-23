/******************************************************************************
 *  File: database/models/order_fulfillment_reconciliation_case.go
 *  Description: Data models for order / fulfillment / reconciliation, providing OrderFulfillmentReconciliationCase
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

// OrderFulfillmentReconciliationCase preserves historical terminal orders
// whose entitlement ledger evidence is missing for explicit review.
type OrderFulfillmentReconciliationCase struct {
	CaseID           string     `gorm:"primaryKey;type:varchar(36);column:case_id" json:"id"`
	OrderID          string     `gorm:"not null;type:varchar(36);column:order_id;uniqueIndex:idx_order_fulfillment_reconciliation_order" json:"order_id"`
	OrderNo          string     `gorm:"not null;size:32;column:order_no" json:"order_no"`
	AppID            string     `gorm:"not null;type:varchar(36);column:app_id;index" json:"app_id"`
	UserID           string     `gorm:"type:varchar(36);column:user_id;index" json:"user_id"`
	OriginalStatus   string     `gorm:"not null;size:20;column:original_status" json:"original_status"`
	Reason           string     `gorm:"not null;size:255;column:reason" json:"reason"`
	Status           string     `gorm:"not null;size:20;default:'pending';column:status;index" json:"status"`
	ResolutionReason string     `gorm:"size:500;column:resolution_reason" json:"resolution_reason"`
	ResolvedBy       string     `gorm:"type:varchar(36);column:resolved_by" json:"resolved_by"`
	ResolvedAt       *time.Time `gorm:"column:resolved_at" json:"resolved_at"`
	CreatedAt        time.Time  `gorm:"column:created_at" json:"created_at"`
	UpdatedAt        time.Time  `gorm:"column:updated_at" json:"updated_at"`
}

func (OrderFulfillmentReconciliationCase) TableName() string {
	return "order_fulfillment_reconciliation_cases"
}

func (c *OrderFulfillmentReconciliationCase) BeforeCreate(tx *gorm.DB) error {
	if c.CaseID == "" {
		c.CaseID = uuid.NewString()
	}
	return nil
}

const (
	OrderFulfillmentReconciliationStatusPending  = "pending"
	OrderFulfillmentReconciliationStatusResolved = "resolved"
)
