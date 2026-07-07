package services

import (
	"fmt"
	"time"

	"hexlm/database/models"

	"gorm.io/gorm"
)

// UsageSettlementService settles billable usage outside the heartbeat hot path.
type UsageSettlementService struct {
	db *gorm.DB
}

// NewUsageSettlementService creates a usage settlement service.
func NewUsageSettlementService(db ...*gorm.DB) *UsageSettlementService {
	return &UsageSettlementService{db: selectServiceDB(db...)}
}

// UsageSettlementResult describes the outcome of a time-usage settlement.
type UsageSettlementResult struct {
	DeductedTime int
	BalanceTime  int
	SettledUntil time.Time
}

// SettleTimeUsage deducts unsettled time usage for a time-billed session.
func (s *UsageSettlementService) SettleTimeUsage(app *models.App, session *models.Session, user *models.LicenseUser, now time.Time) (*UsageSettlementResult, error) {
	if app == nil || session == nil || user == nil {
		return nil, fmt.Errorf("缺少计时结算上下文")
	}
	if now.IsZero() {
		now = time.Now()
	}

	result := &UsageSettlementResult{
		BalanceTime:  user.BalanceTime,
		SettledUntil: session.LastSettledAt,
	}
	if app.BillingMode != "time" {
		return result, nil
	}

	settledUntil := billableSessionTime(session, now)
	result.SettledUntil = settledUntil

	cursor := session.LastSettledAt
	if cursor.IsZero() {
		cursor = settledUntil
		if err := s.persistSessionSettlement(session, settledUntil); err != nil {
			return nil, err
		}
		return result, nil
	}
	if !settledUntil.After(cursor) {
		return result, nil
	}

	elapsed := int(settledUntil.Sub(cursor).Minutes())
	if elapsed <= 0 {
		return result, nil
	}

	var settledUser models.LicenseUser
	var offlineTokens []string
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		var lockedUser models.LicenseUser
		if err := tx.Where("user_id = ? AND app_id = ?", user.UserID, app.AppID).First(&lockedUser).Error; err != nil {
			return err
		}

		actualDeduction := elapsed
		if actualDeduction > lockedUser.BalanceTime {
			actualDeduction = lockedUser.BalanceTime
		}
		if actualDeduction < 0 {
			actualDeduction = 0
		}

		newBalance := lockedUser.BalanceTime - actualDeduction
		updates := map[string]interface{}{"balance_time": newBalance}
		if newBalance <= 0 && actualDeduction > 0 {
			updates["status"] = models.UserStatusExpired
			lockedUser.Status = models.UserStatusExpired
			if !app.AllowExpiredLogin {
				if err := tx.Model(&models.Session{}).
					Where("app_id = ? AND user_id = ? AND status = ?", app.AppID, lockedUser.UserID, models.SessionStatusOnline).
					Pluck("session_token", &offlineTokens).Error; err != nil {
					return err
				}
				if err := tx.Model(&models.Session{}).
					Where("app_id = ? AND user_id = ? AND status = ?", app.AppID, lockedUser.UserID, models.SessionStatusOnline).
					Update("status", models.SessionStatusOffline).Error; err != nil {
					return err
				}
				session.Status = models.SessionStatusOffline
			}
		}
		if err := tx.Model(&models.LicenseUser{}).
			Where("user_id = ? AND app_id = ?", lockedUser.UserID, lockedUser.AppID).
			Updates(updates).Error; err != nil {
			return err
		}
		if err := tx.Model(&models.Session{}).
			Where("session_id = ?", session.SessionID).
			Update("last_settled_at", settledUntil).Error; err != nil {
			return err
		}

		lockedUser.BalanceTime = newBalance
		settledUser = lockedUser
		result.DeductedTime = actualDeduction
		result.BalanceTime = newBalance
		result.SettledUntil = settledUntil
		return nil
	}); err != nil {
		return nil, err
	}

	user.BalanceTime = settledUser.BalanceTime
	user.Status = settledUser.Status
	session.LastSettledAt = settledUntil
	deleteSessionTokenCaches(offlineTokens)
	return result, nil
}

func billableSessionTime(session *models.Session, now time.Time) time.Time {
	settledUntil := session.LastHeartbeatAt
	if settledUntil.IsZero() || settledUntil.After(now) {
		return now
	}
	return settledUntil
}

func (s *UsageSettlementService) persistSessionSettlement(session *models.Session, settledUntil time.Time) error {
	session.LastSettledAt = settledUntil
	return s.db.Model(&models.Session{}).
		Where("session_id = ?", session.SessionID).
		Update("last_settled_at", settledUntil).Error
}
