/******************************************************************************
 *  File: internal/services/card_service.go
 *  Description: Business service for card / service, providing CardService and related types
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
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var cardRandomReader io.Reader = rand.Reader

var errCardCodeInvalid = errors.New("卡密格式无效")

func cardUsernameForCode(code string) (string, error) {
	normalizedCode := strings.ReplaceAll(code, "-", "")
	if len(normalizedCode) < 8 {
		return "", errCardCodeInvalid
	}
	return "card_" + normalizedCode[:8], nil
}

// persistExpiredUnusedCard records an observed expiration without overwriting a concurrent card mutation.
func persistExpiredUnusedCard(db *gorm.DB, card *models.Card, now time.Time) (bool, error) {
	result := db.Model(&models.Card{}).
		Where("card_id = ? AND status = ? AND expires_at IS NOT NULL AND expires_at < ?", card.CardID, models.CardStatusUnused, now).
		Update("status", models.CardStatusExpired)
	if result.Error != nil {
		return false, result.Error
	}
	if result.RowsAffected == 0 {
		return false, nil
	}

	card.Status = models.CardStatusExpired
	invalidateClientQueryCardCache(card.AppID, card.Code)
	return true, nil
}

// CardService 卡密服务
type CardService struct {
	db *gorm.DB
}

// NewCardService 创建卡密服务实例。允许注入 DB，便于测试；无参时使用默认 DB。
func NewCardService(db ...*gorm.DB) *CardService {
	return &CardService{db: selectServiceDB(db...)}
}

// GenerateCardCode 生成卡密码
// prefix: 卡密码前缀，可为空
func (s *CardService) GenerateCardCode(prefix string) (string, error) {
	bytes := make([]byte, 8)
	if _, err := io.ReadFull(cardRandomReader, bytes); err != nil {
		return "", err
	}
	hexCode := strings.ToUpper(hex.EncodeToString(bytes))

	if prefix != "" {
		return fmt.Sprintf("%s-%s", prefix, hexCode), nil
	}

	// 默认格式: XXXX-XXXX-XXXX-XXXX
	return fmt.Sprintf("%s-%s-%s-%s", hexCode[0:4], hexCode[4:8], hexCode[8:12], hexCode[12:16]), nil
}

// ValidateCardResult 卡密验证结果
type ValidateCardResult struct {
	Card       *models.Card
	User       *models.LicenseUser // 如果卡密已绑定，返回关联用户
	IsBound    bool                // 是否已绑定
	ErrMessage string              // 错误信息
}

// ValidateCardForLogin 验证卡密是否可用于登录
func (s *CardService) ValidateCardForLogin(appID, code string) *ValidateCardResult {
	var card models.Card
	if err := s.db.Where("app_id = ? AND code = ?", appID, code).First(&card).Error; err != nil {
		return &ValidateCardResult{ErrMessage: "卡密不存在"}
	}

	// 检查用途类型：只允许登录卡登录
	if card.UsageType != models.CardUsageLogin {
		return &ValidateCardResult{ErrMessage: "此卡密不支持登录"}
	}

	// 根据不同状态返回友好提示
	switch card.Status {
	case models.CardStatusUnused:
		// 正常状态，继续验证
	case models.CardStatusBound:
		// 已绑定卡密：查找关联用户，支持二次登录
		if card.UsedBy != nil {
			var user models.LicenseUser
			if err := s.db.Where("user_id = ?", *card.UsedBy).First(&user).Error; err == nil {
				return &ValidateCardResult{Card: &card, User: &user, IsBound: true}
			}
		}
		return &ValidateCardResult{Card: &card, IsBound: true}
	case models.CardStatusRecharged:
		return &ValidateCardResult{ErrMessage: "充值卡不可用于登录"}
	case models.CardStatusExpired:
		return &ValidateCardResult{ErrMessage: "卡密已过期"}
	case models.CardStatusDisabled:
		return &ValidateCardResult{ErrMessage: "卡密已被禁用"}
	default:
		return &ValidateCardResult{ErrMessage: "卡密状态异常"}
	}

	// 检查过期时间
	if card.ExpiresAt != nil && card.ExpiresAt.Before(time.Now()) {
		return &ValidateCardResult{ErrMessage: "卡密已过期"}
	}

	return &ValidateCardResult{Card: &card, IsBound: false}
}

// MarkCardBound 标记卡密为已绑定
func (s *CardService) MarkCardBound(card *models.Card, userID string) error {
	now := time.Now()
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&models.Card{}).Where("card_id = ? AND status = ? AND (expires_at IS NULL OR expires_at >= ?)", card.CardID, models.CardStatusUnused, now).Updates(map[string]interface{}{
			"status": models.CardStatusBound, "used_by": userID, "bound_at": &now, "used_at": &now, "updated_at": now,
		})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrRechargeCardAlreadyUsed
		}
		return completeShopOrderForCardTx(tx, card.CardID, now)
	}); err != nil {
		return err
	}
	invalidateClientQueryCardCache(card.AppID, card.Code)
	return nil
}

// RechargeCardToUser 将卡密充值到用户余额
func (s *CardService) RechargeCardToUser(user *models.LicenseUser, card *models.Card) error {
	if _, _, err := NormalizeProductEntitlements(card.Type, card.IsPermanent, card.IsUnlimitedPoints, card.TimeValue, card.PointsValue); err != nil {
		return err
	}
	var settledUser models.LicenseUser
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		return rechargeCardToUserTx(tx, &settledUser, user, card)
	}); err != nil {
		return err
	}
	settleRechargedCardUserBalance(user, &settledUser, card)
	invalidateClientQueryAccountCache(user.AppID, user.Username)
	invalidateClientQueryCardCache(card.AppID, card.Code)
	return nil
}

// rechargeCardToUserTx 在单事务内完成用户余额锁定、权益叠加、卡密兑付与商城订单完结。
func rechargeCardToUserTx(tx *gorm.DB, settledUser *models.LicenseUser, user *models.LicenseUser, card *models.Card) error {
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("user_id = ? AND app_id = ?", user.UserID, user.AppID).First(settledUser).Error; err != nil {
		return err
	}
	if err := applyCardRechargeEntitlements(tx, settledUser, card); err != nil {
		return err
	}
	now := time.Now()
	if err := claimRechargeCard(tx, card, user.UserID, now); err != nil {
		return err
	}
	if err := completeShopOrderForCardTx(tx, card.CardID, now); err != nil {
		return err
	}
	return nil
}

// settleRechargedCardUserBalance 把事务结算后的余额与永久权益回写到用户对象。
func settleRechargedCardUserBalance(user *models.LicenseUser, settled *models.LicenseUser, card *models.Card) {
	user.BalanceTime = settled.BalanceTime + card.TimeValue
	user.BalancePoints = settled.BalancePoints + card.PointsValue
	if card.IsPermanent {
		user.IsPermanent = true
	}
	if card.IsUnlimitedPoints {
		user.IsUnlimitedPoints = true
	}
}

func applyCardRechargeEntitlements(tx *gorm.DB, user *models.LicenseUser, card *models.Card) error {
	updates := map[string]interface{}{
		"balance_time":   gorm.Expr("balance_time + ?", card.TimeValue),
		"balance_points": gorm.Expr("balance_points + ?", card.PointsValue),
	}
	if card.IsPermanent {
		updates["is_permanent"] = true
	}
	if card.IsUnlimitedPoints {
		updates["is_unlimited_points"] = true
	}
	if (card.IsPermanent || card.IsUnlimitedPoints) && user.Status == models.UserStatusExpired {
		updates["status"] = models.UserStatusActive
		user.Status = models.UserStatusActive
	}
	return tx.Model(user).Updates(updates).Error
}

func claimRechargeCard(tx *gorm.DB, card *models.Card, userID string, now time.Time) error {
	claim := tx.Model(&models.Card{}).Where("card_id = ? AND status = ? AND (expires_at IS NULL OR expires_at >= ?)", card.CardID, models.CardStatusUnused, now).Updates(map[string]interface{}{
		"status":     models.CardStatusRecharged,
		"used_by":    userID,
		"used_at":    &now,
		"updated_at": now,
	})
	if claim.Error != nil {
		return claim.Error
	}
	if claim.RowsAffected == 0 {
		return ErrRechargeCardAlreadyUsed
	}
	card.Status = models.CardStatusRecharged
	card.UsedBy = &userID
	card.UsedAt = &now
	return nil
}

// CheckCardStatus 检查并更新所有卡密状态
// 这个函数应该被定时任务调用
func (s *CardService) CheckCardStatus() int {
	now := time.Now()
	totalUpdated := 0

	// 1. 检查并更新过期的未使用卡密
	var expiredUnusedCards []models.Card
	result := s.db.Where("status = ? AND expires_at IS NOT NULL AND expires_at < ?",
		models.CardStatusUnused, now).
		Find(&expiredUnusedCards)

	if result.Error != nil {
		kit.Logger.Error("检查过期未使用卡密失败", zap.Error(result.Error))
	} else if len(expiredUnusedCards) > 0 {
		cardIDs := make([]string, len(expiredUnusedCards))
		appIDs := make(map[string]int)

		for i, card := range expiredUnusedCards {
			cardIDs[i] = card.CardID
			appIDs[card.AppID]++
		}

		updateResult := s.db.Model(&models.Card{}).
			Where("card_id IN ? AND status = ? AND expires_at IS NOT NULL AND expires_at < ?", cardIDs, models.CardStatusUnused, now).
			Update("status", models.CardStatusExpired)

		if updateResult.Error != nil {
			kit.Logger.Error("更新过期未使用卡密状态失败",
				zap.Int("count", len(expiredUnusedCards)),
				zap.Error(updateResult.Error))
		} else {
			kit.Logger.Info("卡密状态转换：自动过期",
				zap.Int("count", len(expiredUnusedCards)),
				zap.Int64("affected_rows", updateResult.RowsAffected),
				zap.Any("affected_apps", appIDs))
			invalidateClientQueryCardCaches(expiredUnusedCards)
			totalUpdated += int(updateResult.RowsAffected)
		}
	}

	// 2. 统计各状态卡密数量
	statusCounts := make(map[string]int64)
	for _, status := range []string{models.CardStatusUnused, models.CardStatusBound, models.CardStatusRecharged, models.CardStatusExpired, models.CardStatusDisabled} {
		var count int64
		if err := s.db.Model(&models.Card{}).Where("status = ?", status).Count(&count).Error; err != nil {
			kit.Logger.Warn("card status count query failed", zap.String("status", status), zap.Error(err))
			continue
		}
		statusCounts[status] = count
	}

	kit.Logger.Info("卡密状态检查完成",
		zap.Int("total_updated", totalUpdated),
		zap.Int64("unused", statusCounts[models.CardStatusUnused]),
		zap.Int64("bound", statusCounts[models.CardStatusBound]),
		zap.Int64("recharged", statusCounts[models.CardStatusRecharged]),
		zap.Int64("expired", statusCounts[models.CardStatusExpired]),
		zap.Int64("disabled", statusCounts[models.CardStatusDisabled]))

	return totalUpdated
}

// FindOrCreateUserForCard 查找或创建卡密关联用户
// 返回：用户对象、是否新用户、错误
func (s *CardService) FindOrCreateUserForCard(card *models.Card, deviceID string) (*models.LicenseUser, bool, error) {
	var user models.LicenseUser

	cardUsername, err := cardUsernameForCode(card.Code)
	if err != nil {
		return nil, false, err
	}

	// 查找现有用户
	err = s.db.Where("app_id = ? AND username = ?", card.AppID, cardUsername).First(&user).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		userID, err := kit.GenerateUserID()
		if err != nil {
			return nil, false, err
		}
		// 新用户：直接创建并充值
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
		result := s.db.Clauses(clause.OnConflict{DoNothing: true}).Create(&user)
		if result.Error != nil {
			return nil, false, result.Error
		}
		if result.RowsAffected == 0 {
			// Another request inserted the same app/username concurrently.
			var existing models.LicenseUser
			if err := s.db.Where("app_id = ? AND username = ?", card.AppID, cardUsername).First(&existing).Error; err != nil {
				return nil, false, err
			}
			return &existing, false, nil
		}
		return &user, true, nil
	}
	if err != nil {
		return nil, false, err
	}

	// 老用户：返回用户信息
	return &user, false, nil
}
