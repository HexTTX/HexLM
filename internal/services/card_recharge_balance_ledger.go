/******************************************************************************
 *  File: internal/services/card_recharge_balance_ledger.go
 *  Description: Business service for card / recharge, providing cardRechargeBalanceChange
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-13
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
	"hexlm/database/models"

	"gorm.io/gorm"
)

// cardRechargeBalanceChange 记录卡密充值前后的余额快照，聚合原本独立的四个 int 参数。
type cardRechargeBalanceChange struct {
	BeforeTime    int
	BeforePoints  int
	AfterTime     int
	AfterPoints   int
}

func createCardRechargeBalanceLog(
	tx *gorm.DB,
	ownerID string,
	user *models.LicenseUser,
	card *models.Card,
	change cardRechargeBalanceChange,
) error {
	return tx.Create(&models.BalanceLog{
		UserID:        ownerID,
		AppID:         user.AppID,
		LicenseUserID: user.UserID,
		Username:      user.Username,
		Type:          models.BalanceLogTypeRecharge,
		TimeChange:    card.TimeValue,
		PointsChange:  card.PointsValue,
		BeforeTime:    change.BeforeTime,
		BeforePoints:  change.BeforePoints,
		AfterTime:     change.AfterTime,
		AfterPoints:   change.AfterPoints,
		RelatedType:   "card",
		RelatedID:     card.CardID,
		Remark:        "客户端卡密充值",
	}).Error
}
