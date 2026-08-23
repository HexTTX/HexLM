/******************************************************************************
 *  File: internal/services/recharge_service.go
 *  Description: Business service for recharge / service, providing RechargeService and related types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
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
	"errors"
	"fmt"
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

var (
	ErrRechargeCardNotExist       = errors.New("recharge card not exist")
	ErrRechargeCardNotForRecharge = errors.New("recharge card not for recharge")
	ErrRechargeCardAlreadyUsed    = errors.New("recharge card already used")
	ErrRechargeCardExpired        = errors.New("recharge card expired")
	ErrRechargeAccountDisabled    = errors.New("recharge account disabled")
)

const rechargeCardUnavailableMessage = "卡密已使用或已过期"

// RechargeService 客户端卡密充值服务。
type RechargeService struct {
	db *gorm.DB
}

// NewRechargeService 创建充值服务实例。允许注入 DB，便于测试和后续迁移；无参时使用默认 DB。
func NewRechargeService(db ...*gorm.DB) *RechargeService {
	selectedDB := selectServiceDB(db...)
	return &RechargeService{db: selectedDB}
}

// RechargePreviewResult 充值预览结果。
type RechargePreviewResult struct {
	CanRecharge       bool
	Reason            string
	Message           string
	Card              *models.Card
	BeforeTime        int
	BeforePoints      int
	AfterTime         int
	AfterPoints       int
	IsPermanent       bool
	IsUnlimitedPoints bool
}

// RechargeRequestContext 充值请求上下文，用于日志记录。
type RechargeRequestContext struct {
	DeviceID      string
	IP            string
	UserAgent     string
	DeviceInfo    string
	ClientVersion string
}

// RechargeResult 正式充值结果。
type RechargeResult struct {
	AddedTime         int
	AddedPoints       int
	BalanceTime       int
	BalancePoints     int
	IsPermanent       bool
	IsUnlimitedPoints bool
}

// Preview 生成卡密充值预览。
func (s *RechargeService) Preview(app *models.App, user *models.LicenseUser, cardCode string, now time.Time) (*RechargePreviewResult, error) {
	if app == nil || user == nil {
		return nil, fmt.Errorf("缺少充值上下文")
	}
	if now.IsZero() {
		now = time.Now()
	}

	var card models.Card
	if err := s.db.Where("app_id = ? AND code = ?", app.AppID, cardCode).First(&card).Error; err != nil {
		return nil, ErrRechargeCardNotExist
	}
	if card.UsageType != models.CardUsageRecharge {
		return nil, ErrRechargeCardNotForRecharge
	}

	canRecharge := true
	reason := ""
	message := "充值卡可用"
	if card.Status != models.CardStatusUnused {
		canRecharge = false
		reason = "card_used"
		message = "卡密已使用或不可用"
	} else if card.ExpiresAt != nil && card.ExpiresAt.Before(now) {
		canRecharge = false
		reason = "card_expired"
		message = "卡密已过期"
	}
	if user.Status == models.UserStatusBanned || user.Status == models.UserStatusFrozen {
		canRecharge = false
		reason = "account_unavailable"
		message = "账号不可用"
	}

	beforeTime := user.BalanceTime
	beforePoints := user.BalancePoints

	return &RechargePreviewResult{
		CanRecharge:       canRecharge,
		Reason:            reason,
		Message:           message,
		Card:              &card,
		BeforeTime:        beforeTime,
		BeforePoints:      beforePoints,
		AfterTime:         beforeTime + card.TimeValue,
		AfterPoints:       beforePoints + card.PointsValue,
		IsPermanent:       card.IsPermanent,
		IsUnlimitedPoints: card.IsUnlimitedPoints,
	}, nil
}

// Recharge 执行卡密充值，并按原有路径写充值日志。
func (s *RechargeService) Recharge(app *models.App, user *models.LicenseUser, cardCode string, ctx RechargeRequestContext, now time.Time) (*RechargeResult, error) {
	if app == nil || user == nil {
		return nil, fmt.Errorf("缺少充值上下文")
	}
	if now.IsZero() {
		now = time.Now()
	}

	tx := s.db.Begin()
	if tx.Error != nil {
		return nil, tx.Error
	}
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
			panic(r)
		}
	}()

	var card models.Card
	if err := tx.Where("app_id = ? AND code = ?", app.AppID, cardCode).First(&card).Error; err != nil {
		tx.Rollback()
		s.createRechargeLog(rechargeLogInput{
			AppID:        app.AppID,
			RechargeType: "recharge",
			Target:       user.Username,
			CardCode:     cardCode,
			Ctx:          ctx,
			Status:       "failed",
			ErrorMsg:     "卡密不存在",
			UserID:       "",
			Username:     "",
			AddedTime:    0,
			AddedPoints:  0,
			BeforeTime:   0,
			BeforePoints: 0,
			AfterTime:    0,
			AfterPoints:  0,
		})
		return nil, ErrRechargeCardNotExist
	}

	if card.UsageType != models.CardUsageRecharge {
		tx.Rollback()
		s.createRechargeLog(rechargeLogInput{
			AppID:        app.AppID,
			RechargeType: "recharge",
			Target:       user.Username,
			CardCode:     cardCode,
			Ctx:          ctx,
			Status:       "failed",
			ErrorMsg:     "此卡密不支持充值",
			UserID:       "",
			Username:     "",
			AddedTime:    0,
			AddedPoints:  0,
			BeforeTime:   0,
			BeforePoints: 0,
			AfterTime:    0,
			AfterPoints:  0,
		})
		return nil, ErrRechargeCardNotForRecharge
	}
	if _, _, err := NormalizeProductEntitlements(card.Type, card.IsPermanent, card.IsUnlimitedPoints, card.TimeValue, card.PointsValue); err != nil {
		tx.Rollback()
		s.createRechargeLog(rechargeLogInput{
			AppID:        app.AppID,
			RechargeType: "recharge",
			Target:       user.Username,
			CardCode:     cardCode,
			Ctx:          ctx,
			Status:       "failed",
			ErrorMsg:     err.Error(),
		})
		return nil, err
	}

	if card.Status != models.CardStatusUnused {
		tx.Rollback()
		s.createRechargeLog(rechargeLogInput{
			AppID:        app.AppID,
			RechargeType: "recharge",
			Target:       user.Username,
			CardCode:     cardCode,
			Ctx:          ctx,
			Status:       "failed",
			ErrorMsg:     rechargeCardUnavailableMessage,
			UserID:       "",
			Username:     "",
			AddedTime:    0,
			AddedPoints:  0,
			BeforeTime:   0,
			BeforePoints: 0,
			AfterTime:    0,
			AfterPoints:  0,
		})
		return nil, ErrRechargeCardAlreadyUsed
	}

	if card.ExpiresAt != nil && card.ExpiresAt.Before(now) {
		tx.Rollback()
		persisted, err := persistExpiredUnusedCard(s.db, &card, now)
		if err != nil {
			s.createRechargeLog(rechargeLogInput{
				AppID:        app.AppID,
				RechargeType: "recharge",
				Target:       user.Username,
				CardCode:     cardCode,
				Ctx:          ctx,
				Status:       "failed",
				ErrorMsg:     "标记过期卡密失败",
				UserID:       "",
				Username:     "",
				AddedTime:    0,
				AddedPoints:  0,
				BeforeTime:   0,
				BeforePoints: 0,
				AfterTime:    0,
				AfterPoints:  0,
			})
			return nil, err
		}
		if !persisted {
			s.createRechargeLog(rechargeLogInput{
				AppID:        app.AppID,
				RechargeType: "recharge",
				Target:       user.Username,
				CardCode:     cardCode,
				Ctx:          ctx,
				Status:       "failed",
				ErrorMsg:     rechargeCardUnavailableMessage,
				UserID:       "",
				Username:     "",
				AddedTime:    0,
				AddedPoints:  0,
				BeforeTime:   0,
				BeforePoints: 0,
				AfterTime:    0,
				AfterPoints:  0,
			})
			return nil, ErrRechargeCardAlreadyUsed
		}
		s.createRechargeLog(rechargeLogInput{
			AppID:        app.AppID,
			RechargeType: "recharge",
			Target:       user.Username,
			CardCode:     cardCode,
			Ctx:          ctx,
			Status:       "failed",
			ErrorMsg:     "卡密已过期",
			UserID:       "",
			Username:     "",
			AddedTime:    0,
			AddedPoints:  0,
			BeforeTime:   0,
			BeforePoints: 0,
			AfterTime:    0,
			AfterPoints:  0,
		})
		return nil, ErrRechargeCardExpired
	}

	if user.Status == models.UserStatusBanned {
		tx.Rollback()
		s.createRechargeLog(rechargeLogInput{
			AppID:        app.AppID,
			RechargeType: "recharge",
			Target:       user.Username,
			CardCode:     cardCode,
			Ctx:          ctx,
			Status:       "failed",
			ErrorMsg:     "账号已被封禁，禁止充值",
			UserID:       user.UserID,
			Username:     user.Username,
			AddedTime:    0,
			AddedPoints:  0,
			BeforeTime:   user.BalanceTime,
			BeforePoints: user.BalancePoints,
			AfterTime:    0,
			AfterPoints:  0,
		})
		return nil, ErrRechargeAccountDisabled
	}

	claim := tx.Model(&models.Card{}).
		Where("card_id = ? AND status = ?", card.CardID, models.CardStatusUnused).
		Updates(map[string]interface{}{
			"status":  models.CardStatusRecharged,
			"used_by": user.UserID,
			"used_at": now,
		})
	if claim.Error != nil {
		tx.Rollback()
		if isRechargeSQLiteLockError(claim.Error) {
			s.createRechargeLog(rechargeLogInput{
				AppID:        app.AppID,
				RechargeType: "recharge",
				Target:       user.Username,
				CardCode:     cardCode,
				Ctx:          ctx,
				Status:       "failed",
				ErrorMsg:     rechargeCardUnavailableMessage,
				UserID:       "",
				Username:     "",
				AddedTime:    0,
				AddedPoints:  0,
				BeforeTime:   0,
				BeforePoints: 0,
				AfterTime:    0,
				AfterPoints:  0,
			})
			return nil, ErrRechargeCardAlreadyUsed
		}
		s.createRechargeLog(rechargeLogInput{
			AppID:        app.AppID,
			RechargeType: "recharge",
			Target:       user.Username,
			CardCode:     cardCode,
			Ctx:          ctx,
			Status:       "failed",
			ErrorMsg:     "标记卡密失败",
			UserID:       user.UserID,
			Username:     user.Username,
			AddedTime:    card.TimeValue,
			AddedPoints:  card.PointsValue,
			BeforeTime:   user.BalanceTime,
			BeforePoints: user.BalancePoints,
			AfterTime:    user.BalanceTime + card.TimeValue,
			AfterPoints:  user.BalancePoints + card.PointsValue,
		})
		return nil, claim.Error
	}
	if claim.RowsAffected == 0 {
		tx.Rollback()
		s.createRechargeLog(rechargeLogInput{
			AppID:        app.AppID,
			RechargeType: "recharge",
			Target:       user.Username,
			CardCode:     cardCode,
			Ctx:          ctx,
			Status:       "failed",
			ErrorMsg:     rechargeCardUnavailableMessage,
			UserID:       "",
			Username:     "",
			AddedTime:    0,
			AddedPoints:  0,
			BeforeTime:   0,
			BeforePoints: 0,
			AfterTime:    0,
			AfterPoints:  0,
		})
		return nil, ErrRechargeCardAlreadyUsed
	}

	var lockedUser models.LicenseUser
	if err := tx.Where("user_id = ?", user.UserID).First(&lockedUser).Error; err != nil {
		tx.Rollback()
		s.createRechargeLog(rechargeLogInput{
			AppID:        app.AppID,
			RechargeType: "recharge",
			Target:       user.Username,
			CardCode:     cardCode,
			Ctx:          ctx,
			Status:       "failed",
			ErrorMsg:     "充值失败",
			UserID:       user.UserID,
			Username:     user.Username,
			AddedTime:    card.TimeValue,
			AddedPoints:  card.PointsValue,
			BeforeTime:   user.BalanceTime,
			BeforePoints: user.BalancePoints,
			AfterTime:    user.BalanceTime + card.TimeValue,
			AfterPoints:  user.BalancePoints + card.PointsValue,
		})
		return nil, err
	}
	beforeTime := lockedUser.BalanceTime
	beforePoints := lockedUser.BalancePoints
	newBalanceTime := beforeTime + card.TimeValue
	newBalancePoints := beforePoints + card.PointsValue
	isPermanent := lockedUser.IsPermanent || card.IsPermanent
	isUnlimitedPoints := lockedUser.IsUnlimitedPoints || card.IsUnlimitedPoints

	updates := map[string]interface{}{
		"balance_time":   gorm.Expr("balance_time + ?", card.TimeValue),
		"balance_points": gorm.Expr("balance_points + ?", card.PointsValue),
	}
	if card.IsPermanent {
		updates["is_permanent"] = true
		if lockedUser.Status == models.UserStatusExpired {
			updates["status"] = models.UserStatusActive
		}
	} else {
		updates["status"] = models.UserStatusActive
	}
	if card.IsUnlimitedPoints {
		updates["is_unlimited_points"] = true
		if lockedUser.Status == models.UserStatusExpired {
			updates["status"] = models.UserStatusActive
		}
	}
	if err := tx.Model(&lockedUser).Updates(updates).Error; err != nil {
		tx.Rollback()
		s.createRechargeLog(rechargeLogInput{
			AppID:        app.AppID,
			RechargeType: "recharge",
			Target:       user.Username,
			CardCode:     cardCode,
			Ctx:          ctx,
			Status:       "failed",
			ErrorMsg:     "充值失败",
			UserID:       user.UserID,
			Username:     user.Username,
			AddedTime:    card.TimeValue,
			AddedPoints:  card.PointsValue,
			BeforeTime:   beforeTime,
			BeforePoints: beforePoints,
			AfterTime:    newBalanceTime,
			AfterPoints:  newBalancePoints,
		})
		return nil, err
	}
	if err := createCardRechargeBalanceLog(tx, app.UserID, &lockedUser, &card, cardRechargeBalanceChange{
		BeforeTime:   beforeTime,
		BeforePoints: beforePoints,
		AfterTime:    newBalanceTime,
		AfterPoints:  newBalancePoints,
	}); err != nil {
		tx.Rollback()
		s.createRechargeLog(rechargeLogInput{
			AppID:        app.AppID,
			RechargeType: "recharge",
			Target:       user.Username,
			CardCode:     cardCode,
			Ctx:          ctx,
			Status:       "failed",
			ErrorMsg:     "记录余额流水失败",
			UserID:       user.UserID,
			Username:     user.Username,
			AddedTime:    card.TimeValue,
			AddedPoints:  card.PointsValue,
			BeforeTime:   beforeTime,
			BeforePoints: beforePoints,
			AfterTime:    newBalanceTime,
			AfterPoints:  newBalancePoints,
		})
		return nil, err
	}

	if err := s.createRechargeLogWithDB(tx, rechargeLogInput{
		AppID:        app.AppID,
		RechargeType: "recharge",
		Target:       user.Username,
		CardCode:     cardCode,
		Ctx:          ctx,
		Status:       "success",
		UserID:       user.UserID,
		Username:     user.Username,
		AddedTime:    card.TimeValue,
		AddedPoints:  card.PointsValue,
		BeforeTime:   beforeTime,
		BeforePoints: beforePoints,
		AfterTime:    newBalanceTime,
		AfterPoints:  newBalancePoints,
	}); err != nil {
		tx.Rollback()
		return nil, err
	}

	if err := tx.Commit().Error; err != nil {
		s.createRechargeLog(rechargeLogInput{
			AppID:        app.AppID,
			RechargeType: "recharge",
			Target:       user.Username,
			CardCode:     cardCode,
			Ctx:          ctx,
			Status:       "failed",
			ErrorMsg:     "事务提交失败",
			UserID:       user.UserID,
			Username:     user.Username,
			AddedTime:    card.TimeValue,
			AddedPoints:  card.PointsValue,
			BeforeTime:   beforeTime,
			BeforePoints: beforePoints,
			AfterTime:    newBalanceTime,
			AfterPoints:  newBalancePoints,
		})
		return nil, err
	}

	user.BalanceTime = newBalanceTime
	user.BalancePoints = newBalancePoints
	user.IsPermanent = isPermanent
	user.IsUnlimitedPoints = isUnlimitedPoints
	if (card.IsPermanent || card.IsUnlimitedPoints) && user.Status == models.UserStatusExpired {
		user.Status = models.UserStatusActive
	} else if !card.IsPermanent {
		user.Status = models.UserStatusActive
	}
	if cachedUser := refreshSessionAuthUserCache(s.db, app.AppID, user.UserID); cachedUser != nil {
		user.BalanceTime = cachedUser.BalanceTime
		user.BalancePoints = cachedUser.BalancePoints
		user.Status = cachedUser.Status
	}
	invalidateClientQueryAccountCache(app.AppID, user.Username)
	invalidateClientQueryCardCache(app.AppID, card.Code)

	return &RechargeResult{
		AddedTime:         card.TimeValue,
		AddedPoints:       card.PointsValue,
		BalanceTime:       newBalanceTime,
		BalancePoints:     newBalancePoints,
		IsPermanent:       isPermanent,
		IsUnlimitedPoints: isUnlimitedPoints,
	}, nil
}

// rechargeLogInput 是客户端充值日志的完整入参，聚合原本各自独立的标识、状态与余额字段。
type rechargeLogInput struct {
	AppID        string
	RechargeType string
	Target       string
	CardCode     string
	Ctx          RechargeRequestContext
	Status       string
	ErrorMsg     string
	UserID       string
	Username     string
	AddedTime    int
	AddedPoints  int
	BeforeTime   int
	BeforePoints int
	AfterTime    int
	AfterPoints  int
}

// CreateRechargeLog 创建客户端充值日志。
func (s *RechargeService) CreateRechargeLog(in rechargeLogInput) error {
	return s.createRechargeLogWithDB(s.db, in)
}

func (s *RechargeService) createRechargeLogWithDB(db *gorm.DB, in rechargeLogInput) error {
	rechargeLog := models.RechargeLog{
		AppID:         in.AppID,
		RechargeType:  in.RechargeType,
		Target:        in.Target,
		CardCode:      kit.MaskCardCredential(in.CardCode),
		DeviceID:      in.Ctx.DeviceID,
		DeviceInfo:    in.Ctx.DeviceInfo,
		IP:            in.Ctx.IP,
		UserAgent:     in.Ctx.UserAgent,
		ClientVersion: in.Ctx.ClientVersion,
		Status:        in.Status,
		ErrorMsg:      in.ErrorMsg,
		UserID:        in.UserID,
		Username:      in.Username,
		AddedTime:     in.AddedTime,
		AddedPoints:   in.AddedPoints,
		BeforeTime:    in.BeforeTime,
		BeforePoints:  in.BeforePoints,
		AfterTime:     in.AfterTime,
		AfterPoints:   in.AfterPoints,
	}

	return db.Create(&rechargeLog).Error
}

func (s *RechargeService) createRechargeLog(in rechargeLogInput) {
	if err := s.CreateRechargeLog(in); err != nil {
		kit.Logger.Warn("failed to persist recharge audit log", zap.Error(err))
	}
}

func isRechargeSQLiteLockError(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "database table is locked") || strings.Contains(msg, "database is deadlocked")
}
