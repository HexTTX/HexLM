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

// PrepareCardEntitlementContract validates a card snapshot using the current
// product contract for modern product types while keeping historical named
// card types compatible with the legacy usage contract.
func PrepareCardEntitlementContract(contract CardUsageContract) (CardUsageContract, error) {
	if !IsModernProductCardType(contract.CardType) {
		// Keep the historical Card.Type normalizer in front of the usage
		// contract. Legacy values such as month/trial may carry fields that
		// are not represented by the modern Product contract, so they must
		// retain their existing compatibility semantics.
		timeValue, pointsValue, err := NormalizeProductEntitlements(
			contract.CardType,
			contract.IsPermanent,
			contract.IsUnlimitedPoints,
			contract.TimeValue,
			contract.PointsValue,
		)
		if err != nil {
			return CardUsageContract{}, err
		}
		contract.TimeValue = timeValue
		contract.PointsValue = pointsValue
		return PrepareCardUsageContract(contract)
	}
	if contract.UsageType == "" {
		contract.UsageType = models.CardUsageLogin
	}
	// Cards historically defaulted unbind_quota to one. Modern login/recharge
	// cards must not inherit that storage default; only an explicit unbind
	// product may carry a quota.
	if contract.CardType != models.ProductTypeUnbind && contract.UsageType != models.CardUsageUnbind {
		contract.UnbindQuota = 0
	}

	productContract, err := PrepareProductCardContract(ProductCardContract{
		ProductType:       contract.CardType,
		CardUsageType:     contract.UsageType,
		TimeValue:         contract.TimeValue,
		PointsValue:       contract.PointsValue,
		IsPermanent:       contract.IsPermanent,
		IsUnlimitedPoints: contract.IsUnlimitedPoints,
		UnbindQuota:       contract.UnbindQuota,
	})
	if err != nil {
		if errors.Is(err, ErrEntitlementKindsConflict) {
			return CardUsageContract{}, fmt.Errorf("%w: %w", ErrInvalidCardUsageContract, err)
		}
		// Keep the historical service-level error category discoverable for
		// callers while exposing the stricter product contract as well.
		return CardUsageContract{}, fmt.Errorf("%w: %w", ErrInvalidCardUsageContract, err)
	}
	return CardUsageContract{
		CardType:          productContract.ProductType,
		UsageType:         productContract.CardUsageType,
		TimeValue:         productContract.TimeValue,
		PointsValue:       productContract.PointsValue,
		IsPermanent:       productContract.IsPermanent,
		IsUnlimitedPoints: productContract.IsUnlimitedPoints,
		UnbindQuota:       productContract.UnbindQuota,
	}, nil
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

func cardUsageContractFromCard(card *models.Card) CardUsageContract {
	return CardUsageContract{
		CardType:          card.Type,
		UsageType:         card.UsageType,
		TimeValue:         card.TimeValue,
		PointsValue:       card.PointsValue,
		IsPermanent:       card.IsPermanent,
		IsUnlimitedPoints: card.IsUnlimitedPoints,
		UnbindQuota:       card.UnbindQuota,
	}
}
