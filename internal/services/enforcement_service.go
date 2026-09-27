package services

import (
	"context"
	"errors"
	"time"

	"hexlm/database/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ErrNoActiveHold is returned when a release finds no manual hold in effect.
var ErrNoActiveHold = errors.New("no active manual hold")

// EnforcementService records enforcement taken against identities. Only the manual hold is
// built so far; the risk engine's actions arrive with the terminal protocol.
type EnforcementService struct {
	db *gorm.DB
}

// NewEnforcementService creates an enforcement store. A DB may be injected for tests.
func NewEnforcementService(db ...*gorm.DB) *EnforcementService {
	return &EnforcementService{db: selectServiceDB(db...)}
}

// WithContext returns a service whose database work honors ctx.
func (s *EnforcementService) WithContext(ctx context.Context) *EnforcementService {
	if ctx == nil {
		return s
	}
	return &EnforcementService{db: s.db.WithContext(ctx)}
}

// Hold blocks every request of an identity until someone releases it. Holding an identity that is
// already held returns the hold in effect instead of stacking a second one.
func (s *EnforcementService) Hold(appID, endUserID string, now time.Time) (*models.EnforcementRecord, error) {
	var record *models.EnforcementRecord
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if _, err := getEndUserInTx(tx, appID, endUserID); err != nil {
			return err
		}
		existing, err := activeHoldInTx(tx, appID, endUserID)
		if err != nil {
			return err
		}
		if existing != nil {
			record = existing
			return nil
		}
		held := endUserID
		record = &models.EnforcementRecord{
			RecordID: uuid.NewString(), EndUserID: &held, AppID: appID, Action: models.EnforceHold,
			TriggeredByTag: models.EnforceTagManualHold, OccurredAt: now, Status: models.EnforceStatusActive,
		}
		return tx.Create(record).Error
	})
	if err != nil {
		return nil, err
	}
	return record, nil
}

// Release ends the manual hold of an identity; ReleasedAt keeps a manual release apart from expiry.
func (s *EnforcementService) Release(appID, endUserID string, now time.Time) error {
	result := s.db.Model(&models.EnforcementRecord{}).
		Where("app_id = ? AND end_user_id = ? AND action = ? AND triggered_by_tag = ? AND status = ?",
			appID, endUserID, models.EnforceHold, models.EnforceTagManualHold, models.EnforceStatusActive).
		Updates(map[string]any{"status": models.EnforceStatusReleased, "released_at": now})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrNoActiveHold
	}
	return nil
}

// ActiveHold returns the manual hold in effect, or nil when the identity is not held.
func (s *EnforcementService) ActiveHold(appID, endUserID string) (*models.EnforcementRecord, error) {
	return activeHoldInTx(s.db, appID, endUserID)
}

func activeHoldInTx(tx *gorm.DB, appID, endUserID string) (*models.EnforcementRecord, error) {
	var record models.EnforcementRecord
	err := tx.Where("app_id = ? AND end_user_id = ? AND action = ? AND triggered_by_tag = ? AND status = ?",
		appID, endUserID, models.EnforceHold, models.EnforceTagManualHold, models.EnforceStatusActive).
		Order("occurred_at DESC").Take(&record).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &record, nil
}

func getEndUserInTx(tx *gorm.DB, appID, endUserID string) (*models.EndUser, error) {
	var endUser models.EndUser
	err := tx.Where("app_id = ? AND end_user_id = ?", appID, endUserID).Take(&endUser).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrEndUserNotFound
	}
	if err != nil {
		return nil, err
	}
	return &endUser, nil
}

// reachableEndUsers selects the identities of a line that are not under a manual hold, the
// audience of anything the owner sends to the whole line.
func reachableEndUsers(db *gorm.DB, appID string) *gorm.DB {
	held := db.Model(&models.EnforcementRecord{}).Select("end_user_id").
		Where("app_id = ? AND end_user_id IS NOT NULL AND action = ? AND triggered_by_tag = ? AND status = ?",
			appID, models.EnforceHold, models.EnforceTagManualHold, models.EnforceStatusActive)
	return db.Model(&models.EndUser{}).Where("app_id = ? AND end_user_id NOT IN (?)", appID, held)
}
