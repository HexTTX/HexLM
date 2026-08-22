package services

import (
	"hexlm/database/models"

	"gorm.io/gorm"
)

func createCardRechargeBalanceLog(
	tx *gorm.DB,
	ownerID string,
	user *models.LicenseUser,
	card *models.Card,
	beforeTime, beforePoints, afterTime, afterPoints int,
) error {
	return tx.Create(&models.BalanceLog{
		UserID:        ownerID,
		AppID:         user.AppID,
		LicenseUserID: user.UserID,
		Username:      user.Username,
		Type:          models.BalanceLogTypeRecharge,
		TimeChange:    card.TimeValue,
		PointsChange:  card.PointsValue,
		BeforeTime:    beforeTime,
		BeforePoints:  beforePoints,
		AfterTime:     afterTime,
		AfterPoints:   afterPoints,
		RelatedType:   "card",
		RelatedID:     card.CardID,
		Remark:        "客户端卡密充值",
	}).Error
}
