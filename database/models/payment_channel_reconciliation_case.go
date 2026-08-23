/******************************************************************************
 *  File: database/models/payment_channel_reconciliation_case.go
 *  Description: Data models for payment / reconciliation, providing PaymentChannelReconciliationCase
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

// PaymentChannelReconciliationCase preserves legacy orders whose concrete
// payment channel cannot be proved from the historical data.
type PaymentChannelReconciliationCase struct {
	CaseID            string     `gorm:"primaryKey;type:varchar(36);column:case_id" json:"id"`
	OrderID           string     `gorm:"uniqueIndex:idx_payment_channel_reconciliation_order;not null;type:varchar(36);column:order_id" json:"order_id"`
	OrderNo           string     `gorm:"not null;size:32;column:order_no" json:"order_no"`
	AppID             string     `gorm:"index;not null;type:varchar(36);column:app_id" json:"app_id"`
	PaymentMethod     string     `gorm:"size:20;column:payment_method" json:"payment_method"`
	Reason            string     `gorm:"size:255;not null;column:reason" json:"reason"`
	Status            string     `gorm:"size:20;not null;default:'pending';column:status;index" json:"status"`
	ResolvedChannelID *string    `gorm:"type:varchar(36);column:resolved_channel_id" json:"resolved_channel_id,omitempty"`
	ResolvedBy        *string    `gorm:"type:varchar(36);column:resolved_by" json:"resolved_by,omitempty"`
	ResolvedAt        *time.Time `gorm:"column:resolved_at" json:"resolved_at,omitempty"`
	CreatedAt         time.Time  `gorm:"column:created_at" json:"created_at"`
	UpdatedAt         time.Time  `gorm:"column:updated_at" json:"updated_at"`
}

func (PaymentChannelReconciliationCase) TableName() string {
	return "payment_channel_reconciliation_cases"
}

func (c *PaymentChannelReconciliationCase) BeforeCreate(tx *gorm.DB) error {
	if c.CaseID == "" {
		c.CaseID = uuid.NewString()
	}
	return nil
}

const (
	PaymentChannelReconciliationStatusPending  = "pending"
	PaymentChannelReconciliationStatusResolved = "resolved"
)
