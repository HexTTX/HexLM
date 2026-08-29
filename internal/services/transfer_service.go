/******************************************************************************
 *  File: internal/services/transfer_service.go
 *  Description: Business service for service, providing TransferService and related types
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
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

var (
	ErrTransferTargetNotExist  = errors.New("transfer target not exist")
	ErrTransferTargetBanned    = errors.New("transfer target banned")
	ErrTransferInsufficient    = errors.New("transfer insufficient balance")
	ErrTransferCardNotExist    = errors.New("transfer card not exist")
	ErrTransferCardForbidden   = errors.New("transfer card forbidden")
	ErrTransferCardAlreadyUsed = errors.New("transfer card already used")
	ErrTransferCardExpired     = errors.New("transfer card expired")
)

const (
	transferSourceCardUnavailableMessage = "源卡密已使用或已过期"
	transferTargetCardUnavailableMessage = "目标卡密已使用或已过期"
)

// TransferService 客户端转赠服务。
type TransferService struct {
	db *gorm.DB
}

// NewTransferService 创建转赠服务实例。允许注入 DB，便于测试和后续迁移；无参时使用默认 DB。
func NewTransferService(db ...*gorm.DB) *TransferService {
	selectedDB := selectServiceDB(db...)
	return &TransferService{db: selectedDB}
}

// TransferRequestContext 转赠请求上下文，用于日志记录。
type TransferRequestContext struct {
	DeviceID      string
	IP            string
	UserAgent     string
	DeviceInfo    string
	ClientVersion string
}

// AccountTransferResult 账号转赠结果。
type AccountTransferResult struct {
	FromUsername      string
	ToUsername        string
	TransferredTime   int
	TransferredPoints int
	FromBalanceTime   int
	FromBalancePoints int
	ToBalanceTime     int
	ToBalancePoints   int
}

// CardTransferResult 卡密转赠结果。
type CardTransferResult struct {
	FromCardCode      string
	ToCardCode        string
	TransferredTime   int
	TransferredPoints int
	FromBalanceTime   int
	FromBalancePoints int
	ToBalanceTime     int
	ToBalancePoints   int
}

// TransferAccount 执行账号余额转赠。
func (s *TransferService) TransferAccount(app *models.App, user *models.LicenseUser, toUsername string, ctx TransferRequestContext) (*AccountTransferResult, error) {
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

	var sourceUser models.LicenseUser
	if err := tx.Where("user_id = ? AND app_id = ?", user.UserID, app.AppID).First(&sourceUser).Error; err != nil {
		tx.Rollback()
		s.CreateTransferLog(app.AppID, "account", user.Username, toUsername, "", ctx, "failed", "转赠用户不存在", user.UserID, user.Username, "", "", 0, 0, 0, 0, 0, 0, 0, 0)
		return nil, err
	}

	var targetUser models.LicenseUser
	if err := tx.Where("app_id = ? AND username = ?", app.AppID, toUsername).First(&targetUser).Error; err != nil {
		tx.Rollback()
		s.CreateTransferLog(app.AppID, "account", sourceUser.Username, toUsername, "", ctx, "failed", "转赠对象不存在", sourceUser.UserID, sourceUser.Username, "", "", 0, 0, 0, 0, 0, 0, 0, 0)
		return nil, ErrTransferTargetNotExist
	}

	if targetUser.Status == models.UserStatusBanned {
		tx.Rollback()
		s.CreateTransferLog(app.AppID, "account", sourceUser.Username, toUsername, "", ctx, "failed", "对象已被封禁，禁止转赠", sourceUser.UserID, sourceUser.Username, "", "", 0, 0, 0, 0, 0, 0, 0, 0)
		return nil, ErrTransferTargetBanned
	}

	hasBalance := false
	switch app.BillingMode {
	case "points":
		hasBalance = sourceUser.BalancePoints > 0
	default:
		hasBalance = sourceUser.BalanceTime > 0
	}
	if !hasBalance {
		tx.Rollback()
		s.CreateTransferLog(app.AppID, "account", sourceUser.Username, toUsername, "", ctx, "failed", "余额不足，无法转赠", sourceUser.UserID, sourceUser.Username, "", "", 0, 0, 0, 0, 0, 0, 0, 0)
		return nil, ErrTransferInsufficient
	}

	fromBeforeTime := sourceUser.BalanceTime
	fromBeforePoints := sourceUser.BalancePoints
	toBeforeTime := targetUser.BalanceTime
	toBeforePoints := targetUser.BalancePoints
	toAfterTime := targetUser.BalanceTime + sourceUser.BalanceTime
	toAfterPoints := targetUser.BalancePoints + sourceUser.BalancePoints

	sourceUpdate := tx.Model(&models.LicenseUser{}).
		Where("user_id = ? AND app_id = ?", sourceUser.UserID, app.AppID)
	if app.BillingMode == "points" {
		sourceUpdate = sourceUpdate.Where("balance_points = ?", fromBeforePoints)
	} else {
		sourceUpdate = sourceUpdate.Where("balance_time = ?", fromBeforeTime)
	}
	sourceResult := sourceUpdate.Updates(map[string]interface{}{
		"balance_time":   0,
		"balance_points": 0,
	})
	if sourceResult.Error != nil {
		tx.Rollback()
		s.CreateTransferLog(app.AppID, "account", sourceUser.Username, toUsername, "", ctx, "failed", "扣除转赠用户余额失败", sourceUser.UserID, sourceUser.Username, "", "", 0, 0, 0, 0, 0, 0, 0, 0)
		return nil, sourceResult.Error
	}
	if sourceResult.RowsAffected == 0 {
		tx.Rollback()
		s.CreateTransferLog(app.AppID, "account", sourceUser.Username, toUsername, "", ctx, "failed", "余额已变化，请重试", sourceUser.UserID, sourceUser.Username, "", "", 0, 0, 0, 0, 0, 0, 0, 0)
		return nil, ErrTransferInsufficient
	}

	targetResult := tx.Model(&models.LicenseUser{}).
		Where("user_id = ? AND app_id = ? AND status <> ?", targetUser.UserID, app.AppID, models.UserStatusBanned).
		Updates(map[string]interface{}{
			"balance_time":   gorm.Expr("balance_time + ?", fromBeforeTime),
			"balance_points": gorm.Expr("balance_points + ?", fromBeforePoints),
		})
	if targetResult.Error != nil {
		tx.Rollback()
		s.CreateTransferLog(app.AppID, "account", sourceUser.Username, toUsername, "", ctx, "failed", "增加目标用户余额失败", sourceUser.UserID, sourceUser.Username, "", "", 0, 0, 0, 0, 0, 0, 0, 0)
		return nil, targetResult.Error
	}
	if targetResult.RowsAffected == 0 {
		tx.Rollback()
		s.CreateTransferLog(app.AppID, "account", sourceUser.Username, toUsername, "", ctx, "failed", "转赠对象状态已变化，请重试", sourceUser.UserID, sourceUser.Username, "", "", 0, 0, 0, 0, 0, 0, 0, 0)
		return nil, ErrTransferTargetBanned
	}

	if err := tx.Commit().Error; err != nil {
		s.CreateTransferLog(app.AppID, "account", sourceUser.Username, toUsername, "", ctx, "failed", "事务提交失败", sourceUser.UserID, sourceUser.Username, "", "", 0, 0, 0, 0, 0, 0, 0, 0)
		return nil, err
	}

	user.BalanceTime = 0
	user.BalancePoints = 0

	s.CreateTransferLog(app.AppID, "account", sourceUser.Username, toUsername, "", ctx, "success", "", sourceUser.UserID, sourceUser.Username, targetUser.UserID, targetUser.Username, fromBeforeTime, fromBeforePoints, toBeforeTime, toBeforePoints, 0, 0, toAfterTime, toAfterPoints)

	return &AccountTransferResult{
		FromUsername:      sourceUser.Username,
		ToUsername:        targetUser.Username,
		TransferredTime:   fromBeforeTime,
		TransferredPoints: fromBeforePoints,
		FromBalanceTime:   0,
		FromBalancePoints: 0,
		ToBalanceTime:     toAfterTime,
		ToBalancePoints:   toAfterPoints,
	}, nil
}

// TransferCard 执行卡密余额转赠。
func (s *TransferService) TransferCard(app *models.App, user *models.LicenseUser, fromCode, toCode string, ctx TransferRequestContext, now time.Time) (*CardTransferResult, error) { // NOSONAR: transactional card claim flow is intentionally kept linear for rollback auditing.
	if now.IsZero() {
		now = time.Now()
	}
	if user == nil {
		return nil, ErrTransferCardForbidden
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

	var fromCard models.Card
	if err := tx.Where("app_id = ? AND code = ?", app.AppID, fromCode).First(&fromCard).Error; err != nil {
		tx.Rollback()
		s.CreateTransferLog(app.AppID, "card", fromCode, toCode, fromCode, ctx, "failed", "源卡密不存在", "", "", "", "", 0, 0, 0, 0, 0, 0, 0, 0)
		return nil, ErrTransferCardNotExist
	}
	if fromCard.Status != models.CardStatusUnused {
		tx.Rollback()
		s.CreateTransferLog(app.AppID, "card", fromCode, toCode, fromCode, ctx, "failed", transferSourceCardUnavailableMessage, "", "", "", "", 0, 0, 0, 0, 0, 0, 0, 0)
		return nil, ErrTransferCardAlreadyUsed
	}
	if fromCard.UsedBy == nil || *fromCard.UsedBy != user.UserID {
		tx.Rollback()
		s.CreateTransferLog(app.AppID, "card", fromCode, toCode, fromCode, ctx, "failed", "无权操作源卡密", user.UserID, user.Username, "", "", 0, 0, 0, 0, 0, 0, 0, 0)
		return nil, ErrTransferCardForbidden
	}
	if fromCard.ExpiresAt != nil && fromCard.ExpiresAt.Before(now) {
		tx.Rollback()
		persisted, err := persistExpiredUnusedCard(s.db, &fromCard, now)
		if err != nil {
			s.CreateTransferLog(app.AppID, "card", fromCode, toCode, fromCode, ctx, "failed", "标记源卡密过期状态失败", "", "", "", "", 0, 0, 0, 0, 0, 0, 0, 0)
			return nil, err
		}
		if !persisted {
			s.CreateTransferLog(app.AppID, "card", fromCode, toCode, fromCode, ctx, "failed", transferSourceCardUnavailableMessage, "", "", "", "", 0, 0, 0, 0, 0, 0, 0, 0)
			return nil, ErrTransferCardAlreadyUsed
		}
		s.CreateTransferLog(app.AppID, "card", fromCode, toCode, fromCode, ctx, "failed", "源卡密已过期", "", "", "", "", 0, 0, 0, 0, 0, 0, 0, 0)
		return nil, ErrTransferCardExpired
	}

	var toCard models.Card
	if err := tx.Where("app_id = ? AND code = ?", app.AppID, toCode).First(&toCard).Error; err != nil {
		tx.Rollback()
		s.CreateTransferLog(app.AppID, "card", fromCode, toCode, fromCode, ctx, "failed", "目标卡密不存在", "", "", "", "", 0, 0, 0, 0, 0, 0, 0, 0)
		return nil, ErrTransferCardNotExist
	}
	if toCard.Status != models.CardStatusUnused {
		tx.Rollback()
		s.CreateTransferLog(app.AppID, "card", fromCode, toCode, fromCode, ctx, "failed", transferTargetCardUnavailableMessage, "", "", "", "", 0, 0, 0, 0, 0, 0, 0, 0)
		return nil, ErrTransferCardAlreadyUsed
	}
	if toCard.ExpiresAt != nil && toCard.ExpiresAt.Before(now) {
		tx.Rollback()
		persisted, err := persistExpiredUnusedCard(s.db, &toCard, now)
		if err != nil {
			s.CreateTransferLog(app.AppID, "card", fromCode, toCode, fromCode, ctx, "failed", "标记目标卡密过期状态失败", "", "", "", "", 0, 0, 0, 0, 0, 0, 0, 0)
			return nil, err
		}
		if !persisted {
			s.CreateTransferLog(app.AppID, "card", fromCode, toCode, fromCode, ctx, "failed", transferTargetCardUnavailableMessage, "", "", "", "", 0, 0, 0, 0, 0, 0, 0, 0)
			return nil, ErrTransferCardAlreadyUsed
		}
		s.CreateTransferLog(app.AppID, "card", fromCode, toCode, fromCode, ctx, "failed", "目标卡密已过期", "", "", "", "", 0, 0, 0, 0, 0, 0, 0, 0)
		return nil, ErrTransferCardExpired
	}

	fromBeforeTime := fromCard.TimeValue
	fromBeforePoints := fromCard.PointsValue
	toAfterTime := toCard.TimeValue + fromCard.TimeValue
	toAfterPoints := toCard.PointsValue + fromCard.PointsValue

	fromResult := tx.Model(&models.Card{}).
		Where("card_id = ? AND status = ? AND used_by = ?", fromCard.CardID, models.CardStatusUnused, user.UserID).
		Updates(map[string]interface{}{
			"time_value":   0,
			"points_value": 0,
		})
	if fromResult.Error != nil {
		tx.Rollback()
		s.CreateTransferLog(app.AppID, "card", fromCode, toCode, fromCode, ctx, "failed", "扣除源卡密余额失败", "", "", "", "", 0, 0, 0, 0, 0, 0, 0, 0)
		return nil, fromResult.Error
	}
	if fromResult.RowsAffected == 0 {
		tx.Rollback()
		s.CreateTransferLog(app.AppID, "card", fromCode, toCode, fromCode, ctx, "failed", transferSourceCardUnavailableMessage, "", "", "", "", 0, 0, 0, 0, 0, 0, 0, 0)
		return nil, ErrTransferCardAlreadyUsed
	}

	toResult := tx.Model(&models.Card{}).
		Where("card_id = ? AND status = ?", toCard.CardID, models.CardStatusUnused).
		Updates(map[string]interface{}{
			"time_value":   gorm.Expr("time_value + ?", fromCard.TimeValue),
			"points_value": gorm.Expr("points_value + ?", fromCard.PointsValue),
		})
	if toResult.Error != nil {
		tx.Rollback()
		s.CreateTransferLog(app.AppID, "card", fromCode, toCode, fromCode, ctx, "failed", "增加目标卡密余额失败", "", "", "", "", 0, 0, 0, 0, 0, 0, 0, 0)
		return nil, toResult.Error
	}
	if toResult.RowsAffected == 0 {
		tx.Rollback()
		s.CreateTransferLog(app.AppID, "card", fromCode, toCode, fromCode, ctx, "failed", transferTargetCardUnavailableMessage, "", "", "", "", 0, 0, 0, 0, 0, 0, 0, 0)
		return nil, ErrTransferCardAlreadyUsed
	}

	if err := tx.Commit().Error; err != nil {
		s.CreateTransferLog(app.AppID, "card", fromCode, toCode, fromCode, ctx, "failed", "事务提交失败", "", "", "", "", 0, 0, 0, 0, 0, 0, 0, 0)
		return nil, err
	}

	s.CreateTransferLog(app.AppID, "card", fromCode, toCode, fromCode, ctx, "success", "", "", "", "", "", fromBeforeTime, fromBeforePoints, fromBeforeTime, fromBeforePoints, toCard.TimeValue, toCard.PointsValue, toAfterTime, toAfterPoints)

	return &CardTransferResult{
		FromCardCode:      fromCard.Code,
		ToCardCode:        toCard.Code,
		TransferredTime:   fromBeforeTime,
		TransferredPoints: fromBeforePoints,
		FromBalanceTime:   0,
		FromBalancePoints: 0,
		ToBalanceTime:     toAfterTime,
		ToBalancePoints:   toAfterPoints,
	}, nil
}

// CreateTransferLog records a transfer audit event without changing the
// result of an already-completed transfer transaction if logging fails.
func (s *TransferService) CreateTransferLog(appID, transferType, source, target, cardCode string, ctx TransferRequestContext, status, errorMsg string, fromUserID, fromUsername, toUserID, toUsername string, transferredTime, transferredPoints, fromBeforeTime, fromBeforePoints, toBeforeTime, toBeforePoints, fromAfterTime, fromAfterPoints int) { // NOSONAR: compatibility wrapper preserves the established audit API.
	if transferType == "card" {
		source = kit.MaskCardCredential(source)
		target = kit.MaskCardCredential(target)
		cardCode = kit.MaskCardCredential(cardCode)
	}

	transferLog := models.TransferLog{
		AppID:             appID,
		TransferType:      transferType,
		Source:            source,
		Target:            target,
		CardCode:          cardCode,
		DeviceID:          ctx.DeviceID,
		DeviceInfo:        ctx.DeviceInfo,
		IP:                ctx.IP,
		UserAgent:         ctx.UserAgent,
		ClientVersion:     ctx.ClientVersion,
		Status:            status,
		ErrorMsg:          errorMsg,
		FromUserID:        fromUserID,
		FromUsername:      fromUsername,
		ToUserID:          toUserID,
		ToUsername:        toUsername,
		TransferredTime:   transferredTime,
		TransferredPoints: transferredPoints,
		FromBeforeTime:    fromBeforeTime,
		FromBeforePoints:  fromBeforePoints,
		FromAfterTime:     fromAfterTime,
		FromAfterPoints:   fromAfterPoints,
		ToBeforeTime:      toBeforeTime,
		ToBeforePoints:    toBeforePoints,
		ToAfterTime:       fromAfterTime,
		ToAfterPoints:     fromAfterPoints,
	}

	if err := s.db.Create(&transferLog).Error; err != nil {
		kit.Logger.Warn("failed to persist transfer audit log", zap.Error(err))
	}
}
