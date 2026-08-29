/******************************************************************************
 *  File: internal/services/usage_settlement_service.go
 *  Description: Business service for service, providing UsageSettlementService and related types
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

package services

import (
	"fmt"
	"time"

	"hexlm/database/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// settlementOwnershipPredicate 是结算会话归属的公共 SQL 谓词。
const settlementOwnershipPredicate = "session_id = ? AND app_id = ? AND user_id = ?"
const settlementUserAppPredicate = "user_id = ? AND app_id = ?"
const settlementOnlineSessionPredicate = "app_id = ? AND user_id = ? AND status = ?"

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
	DeductedTime    int
	BalanceTime     int
	SettledUntil    time.Time
	SettledSessions int
}

type settlementCursorUpdate struct {
	SessionID    string
	Cursor       time.Time
	SettledUntil time.Time
	Elapsed      int
}

type settlementCursorUpdateBatch struct {
	SessionIDs   []string
	Cursor       time.Time
	SettledUntil time.Time
	Elapsed      int
}

// SettleTimeUsage deducts unsettled time usage for a time-billed session.
func (s *UsageSettlementService) SettleTimeUsage(app *models.App, session *models.Session, user *models.LicenseUser, now time.Time) (*UsageSettlementResult, error) {
	return s.SettleTimeUsageWithTrigger(app, session, user, now, "usage_settlement")
}

// SettleTimeUsageGroupWithTrigger deducts unsettled time usage for multiple sessions
// owned by the same app/user pair in one transaction.
func (s *UsageSettlementService) SettleTimeUsageGroupWithTrigger(app *models.App, sessions []*models.Session, user *models.LicenseUser, now time.Time, trigger string) (*UsageSettlementResult, error) {
	return s.settleTimeUsageGroupWithTriggerAfterCommit(app, sessions, user, now, trigger, nil)
}

// settleTimeUsageGroupWithTriggerAfterCommit invokes afterCommit immediately
// after its durable transaction commits and before cache or in-memory updates.
func (s *UsageSettlementService) settleTimeUsageGroupWithTriggerAfterCommit(app *models.App, sessions []*models.Session, user *models.LicenseUser, now time.Time, trigger string, afterCommit func()) (*UsageSettlementResult, error) { // NOSONAR: transaction stages intentionally remain visible for settlement auditing.
	if app == nil || user == nil {
		return nil, fmt.Errorf("缺少计时结算上下文")
	}
	if now.IsZero() {
		now = time.Now()
	}
	if trigger == "" {
		trigger = "usage_settlement"
	}

	result := &UsageSettlementResult{
		BalanceTime: user.BalanceTime,
	}
	if app.BillingMode != "time" || len(sessions) == 0 {
		return result, nil
	}

	settledUser := *user
	settledSessions := make(map[string]models.Session, len(sessions))
	var offlineTokens []string
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		var lockedUser models.LicenseUser
		if err := lockSettlementUser(tx, user.UserID, app.AppID, &lockedUser); err != nil {
			return err
		}

		sessionIDs := make([]string, 0, len(sessions))
		for _, session := range sessions {
			if session == nil || session.AppID != app.AppID || session.UserID != user.UserID {
				continue
			}
			sessionIDs = append(sessionIDs, session.SessionID)
		}
		if len(sessionIDs) == 0 {
			settledUser = lockedUser
			result.BalanceTime = lockedUser.BalanceTime
			return nil
		}

		var storedSessionRows []models.Session
		if err := tx.Where("session_id IN ? AND app_id = ? AND user_id = ?", sessionIDs, app.AppID, user.UserID).Find(&storedSessionRows).Error; err != nil {
			return err
		}
		storedByID := make(map[string]models.Session, len(storedSessionRows))
		for i := range storedSessionRows {
			storedByID[storedSessionRows[i].SessionID] = storedSessionRows[i]
		}

		cursorUpdates := make([]settlementCursorUpdate, 0, len(storedSessionRows))
		for _, session := range sessions {
			if session == nil || session.AppID != app.AppID || session.UserID != user.UserID {
				continue
			}
			storedSession, ok := storedByID[session.SessionID]
			if !ok {
				continue
			}
			settledUntil := billableSessionTime(&storedSession, now)
			if result.SettledUntil.IsZero() || settledUntil.After(result.SettledUntil) {
				result.SettledUntil = settledUntil
			}

			cursor := storedSession.LastSettledAt
			if cursor.IsZero() {
				cursorUpdates = append(cursorUpdates, settlementCursorUpdate{
					SessionID:    storedSession.SessionID,
					Cursor:       cursor,
					SettledUntil: settledUntil,
					Elapsed:      0,
				})
				continue
			}
			if !settledUntil.After(cursor) {
				settledSessions[storedSession.SessionID] = storedSession
				continue
			}

			elapsed := int(settledUntil.Sub(cursor).Minutes())
			if elapsed <= 0 {
				settledSessions[storedSession.SessionID] = storedSession
				continue
			}

			cursorUpdates = append(cursorUpdates, settlementCursorUpdate{
				SessionID:    storedSession.SessionID,
				Cursor:       cursor,
				SettledUntil: settledUntil,
				Elapsed:      elapsed,
			})
		}

		totalElapsed := 0
		for _, batch := range groupSettlementCursorUpdates(cursorUpdates) {
			for _, sessionID := range batch.SessionIDs {
				query := tx.Model(&models.Session{}).Where(settlementOwnershipPredicate, sessionID, app.AppID, user.UserID)
				if batch.Cursor.IsZero() {
					query = query.Where("last_settled_at = ? OR last_settled_at IS NULL", batch.Cursor)
				} else {
					query = query.Where("last_settled_at = ?", batch.Cursor)
				}
				cursorUpdate := query.Update("last_settled_at", batch.SettledUntil)
				if cursorUpdate.Error != nil {
					return cursorUpdate.Error
				}
				if cursorUpdate.RowsAffected == 0 {
					continue
				}
				if batch.Elapsed > 0 {
					totalElapsed += batch.Elapsed
					result.SettledSessions++
				}
				storedSession := storedByID[sessionID]
				storedSession.LastSettledAt = batch.SettledUntil
				settledSessions[sessionID] = storedSession
			}
		}

		if totalElapsed <= 0 {
			settledUser = lockedUser
			result.BalanceTime = lockedUser.BalanceTime
			return nil
		}
		if lockedUser.IsPermanent {
			settledUser = lockedUser
			result.BalanceTime = lockedUser.BalanceTime
			return nil
		}

		actualDeduction := totalElapsed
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
		if newBalance <= 0 && actualDeduction > 0 && !app.AllowExpiredLogin {
			if err := tx.Model(&models.Session{}).
				Where(settlementOnlineSessionPredicate, app.AppID, lockedUser.UserID, models.SessionStatusOnline).
				Pluck("session_token", &offlineTokens).Error; err != nil {
				return err
			}
			if err := tx.Model(&models.Session{}).
				Where(settlementOnlineSessionPredicate, app.AppID, lockedUser.UserID, models.SessionStatusOnline).
				Update("status", models.SessionStatusOffline).Error; err != nil {
				return err
			}
		}
		if err := updateSettlementUser(tx, &lockedUser, updates); err != nil {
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
				RelatedType:   "usage_settlement_group",
				RelatedID:     lockedUser.UserID,
				Remark:        fmt.Sprintf("trigger=%s; sessions=%d; settled_at=%s", trigger, result.SettledSessions, result.SettledUntil.Format(time.RFC3339)),
			}
			if err := tx.Create(&balanceLog).Error; err != nil {
				return err
			}
		}

		lockedUser.BalanceTime = newBalance
		settledUser = lockedUser
		result.DeductedTime = actualDeduction
		result.BalanceTime = newBalance
		return nil
	}); err != nil {
		return nil, err
	}
	if afterCommit != nil {
		afterCommit()
	}

	user.BalanceTime = settledUser.BalanceTime
	user.IsPermanent = settledUser.IsPermanent
	user.IsUnlimitedPoints = settledUser.IsUnlimitedPoints
	user.Status = settledUser.Status
	if cachedUser := refreshSessionAuthUserCache(s.db, app.AppID, user.UserID); cachedUser != nil {
		user.BalanceTime = cachedUser.BalanceTime
		user.BalancePoints = cachedUser.BalancePoints
		user.IsPermanent = cachedUser.IsPermanent
		user.IsUnlimitedPoints = cachedUser.IsUnlimitedPoints
		user.Status = cachedUser.Status
	}
	for _, session := range sessions {
		if session == nil {
			continue
		}
		if settledSession, ok := settledSessions[session.SessionID]; ok {
			session.LastSettledAt = settledSession.LastSettledAt
			session.LastHeartbeatAt = settledSession.LastHeartbeatAt
			if settledSession.Status != "" {
				session.Status = settledSession.Status
			}
		}
	}
	deleteSessionTokenCaches(offlineTokens)
	return result, nil
}

func groupSettlementCursorUpdates(updates []settlementCursorUpdate) []settlementCursorUpdateBatch {
	batches := make([]settlementCursorUpdateBatch, 0, len(updates))
	indexByKey := make(map[string]int, len(updates))
	for _, update := range updates {
		if update.SessionID == "" {
			continue
		}
		key := fmt.Sprintf("%d:%d:%d", update.Cursor.UnixNano(), update.SettledUntil.UnixNano(), update.Elapsed)
		if index, ok := indexByKey[key]; ok {
			batches[index].SessionIDs = append(batches[index].SessionIDs, update.SessionID)
			continue
		}
		indexByKey[key] = len(batches)
		batches = append(batches, settlementCursorUpdateBatch{
			SessionIDs:   []string{update.SessionID},
			Cursor:       update.Cursor,
			SettledUntil: update.SettledUntil,
			Elapsed:      update.Elapsed,
		})
	}
	return batches
}

// SettleTimeUsageWithTrigger deducts unsettled time usage and records its trigger in the balance ledger.
func (s *UsageSettlementService) SettleTimeUsageWithTrigger(app *models.App, session *models.Session, user *models.LicenseUser, now time.Time, trigger string) (*UsageSettlementResult, error) { // NOSONAR: single-session settlement preserves explicit state and rollback branches.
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
		if err := tx.Where(settlementOwnershipPredicate, session.SessionID, app.AppID, user.UserID).First(&storedSession).Error; err != nil {
			return err
		}

		settledUntil := billableSessionTime(&storedSession, now)
		result.SettledUntil = settledUntil

		var lockedUser models.LicenseUser
		if err := lockSettlementUser(tx, user.UserID, app.AppID, &lockedUser); err != nil {
			return err
		}
		result.BalanceTime = lockedUser.BalanceTime
		settledUser = lockedUser

		cursor := storedSession.LastSettledAt
		if cursor.IsZero() {
			cursorUpdate := tx.Model(&models.Session{}).
				Where(settlementOwnershipPredicate, storedSession.SessionID, app.AppID, user.UserID).
				Where("last_settled_at IS NULL OR last_settled_at = ?", cursor).
				Update("last_settled_at", settledUntil)
			if cursorUpdate.Error != nil {
				return cursorUpdate.Error
			}
			if cursorUpdate.RowsAffected == 0 {
				var currentSession models.Session
				if err := tx.Where(settlementOwnershipPredicate, storedSession.SessionID, app.AppID, user.UserID).First(&currentSession).Error; err != nil {
					return err
				}
				result.SettledUntil = currentSession.LastSettledAt
				settledSession = currentSession
				return nil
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
			Where("session_id = ? AND app_id = ? AND user_id = ? AND last_settled_at = ?", storedSession.SessionID, app.AppID, user.UserID, cursor).
			Update("last_settled_at", settledUntil)
		if cursorUpdate.Error != nil {
			return cursorUpdate.Error
		}
		if cursorUpdate.RowsAffected == 0 {
			if err := lockSettlementUser(tx, user.UserID, app.AppID, &lockedUser); err != nil {
				return err
			}
			var currentSession models.Session
			if err := tx.Where(settlementOwnershipPredicate, storedSession.SessionID, app.AppID, user.UserID).First(&currentSession).Error; err != nil {
				return err
			}
			result.DeductedTime = 0
			result.BalanceTime = lockedUser.BalanceTime
			result.SettledUntil = currentSession.LastSettledAt
			settledUser = lockedUser
			settledSession = currentSession
			return nil
		}
		if lockedUser.IsPermanent {
			if err := tx.Where(settlementOwnershipPredicate, storedSession.SessionID, app.AppID, user.UserID).First(&storedSession).Error; err != nil {
				return err
			}
			result.DeductedTime = 0
			result.BalanceTime = lockedUser.BalanceTime
			result.SettledUntil = storedSession.LastSettledAt
			settledUser = lockedUser
			settledSession = storedSession
			return nil
		}
		if newBalance <= 0 && actualDeduction > 0 && !app.AllowExpiredLogin {
			if err := tx.Model(&models.Session{}).
				Where(settlementOnlineSessionPredicate, app.AppID, lockedUser.UserID, models.SessionStatusOnline).
				Pluck("session_token", &offlineTokens).Error; err != nil {
				return err
			}
			if err := tx.Model(&models.Session{}).
				Where(settlementOnlineSessionPredicate, app.AppID, lockedUser.UserID, models.SessionStatusOnline).
				Update("status", models.SessionStatusOffline).Error; err != nil {
				return err
			}
			session.Status = models.SessionStatusOffline
		}
		if err := updateSettlementUser(tx, &lockedUser, updates); err != nil {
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
		if err := tx.Where(settlementOwnershipPredicate, storedSession.SessionID, app.AppID, user.UserID).First(&storedSession).Error; err != nil {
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

func lockSettlementUser(tx *gorm.DB, userID, appID string, user *models.LicenseUser) error {
	return tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where(settlementUserAppPredicate, userID, appID).
		First(user).Error
}

func updateSettlementUser(tx *gorm.DB, user *models.LicenseUser, updates map[string]interface{}) error {
	return tx.Model(&models.LicenseUser{}).
		Where(settlementUserAppPredicate, user.UserID, user.AppID).
		Updates(updates).Error
}
