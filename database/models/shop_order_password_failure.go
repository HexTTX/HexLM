/******************************************************************************
 *  File: database/models/shop_order_password_failure.go
 *  Description: Data models for shop / order / password, providing ShopOrderPasswordFailure
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-22
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package models

import "time"

// ShopOrderPasswordFailure stores the shared failed-password window for a
// domain-separated source/order key. The key is a digest and never contains
// raw order identifiers, addresses, source IPs, or passwords.
type ShopOrderPasswordFailure struct {
	Key             string     `gorm:"primaryKey;type:varchar(128);column:key" json:"-"`
	FailedAttempts  int        `gorm:"not null;default:0;column:failed_attempts" json:"-"`
	WindowStartedAt *time.Time `gorm:"column:window_started_at" json:"-"`
	CooldownUntil   *time.Time `gorm:"index:idx_shop_order_password_failure_cooldown;column:cooldown_until" json:"-"`
	CreatedAt       time.Time  `gorm:"column:created_at" json:"-"`
	UpdatedAt       time.Time  `gorm:"column:updated_at" json:"-"`
}

func (ShopOrderPasswordFailure) TableName() string { return "shop_order_password_failures" }
