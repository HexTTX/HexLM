/******************************************************************************
 *  File: internal/services/product_card_contract_test.go
 *  Description: Unit tests for product_card_contract module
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
	"testing"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func TestPrepareOrderCardContractRejectsUnknownProductTypeWithoutMutation(t *testing.T) {
	order := &models.Order{
		ProductType: "unsupported", CardUsageType: models.CardUsageLogin,
		TimeValue: 30, PointsValue: 0,
	}
	original := *order

	err := PrepareOrderCardContract(order)
	require.Error(t, err)
	require.ErrorIs(t, err, ErrInvalidProductCardContract)
	require.Equal(t, original, *order)
}

func TestPrepareOrderCardContractDoesNotMutateOnLegacyValidationFailure(t *testing.T) {
	order := &models.Order{
		ProductType: "month", CardUsageType: "invalid", TimeValue: 30,
	}
	original := *order

	err := PrepareOrderCardContract(order)
	require.Error(t, err)
	require.True(t, errors.Is(err, ErrInvalidCardUsageContract))
	require.Equal(t, original, *order)
}

func TestPrepareCardUsageContractCanonicalizesModernQuota(t *testing.T) {
	contract, err := PrepareCardUsageContract(CardUsageContract{
		CardType: models.ProductTypeTime, UsageType: models.CardUsageLogin,
		TimeValue: 30, UnbindQuota: 99,
	})
	require.NoError(t, err)
	require.Zero(t, contract.UnbindQuota)
}

func TestPrepareCardEntitlementContractWrapsConflictingKinds(t *testing.T) {
	_, err := PrepareCardEntitlementContract(CardUsageContract{
		CardType: models.ProductTypeCombo, UsageType: models.CardUsageLogin,
		IsPermanent: true, IsUnlimitedPoints: true,
	})
	require.ErrorIs(t, err, ErrInvalidCardUsageContract)
	require.ErrorIs(t, err, ErrEntitlementKindsConflict)
}

func TestValidateProductCardContract(t *testing.T) {
	tests := []struct {
		name              string
		productType       string
		usageType         string
		timeValue         int
		pointsValue       int
		isPermanent       bool
		isUnlimitedPoints bool
		unbindQuota       int
		wantErr           bool
	}{
		{name: "login time", productType: models.ProductTypeTime, usageType: models.CardUsageLogin, timeValue: 1440},
		{name: "recharge permanent", productType: models.ProductTypeTime, usageType: models.CardUsageRecharge, isPermanent: true},
		{name: "login points", productType: models.ProductTypePoints, usageType: models.CardUsageLogin, pointsValue: 64},
		{name: "recharge unlimited", productType: models.ProductTypePoints, usageType: models.CardUsageRecharge, isUnlimitedPoints: true},
		{name: "combo time", productType: models.ProductTypeCombo, usageType: models.CardUsageLogin, timeValue: 1440},
		{name: "combo points", productType: models.ProductTypeCombo, usageType: models.CardUsageRecharge, pointsValue: 64},
		{name: "combo both", productType: models.ProductTypeCombo, usageType: models.CardUsageLogin, timeValue: 1440, pointsValue: 64},
		{name: "combo permanent", productType: models.ProductTypeCombo, usageType: models.CardUsageLogin, pointsValue: 64, isPermanent: true},
		{name: "combo unlimited", productType: models.ProductTypeCombo, usageType: models.CardUsageRecharge, timeValue: 1440, isUnlimitedPoints: true},
		{name: "unbind quota", productType: models.ProductTypeUnbind, usageType: models.CardUsageUnbind, unbindQuota: 2},
		{name: "time without entitlement", productType: models.ProductTypeTime, usageType: models.CardUsageLogin, wantErr: true},
		{name: "points without entitlement", productType: models.ProductTypePoints, usageType: models.CardUsageRecharge, wantErr: true},
		{name: "combo without entitlement", productType: models.ProductTypeCombo, usageType: models.CardUsageLogin, wantErr: true},
		{name: "time carrying points", productType: models.ProductTypeTime, usageType: models.CardUsageLogin, timeValue: 1440, pointsValue: 1, wantErr: true},
		{name: "points carrying time", productType: models.ProductTypePoints, usageType: models.CardUsageLogin, timeValue: 1, pointsValue: 64, wantErr: true},
		{name: "permanent with minutes", productType: models.ProductTypeTime, usageType: models.CardUsageLogin, timeValue: 1, isPermanent: true, wantErr: true},
		{name: "unlimited with points", productType: models.ProductTypePoints, usageType: models.CardUsageLogin, pointsValue: 1, isUnlimitedPoints: true, wantErr: true},
		{name: "login unbind product", productType: models.ProductTypeUnbind, usageType: models.CardUsageLogin, unbindQuota: 1, wantErr: true},
		{name: "unbind time product", productType: models.ProductTypeTime, usageType: models.CardUsageUnbind, timeValue: 1440, unbindQuota: 1, wantErr: true},
		{name: "unbind missing quota", productType: models.ProductTypeUnbind, usageType: models.CardUsageUnbind, wantErr: true},
		{name: "unbind carrying entitlement", productType: models.ProductTypeUnbind, usageType: models.CardUsageUnbind, timeValue: 1, unbindQuota: 1, wantErr: true},
		{name: "ordinary product carrying quota", productType: models.ProductTypeTime, usageType: models.CardUsageLogin, timeValue: 1440, unbindQuota: 1, wantErr: true},
		{name: "unknown product type", productType: "other", usageType: models.CardUsageLogin, timeValue: 1, wantErr: true},
		{name: "unknown usage type", productType: models.ProductTypeTime, usageType: "other", timeValue: 1, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateProductCardContract(ProductCardContract{
				ProductType:       tt.productType,
				CardUsageType:     tt.usageType,
				TimeValue:         tt.timeValue,
				PointsValue:       tt.pointsValue,
				IsPermanent:       tt.isPermanent,
				IsUnlimitedPoints: tt.isUnlimitedPoints,
				UnbindQuota:       tt.unbindQuota,
			})
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestNormalizeProductEntitlementsKeepsLegacyCardTypesCompatible(t *testing.T) {
	timeValue, pointsValue, err := NormalizeProductEntitlements("month", false, false, 43200, 0)
	require.NoError(t, err)
	require.Equal(t, 43200, timeValue)
	require.Zero(t, pointsValue)
}

func TestNormalizeProductEntitlementsAllowsModernComboFlags(t *testing.T) {
	timeValue, pointsValue, err := NormalizeProductEntitlements(models.ProductTypeCombo, true, false, 120, 64)
	require.NoError(t, err)
	require.Zero(t, timeValue)
	require.Equal(t, 64, pointsValue)

	timeValue, pointsValue, err = NormalizeProductEntitlements(models.ProductTypeCombo, false, true, 120, 64)
	require.NoError(t, err)
	require.Equal(t, 120, timeValue)
	require.Zero(t, pointsValue)
}
