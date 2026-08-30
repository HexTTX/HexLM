/******************************************************************************
 *  File: internal/services/client_auth_card_trial.go
 *  Description: Client auth card (trial) login preparation and completion
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-27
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
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"time"

	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const clientAuthUserAppPredicate = "user_id = ? AND app_id = ?"

func (s *ClientAuthService) PrepareCardLogin(input PrepareCardLoginInput) (*PrepareCardLoginResult, error) {
	card, existingUser, err := s.validateCardForLogin(input.AppID, input.CardCode)
	if err != nil {
		return nil, err
	}

	if card.Status == models.CardStatusBound && existingUser != nil {
		return &PrepareCardLoginResult{
			Card:            card,
			User:            existingUser,
			IsCardUsedLogin: true,
		}, nil
	}

	user, isNewUser, err := s.findOrCreateUserForCard(card, input.DeviceID)
	if err != nil {
		return nil, err
	}

	return &PrepareCardLoginResult{
		Card:      card,
		User:      user,
		IsNewUser: isNewUser,
	}, nil
}

// CompleteCardLoginPreSession 完成卡密登录创建会话前的充值、卡密绑定和用户登录元数据写入。
func (s *ClientAuthService) CompleteCardLoginPreSession(input CompleteCardLoginPreSessionInput) error {
	if input.App == nil || input.Card == nil || input.User == nil {
		return gorm.ErrInvalidData
	}
	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}
	if !input.IsCardUsedLogin {
		if _, _, err := NormalizeProductEntitlements(input.Card.Type, input.Card.IsPermanent, input.Card.IsUnlimitedPoints, input.Card.TimeValue, input.Card.PointsValue); err != nil {
			return err
		}
	}

	if err := s.db.Transaction(func(tx *gorm.DB) error {
		return s.completeCardLoginTransaction(tx, input, now)
	}); err != nil {
		return err
	}

	if !input.IsCardUsedLogin {
		input.Card.Status = models.CardStatusBound
		input.Card.UsedBy = &input.User.UserID
		input.Card.UsedAt = &now
		invalidateClientQueryCardCache(input.Card.AppID, input.Card.Code)
	}
	refreshSessionAuthUserCache(s.db, input.User.AppID, input.User.UserID)
	invalidateClientQueryAccountCache(input.User.AppID, input.User.Username)
	return nil
}

func (s *ClientAuthService) completeCardLoginTransaction(tx *gorm.DB, input CompleteCardLoginPreSessionInput, now time.Time) error {
	if !input.IsCardUsedLogin {
		if err := s.applyCardLoginEntitlement(tx, input, now); err != nil {
			return err
		}
	}
	return s.updateCardLoginMetadata(tx, input, now)
}

func (s *ClientAuthService) applyCardLoginEntitlement(tx *gorm.DB, input CompleteCardLoginPreSessionInput, now time.Time) error {
	claim := tx.Model(&models.Card{}).
		Where("card_id = ? AND status = ?", input.Card.CardID, models.CardStatusUnused).
		Updates(map[string]interface{}{
			"status":  models.CardStatusBound,
			"used_by": input.User.UserID,
			"used_at": now,
		})
	if claim.Error != nil {
		return claim.Error
	}
	if claim.RowsAffected == 0 {
		return ErrRechargeCardAlreadyUsed
	}
	if err := completeShopOrderForCardTx(tx, input.Card.CardID, now); err != nil {
		return err
	}
	if input.IsNewUser {
		return tx.Create(input.User).Error
	}
	return rechargeExistingCardLoginUser(tx, input)
}

func rechargeExistingCardLoginUser(tx *gorm.DB, input CompleteCardLoginPreSessionInput) error {
	updates := cardLoginEntitlementUpdates(input.User, input.Card)
	beforeTime := input.User.BalanceTime
	beforePoints := input.User.BalancePoints
	afterTime := beforeTime + input.Card.TimeValue
	afterPoints := beforePoints + input.Card.PointsValue
	if err := tx.Model(&models.LicenseUser{}).
		Where(clientAuthUserAppPredicate, input.User.UserID, input.User.AppID).
		Updates(updates).Error; err != nil {
		return err
	}
	if err := createCardRechargeBalanceLog(tx, input.App.UserID, input.User, input.Card, cardRechargeBalanceChange{
		BeforeTime:   beforeTime,
		BeforePoints: beforePoints,
		AfterTime:    afterTime,
		AfterPoints:  afterPoints,
	}); err != nil {
		return err
	}
	return tx.Where(clientAuthUserAppPredicate, input.User.UserID, input.User.AppID).First(input.User).Error
}

func cardLoginEntitlementUpdates(user *models.LicenseUser, card *models.Card) map[string]interface{} {
	updates := map[string]interface{}{
		"balance_time":   gorm.Expr("balance_time + ?", card.TimeValue),
		"balance_points": gorm.Expr("balance_points + ?", card.PointsValue),
	}
	if card.IsPermanent {
		updates["is_permanent"] = true
		if user.Status == models.UserStatusExpired {
			updates["status"] = models.UserStatusActive
		}
	} else {
		updates["status"] = models.UserStatusActive
	}
	if card.IsUnlimitedPoints {
		updates["is_unlimited_points"] = true
		if user.Status == models.UserStatusExpired {
			updates["status"] = models.UserStatusActive
		}
	}
	return updates
}

func (s *ClientAuthService) updateCardLoginMetadata(tx *gorm.DB, input CompleteCardLoginPreSessionInput, now time.Time) error {
	updateFields := map[string]interface{}{
		"last_login_at": now,
		"last_login_ip": input.IP,
		"login_count":   gorm.Expr("login_count + 1"),
	}
	if input.DeviceID != "" && input.User.DeviceID != input.DeviceID && (!input.App.BindDevice || input.User.DeviceID == "") {
		updateFields["device_id"] = input.DeviceID
	}
	if err := tx.Model(&models.LicenseUser{}).
		Where(clientAuthUserAppPredicate, input.User.UserID, input.User.AppID).
		Updates(updateFields).Error; err != nil {
		return err
	}
	return tx.Where(clientAuthUserAppPredicate, input.User.UserID, input.User.AppID).First(input.User).Error
}

func (s *ClientAuthService) validateCardForLogin(appID, code string) (*models.Card, *models.LicenseUser, error) {
	var card models.Card
	if err := s.db.Where("app_id = ? AND code = ?", appID, code).First(&card).Error; err != nil {
		return nil, nil, fmt.Errorf("卡密不存在")
	}

	if card.UsageType != models.CardUsageLogin {
		return nil, nil, fmt.Errorf("此卡密不支持登录")
	}

	switch card.Status {
	case models.CardStatusUnused:
	case models.CardStatusBound:
		if card.UsedBy != nil {
			var user models.LicenseUser
			if err := s.db.Where("user_id = ?", *card.UsedBy).First(&user).Error; err == nil {
				return &card, &user, nil
			}
		}
		return &card, nil, nil
	case models.CardStatusRecharged:
		return nil, nil, fmt.Errorf("充值卡不可用于登录")
	case models.CardStatusExpired:
		return nil, nil, fmt.Errorf("卡密已过期")
	case models.CardStatusDisabled:
		return nil, nil, fmt.Errorf("卡密已被禁用")
	default:
		return nil, nil, fmt.Errorf("卡密状态异常")
	}

	if card.ExpiresAt != nil && card.ExpiresAt.Before(time.Now()) {
		return nil, nil, fmt.Errorf("卡密已过期")
	}

	return &card, nil, nil
}

func (s *ClientAuthService) findOrCreateUserForCard(card *models.Card, deviceID string) (*models.LicenseUser, bool, error) {
	var user models.LicenseUser
	cardUsername, err := cardUsernameForCode(card.Code)
	if err != nil {
		return nil, false, err
	}
	err = s.db.Where("app_id = ? AND username = ?", card.AppID, cardUsername).First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		userID, err := kit.GenerateUserID()
		if err != nil {
			return nil, false, err
		}
		user = models.LicenseUser{
			UserID:            userID,
			AppID:             card.AppID,
			Username:          cardUsername,
			Status:            models.UserStatusActive,
			BalanceTime:       card.TimeValue,
			BalancePoints:     card.PointsValue,
			IsPermanent:       card.IsPermanent,
			IsUnlimitedPoints: card.IsUnlimitedPoints,
			DeviceID:          deviceID,
		}
		return &user, true, nil
	}
	if err != nil {
		return nil, false, err
	}

	return &user, false, nil
}

// CreateCardLoginSession 完成卡密登录的 session 并发控制和新 session 创建。
func (s *ClientAuthService) CreateCardLoginSession(input CreateCardLoginSessionInput) (*CreateCardLoginSessionResult, error) {
	if input.App == nil || input.User == nil {
		return nil, gorm.ErrInvalidData
	}
	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}

	var result *CreateCardLoginSessionResult
	var cleanupTokens []string
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		var err error
		result, cleanupTokens, err = s.createCardLoginSessionInTransaction(tx, input, now)
		return err
	}); err != nil {
		return nil, err
	}

	deleteSessionTokenCaches(cleanupTokens)
	return result, nil
}

func (s *ClientAuthService) createCardLoginSessionInTransaction(tx *gorm.DB, input CreateCardLoginSessionInput, now time.Time) (*CreateCardLoginSessionResult, []string, error) {
	user := *input.User
	if err := s.lockLoginSessionUser(tx, input.App.AppID, user.UserID, &user); err != nil {
		return nil, nil, err
	}
	cleanupTokens, err := s.controlLoginSessionsInTransaction(tx, input.App, &user, input.DeviceID)
	if err != nil {
		return nil, nil, err
	}
	session, sessionToken, err := newCardLoginSession(&user, input, now)
	if err != nil {
		return nil, nil, err
	}
	if err := tx.Create(session).Error; err != nil {
		return nil, nil, err
	}
	return &CreateCardLoginSessionResult{Session: session, SessionToken: sessionToken}, cleanupTokens, nil
}

func newCardLoginSession(user *models.LicenseUser, input CreateCardLoginSessionInput, now time.Time) (*models.Session, string, error) {
	sessionToken, err := generateAccountSessionToken()
	if err != nil {
		return nil, "", err
	}
	sessionID, err := kit.GenerateSessionID()
	if err != nil {
		return nil, "", err
	}
	return &models.Session{
		SessionID:       sessionID,
		SessionToken:    sessionToken,
		UserID:          user.UserID,
		AppID:           input.App.AppID,
		Status:          models.SessionStatusOnline,
		LastHeartbeatAt: now,
		DeviceID:        input.DeviceID,
		DeviceInfo:      input.DeviceInfo,
		IP:              input.IP,
		UserAgent:       input.UserAgent,
	}, sessionToken, nil
}

// CheckDeviceBlacklist 检查设备是否在黑名单中
func (s *ClientAuthService) CheckDeviceBlacklist(appID, deviceID string) (bool, error) {
	if deviceID == "" {
		return false, nil
	}

	var blacklist models.DeviceBlacklist
	err := s.db.Where("app_id = ? AND device_id = ? AND status = ?", appID, deviceID, models.BlacklistStatusActive).
		First(&blacklist).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, nil
		}
		kit.Logger.Error("检查设备黑名单失败",
			zap.String("app_id", appID),
			zap.String("device_id", deviceID),
			zap.Error(err))
		return false, err
	}

	if blacklist.BannedUntil != nil && time.Now().After(*blacklist.BannedUntil) {
		return false, nil
	}

	return true, nil
}

// CheckTrialLimit 检查试用限制
func (s *ClientAuthService) CheckTrialLimit(app *models.App, deviceID, ip string) (bool, error) {
	return checkTrialLimitWithDB(s.db, app, deviceID, ip)
}

func checkTrialLimitWithDB(db *gorm.DB, app *models.App, deviceID, ip string) (bool, error) {
	if app == nil {
		return false, gorm.ErrInvalidData
	}
	if !app.TrialLimitEnabled {
		return true, nil
	}

	if deviceID != "" {
		var deviceCount int64
		if err := db.Model(&models.TrialRecord{}).
			Where("app_id = ? AND device_id = ?", app.AppID, deviceID).
			Count(&deviceCount).Error; err != nil {
			return false, err
		}
		if deviceCount >= int64(app.TrialLimit) {
			return false, fmt.Errorf("该设备试用次数已达上限（%d次）", app.TrialLimit)
		}
	}

	if ip != "" {
		var ipCount int64
		if err := db.Model(&models.TrialRecord{}).
			Where("app_id = ? AND ip = ?", app.AppID, ip).
			Count(&ipCount).Error; err != nil {
			return false, err
		}
		if ipCount >= int64(app.TrialLimit) {
			return false, fmt.Errorf("该IP地址试用次数已达上限（%d次）", app.TrialLimit)
		}
	}

	return true, nil
}

// CreateTrialRecord 创建客户端试用记录。
func (s *ClientAuthService) CreateTrialRecord(input TrialRecordInput) error {
	trialRecord := models.TrialRecord{
		AppID:    input.AppID,
		DeviceID: input.DeviceID,
		IP:       input.IP,
		Username: input.Username,
		Email:    input.Email,
		Phone:    input.Phone,
	}

	return s.db.Create(&trialRecord).Error
}

// CreateTrialLoginSession 创建试用账号、session 和试用记录。
func (s *ClientAuthService) CreateTrialLoginSession(input CreateTrialLoginSessionInput) (*CreateTrialLoginSessionResult, error) {
	if input.App == nil {
		return nil, gorm.ErrInvalidData
	}
	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}

	username, err := s.generateTrialUsername(input.App.AppID)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrTrialUsernameGenerate, err)
	}

	user := &models.LicenseUser{
		AppID:         input.App.AppID,
		Username:      username,
		Status:        models.UserStatusActive,
		TrialUsed:     true,
		BalanceTime:   input.App.TrialTime,
		BalancePoints: input.App.TrialPoints,
	}
	if input.App.BindDevice && input.DeviceID != "" {
		user.DeviceID = input.DeviceID
		user.UnbindQuota = input.App.DefaultUnbindQuota
	}

	sessionToken, err := generateAccountSessionToken()
	if err != nil {
		return nil, err
	}
	session := &models.Session{
		AppID:           input.App.AppID,
		SessionToken:    sessionToken,
		DeviceID:        input.DeviceID,
		DeviceInfo:      input.DeviceInfo,
		IP:              input.IP,
		UserAgent:       input.UserAgent,
		LastHeartbeatAt: now,
		Status:          models.SessionStatusOnline,
	}

	if err := s.db.Transaction(func(tx *gorm.DB) error {
		return s.createTrialLoginTransaction(tx, input, user, session, now)
	}); err != nil {
		return &CreateTrialLoginSessionResult{
			User:         user,
			Session:      session,
			SessionToken: sessionToken,
			Username:     username,
		}, err
	}

	user.LoginCount = 1
	user.LastLoginAt = &now
	user.LastLoginIP = input.IP

	return &CreateTrialLoginSessionResult{
		User:         user,
		Session:      session,
		SessionToken: sessionToken,
		Username:     username,
	}, nil
}

func (s *ClientAuthService) createTrialLoginTransaction(tx *gorm.DB, input CreateTrialLoginSessionInput, user *models.LicenseUser, session *models.Session, now time.Time) error {
	if err := s.reserveTrialQuota(tx, input); err != nil {
		return err
	}
	if err := tx.Create(user).Error; err != nil {
		return fmt.Errorf("%w: %v", ErrTrialUserCreate, err)
	}
	session.UserID = user.UserID
	if err := tx.Create(session).Error; err != nil {
		return fmt.Errorf("%w: %v", ErrTrialSessionCreate, err)
	}
	if err := tx.Model(user).Updates(map[string]interface{}{
		"login_count":   gorm.Expr("login_count + 1"),
		"last_login_at": now,
		"last_login_ip": input.IP,
	}).Error; err != nil {
		return fmt.Errorf("%w: %v", ErrTrialLoginMetadataUpdate, err)
	}
	return createTrialRecordForLogin(tx, input, user.Username)
}

func (s *ClientAuthService) reserveTrialQuota(tx *gorm.DB, input CreateTrialLoginSessionInput) error {
	if !input.App.TrialLimitEnabled {
		return nil
	}
	var quotaApp models.App
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("app_id = ?", input.App.AppID).
		First(&quotaApp).Error; err != nil {
		return fmt.Errorf("lock trial quota app: %w", err)
	}
	allowed, err := checkTrialLimitWithDB(tx, &quotaApp, input.DeviceID, input.IP)
	if !allowed {
		if err != nil {
			return fmt.Errorf("%w: %v", ErrTrialLimitReached, err)
		}
		return ErrTrialLimitReached
	}
	return err
}

func createTrialRecordForLogin(tx *gorm.DB, input CreateTrialLoginSessionInput, username string) error {
	if err := tx.Create(&models.TrialRecord{
		AppID:    input.App.AppID,
		DeviceID: input.DeviceID,
		IP:       input.IP,
		Username: username,
	}).Error; err != nil {
		return fmt.Errorf("%w: %v", ErrTrialRecordCreate, err)
	}
	return nil
}

func (s *ClientAuthService) generateTrialUsername(appID string) (string, error) {
	for i := 0; i < 5; i++ {
		b := make([]byte, 6)
		if _, err := rand.Read(b); err != nil {
			return "", err
		}

		username := "trial_" + hex.EncodeToString(b)
		var count int64
		if err := s.db.Model(&models.LicenseUser{}).
			Where("app_id = ? AND username = ?", appID, username).
			Count(&count).Error; err != nil {
			return "", err
		}
		if count == 0 {
			return username, nil
		}
	}

	return "", fmt.Errorf("generate unique trial username failed")
}

// CreateRegisterLog 创建客户端注册日志。
