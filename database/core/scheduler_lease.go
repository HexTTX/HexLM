package core

import (
	"fmt"
	"os"
	"time"

	"hexlm/database/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func SchedulerLeaseOwnerID() string {
	if ownerID := os.Getenv("HEXLM_INSTANCE_ID"); ownerID != "" {
		return ownerID
	}
	hostname, err := os.Hostname()
	if err != nil || hostname == "" {
		hostname = "hexlm"
	}
	return fmt.Sprintf("%s:%d", hostname, os.Getpid())
}

func AcquireSchedulerLease(db *gorm.DB, taskName, ownerID string, now time.Time, ttl time.Duration) (bool, error) {
	lease := models.SchedulerLease{TaskName: taskName, OwnerID: ownerID, ExpiresAt: now.Add(ttl), UpdatedAt: now}
	if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&lease).Error; err != nil {
		return false, err
	}
	result := db.Model(&models.SchedulerLease{}).Where("task_name = ? AND (owner_id = ? OR expires_at <= ?)", taskName, ownerID, now).Updates(map[string]interface{}{"owner_id": ownerID, "expires_at": now.Add(ttl), "updated_at": now})
	if result.Error != nil {
		return false, result.Error
	}
	return result.RowsAffected > 0, nil
}

// ReleaseSchedulerLease releases only a lease still owned by this process.
func ReleaseSchedulerLease(db *gorm.DB, taskName, ownerID string) error {
	return db.Where("task_name = ? AND owner_id = ?", taskName, ownerID).
		Delete(&models.SchedulerLease{}).Error
}
