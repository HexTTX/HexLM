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
	"fmt"
	"io"
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

var cardRandomReader io.Reader = rand.Reader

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
