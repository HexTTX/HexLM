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
	return s.SettleTimeUsageWithTrigger(app, session, user, now, "usage_settlement")
}

// SettleTimeUsageWithTrigger deducts unsettled time usage and records its trigger in the balance ledger.
func (s *UsageSettlementService) SettleTimeUsageWithTrigger(app *models.App, session *models.Session, user *models.LicenseUser, now time.Time, trigger string) (*UsageSettlementResult, error) {
	if app == nil || session == nil || user == nil {
		return nil, fmt.Errorf("缺少计时结算上下文")
	}
	if now.IsZero() {
		now = time.Now()
	}
	if trigger == "" {
		trigger = "usage_settlement"
	}

	result := &UsageSettlementResult{
		BalanceTime:  user.BalanceTime,
		SettledUntil: session.LastSettledAt,
	}
	if app.BillingMode != "time" {
		return result, nil
	}

	settledUser := *user
	var settledSession models.Session
	var offlineTokens []string
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		var storedSession models.Session
		if err := tx.Where("session_id = ?", session.SessionID).First(&storedSession).Error; err != nil {
			return err
		}

		settledUntil := billableSessionTime(&storedSession, now)
		result.SettledUntil = settledUntil

		cursor := storedSession.LastSettledAt
		if cursor.IsZero() {
			if err := tx.Model(&models.Session{}).
				Where("session_id = ?", storedSession.SessionID).
				Update("last_settled_at", settledUntil).Error; err != nil {
				return err
			}
			storedSession.LastSettledAt = settledUntil
			settledSession = storedSession
			return nil
		}
		if !settledUntil.After(cursor) {
			settledSession = storedSession
			return nil
		}

		elapsed := int(settledUntil.Sub(cursor).Minutes())
		if elapsed <= 0 {
			settledSession = storedSession
			return nil
		}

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
		}
		cursorUpdate := tx.Model(&models.Session{}).
			Where("session_id = ? AND last_settled_at = ?", storedSession.SessionID, cursor).
			Update("last_settled_at", settledUntil)
		if cursorUpdate.Error != nil {
			return cursorUpdate.Error
		}
		if cursorUpdate.RowsAffected == 0 {
			result.DeductedTime = 0
			result.BalanceTime = user.BalanceTime
			result.SettledUntil = storedSession.LastSettledAt
			settledSession = storedSession
			return nil
		}
		if newBalance <= 0 && actualDeduction > 0 && !app.AllowExpiredLogin {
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
		if err := tx.Model(&models.LicenseUser{}).
			Where("user_id = ? AND app_id = ?", lockedUser.UserID, lockedUser.AppID).
			Updates(updates).Error; err != nil {
			return err
		}
		if actualDeduction > 0 {
			balanceLog := models.BalanceLog{
				UserID:        app.UserID,
				AppID:         app.AppID,
				LicenseUserID: lockedUser.UserID,
				Username:      lockedUser.Username,
				Type:          models.BalanceLogTypeDeduct,
				TimeChange:    -actualDeduction,
				BeforeTime:    lockedUser.BalanceTime,
				BeforePoints:  lockedUser.BalancePoints,
				AfterTime:     newBalance,
				AfterPoints:   lockedUser.BalancePoints,
				RelatedType:   "usage_settlement",
				RelatedID:     storedSession.SessionID,
				Remark:        fmt.Sprintf("trigger=%s; settled_at=%s", trigger, settledUntil.Format(time.RFC3339)),
			}
			if err := tx.Create(&balanceLog).Error; err != nil {
				return err
			}
		}
		if err := tx.Where("session_id = ?", storedSession.SessionID).First(&storedSession).Error; err != nil {
			return err
		}

		lockedUser.BalanceTime = newBalance
		settledUser = lockedUser
		settledSession = storedSession
		result.DeductedTime = actualDeduction
		result.BalanceTime = newBalance
		result.SettledUntil = settledUntil
		return nil
	}); err != nil {
		return nil, err
	}

	user.BalanceTime = settledUser.BalanceTime
	user.Status = settledUser.Status
	if cachedUser := refreshSessionAuthUserCache(s.db, app.AppID, user.UserID); cachedUser != nil {
		user.BalanceTime = cachedUser.BalanceTime
		user.BalancePoints = cachedUser.BalancePoints
		user.Status = cachedUser.Status
	}
	if !settledSession.LastSettledAt.IsZero() {
		session.LastSettledAt = settledSession.LastSettledAt
	}
	if !settledSession.LastHeartbeatAt.IsZero() {
		session.LastHeartbeatAt = settledSession.LastHeartbeatAt
	}
	if settledSession.Status != "" {
		session.Status = settledSession.Status
	}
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
