/******************************************************************************
 *  File: internal/services/card_usage_contract.go
 *  Description: Business service for card, providing CardUsageContract
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-08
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

	"hexlm/database/models"
)

var ErrInvalidCardUsageContract = errors.New("card usage contract invalid")

// CardUsageContract describes only the usage-sensitive part of a Card. CardType
// intentionally remains open so historical values such as month and trial stay valid.
type CardUsageContract struct {
	CardType          string
	UsageType         string
	TimeValue         int
	PointsValue       int
	IsPermanent       bool
	IsUnlimitedPoints bool
	UnbindQuota       int
}

// PrepareCardUsageContract applies the historical default usage before validation.
func PrepareCardUsageContract(contract CardUsageContract) (CardUsageContract, error) {
	if contract.UsageType == "" {
		contract.UsageType = models.CardUsageLogin
	}
	if isModernProductType(contract.CardType) && contract.UsageType != models.CardUsageUnbind {
		contract.UnbindQuota = 0
	}
	if err := ValidateCardUsageContract(contract); err != nil {
		return CardUsageContract{}, fmt.Errorf("%w: %w", ErrInvalidCardUsageContract, err)
	}
	return contract, nil
}

// ValidateCardUsageContract validates unbind semantics without restricting legacy Card.Type values.
func ValidateCardUsageContract(contract CardUsageContract) error {
	if contract.IsPermanent && contract.IsUnlimitedPoints {
		return ErrEntitlementKindsConflict
	}
	switch contract.UsageType {
	case models.CardUsageLogin, models.CardUsageRecharge:
		if contract.CardType == models.ProductTypeUnbind {
			return fmt.Errorf("%w: 换绑卡类型只能用于换绑", ErrInvalidCardUsageContract)
		}
		if isModernProductType(contract.CardType) {
			contract.UnbindQuota = 0
		}
		return nil
	case models.CardUsageUnbind:
		if contract.CardType != models.ProductTypeUnbind || contract.UnbindQuota <= 0 ||
			contract.TimeValue != 0 || contract.PointsValue != 0 || contract.IsPermanent || contract.IsUnlimitedPoints {
			return fmt.Errorf("%w: 换绑卡只能携带正数换绑次数", ErrInvalidCardUsageContract)
		}
		return nil
	default:
		return fmt.Errorf("%w: 未知卡用途", ErrInvalidCardUsageContract)
	}
}

// IsModernProductCardType reports whether a Card.Type uses the current
// Product entitlement contract rather than a historical named card type.
func IsModernProductCardType(cardType string) bool {
	return isModernProductType(cardType)
}
