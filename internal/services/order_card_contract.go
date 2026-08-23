/******************************************************************************
 *  File: internal/services/order_card_contract.go
 *  Description: Business service for order / card, exposing PrepareOrderCardContract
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
	"fmt"

	"hexlm/database/models"
)

// PrepareOrderCardContract canonicalizes the card entitlement snapshot carried
// by an Order. Modern Product types use the strict product contract; historical
// Card.Type values keep the legacy normalizer for compatibility.
func PrepareOrderCardContract(order *models.Order) error {
	if order == nil {
		return fmt.Errorf("%w: 订单不能为空", ErrInvalidProductCardContract)
	}
	canonical := *order
	if canonical.CardUsageType == "" {
		canonical.CardUsageType = models.CardUsageLogin
	}

	if canonical.ProductType == "" {
		if err := prepareLegacyOrderCardContract(&canonical); err != nil {
			return err
		}
		*order = canonical
		return nil
	}

	if isModernProductType(canonical.ProductType) {
		contract, err := PrepareProductCardContract(ProductCardContract{
			ProductType:       canonical.ProductType,
			CardUsageType:     canonical.CardUsageType,
			TimeValue:         canonical.TimeValue,
			PointsValue:       canonical.PointsValue,
			IsPermanent:       canonical.IsPermanent,
			IsUnlimitedPoints: canonical.IsUnlimitedPoints,
			UnbindQuota:       canonical.UnbindQuota,
		})
		if err != nil {
			return err
		}
		applyOrderCardContract(&canonical, contract)
		*order = canonical
		return nil
	}

	if _, ok := models.CardTypes[canonical.ProductType]; !ok {
		return fmt.Errorf("%w: 未知历史卡类型", ErrInvalidProductCardContract)
	}
	if err := prepareHistoricalOrderCardContract(&canonical); err != nil {
		return err
	}
	*order = canonical
	return nil
}

func prepareLegacyOrderCardContract(order *models.Order) error {
	if order.CardUsageType == models.CardUsageUnbind || order.UnbindQuota != 0 {
		return fmt.Errorf("%w: 无商品类型的订单不能携带换绑权益", ErrInvalidProductCardContract)
	}
	if order.TimeValue < 0 || order.PointsValue < 0 {
		return fmt.Errorf("%w: 权益值不能为负数", ErrInvalidProductCardContract)
	}
	if order.IsPermanent && order.IsUnlimitedPoints {
		return ErrEntitlementKindsConflict
	}
	if order.IsPermanent {
		order.TimeValue = 0
	}
	if order.IsUnlimitedPoints {
		order.PointsValue = 0
	}
	_, err := PrepareCardUsageContract(CardUsageContract{
		CardType:          "",
		UsageType:         order.CardUsageType,
		TimeValue:         order.TimeValue,
		PointsValue:       order.PointsValue,
		IsPermanent:       order.IsPermanent,
		IsUnlimitedPoints: order.IsUnlimitedPoints,
		UnbindQuota:       order.UnbindQuota,
	})
	return err
}

func prepareHistoricalOrderCardContract(order *models.Order) error {
	// Historical order snapshots used values such as month and points_100.
	timeValue, pointsValue, err := NormalizeProductEntitlements(
		order.ProductType,
		order.IsPermanent,
		order.IsUnlimitedPoints,
		order.TimeValue,
		order.PointsValue,
	)
	if err != nil {
		return err
	}
	contract, err := PrepareCardUsageContract(CardUsageContract{
		CardType:          order.ProductType,
		UsageType:         order.CardUsageType,
		TimeValue:         timeValue,
		PointsValue:       pointsValue,
		IsPermanent:       order.IsPermanent,
		IsUnlimitedPoints: order.IsUnlimitedPoints,
		UnbindQuota:       order.UnbindQuota,
	})
	if err != nil {
		return err
	}
	order.TimeValue = contract.TimeValue
	order.PointsValue = contract.PointsValue
	order.CardUsageType = contract.UsageType
	return nil
}

func applyOrderCardContract(order *models.Order, contract ProductCardContract) {
	order.ProductType = contract.ProductType
	order.TimeValue = contract.TimeValue
	order.PointsValue = contract.PointsValue
	order.IsPermanent = contract.IsPermanent
	order.IsUnlimitedPoints = contract.IsUnlimitedPoints
	order.CardUsageType = contract.CardUsageType
	order.UnbindQuota = contract.UnbindQuota
}

func isModernProductType(productType string) bool {
	switch productType {
	case models.ProductTypeTime, models.ProductTypePoints, models.ProductTypeCombo, models.ProductTypeUnbind:
		return true
	default:
		return false
	}
}
