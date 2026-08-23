/******************************************************************************
 *  File: database/models/billing_operation.go
 *  Description: Data models for billing operation, providing BillingOperation
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-07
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

const (
	BillingOperationTypeDeductPoints = "deduct_points"

	BillingOperationStatusSuccess = "success"
	BillingOperationStatusFailed  = "failed"
)

// BillingOperation records idempotent client billing operations.
type BillingOperation struct {
	OperationID    string    `gorm:"primaryKey;type:varchar(36);column:operation_id" json:"operation_id"`
	CreatedAt      time.Time `gorm:"column:created_at" json:"created_at"`
	UpdatedAt      time.Time `gorm:"column:updated_at" json:"updated_at"`
	AppID          string    `gorm:"uniqueIndex:idx_billing_operation_key,priority:1;not null;type:varchar(36);column:app_id" json:"app_id"`
	UserID         string    `gorm:"uniqueIndex:idx_billing_operation_key,priority:2;not null;type:varchar(36);column:user_id" json:"user_id"`
	IdempotencyKey string    `gorm:"uniqueIndex:idx_billing_operation_key,priority:3;not null;size:128;column:idempotency_key" json:"idempotency_key"`
	Type           string    `gorm:"uniqueIndex:idx_billing_operation_key,priority:4;not null;size:32;column:type" json:"type"`
	Amount         int       `gorm:"default:0;column:amount" json:"amount"`
	BalanceTime    int       `gorm:"default:0;column:balance_time" json:"balance_time"`
	BalancePoints  int       `gorm:"default:0;column:balance_points" json:"balance_points"`
	Status         string    `gorm:"size:20;not null;column:status" json:"status"`
	ErrorMessage   string    `gorm:"size:255;column:error_message" json:"error_message"`
}

func (BillingOperation) TableName() string {
	return "billing_operations"
}

func (o *BillingOperation) BeforeCreate(tx *gorm.DB) error {
	if o.OperationID == "" {
		o.OperationID = uuid.New().String()
	}
	return nil
}
