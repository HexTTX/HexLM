/******************************************************************************
 *  File: database/models/scheduler_lease.go
 *  Description: Data models for scheduler / lease, providing SchedulerLease
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-26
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

// SchedulerLease records the current owner of a cluster-wide scheduler task.
type SchedulerLease struct {
	TaskName  string    `gorm:"primaryKey;size:64;column:task_name" json:"task_name"`
	OwnerID   string    `gorm:"size:64;not null;column:owner_id" json:"owner_id"`
	ExpiresAt time.Time `gorm:"index;column:expires_at" json:"expires_at"`
	UpdatedAt time.Time `gorm:"column:updated_at" json:"updated_at"`
}

func (SchedulerLease) TableName() string { return "scheduler_leases" }
