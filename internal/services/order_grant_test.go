package services

import (
	"context"
	"testing"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func TestOrderSnapshotGrantMapsLegacyProducts(t *testing.T) {
	cases := []struct {
		name     string
		snapshot productSnapshot
		grant    Grant
	}{
		{"permanent", productSnapshot{productType: models.ProductTypeTime, permanent: true}, lifeGrant},
		{"one day", productSnapshot{productType: models.ProductTypeTime, minutes: 1440}, Grant{Kind: GrantTime, Tier: models.TimeTierDays, Seconds: day}},
		{"week", productSnapshot{productType: models.ProductTypeTime, minutes: 10080}, weekGrant},
		{"month", productSnapshot{productType: models.ProductTypeTime, minutes: 43200}, monthGrant},
		{"season", productSnapshot{productType: models.ProductTypeTime, minutes: 129600}, Grant{Kind: GrantTime, Tier: models.TimeTierSeason, Seconds: 90 * day}},
		{"year", productSnapshot{productType: models.ProductTypeTime, minutes: 525600}, Grant{Kind: GrantTime, Tier: models.TimeTierYear, Seconds: 365 * day}},
		{"custom minutes", productSnapshot{productType: models.ProductTypeTime, minutes: 90}, Grant{Kind: GrantTime, Tier: models.TimeTierCustom, Seconds: 90 * 60}},
		{"coins", productSnapshot{productType: models.ProductTypePoints, points: 100}, Grant{Kind: GrantCoin, Tier: coinTierCustom, Coins: 100}},
		{"combo with time only", productSnapshot{productType: models.ProductTypeCombo, minutes: 1440}, Grant{Kind: GrantTime, Tier: models.TimeTierDays, Seconds: day}},
	}
	for _, tc := range cases {
		grant, err := orderSnapshotGrant(tc.snapshot)
		require.NoError(t, err, tc.name)
		require.Equal(t, tc.grant, grant, tc.name)
	}
}

func TestOrderSnapshotGrantRefusesWhatNoCardCanCarry(t *testing.T) {
	for name, snapshot := range map[string]productSnapshot{
		"unlimited coins":     {productType: models.ProductTypePoints, unlimitedPoints: true},
		"time and coins both": {productType: models.ProductTypeCombo, minutes: 60, points: 5},
		"life and coins both": {productType: models.ProductTypeCombo, permanent: true, points: 5},
		"nothing":             {productType: models.ProductTypeTime},
	} {
		_, err := orderSnapshotGrant(snapshot)
		require.ErrorIs(t, err, ErrItemCodeInvalid, name)
		require.ErrorIs(t, requireMintableSnapshot(snapshot), ErrItemCodeInvalid, name)
	}
	for name, snapshot := range map[string]productSnapshot{
		"unbind usage":   {productType: models.ProductTypeTime, usageType: models.CardUsageUnbind},
		"unbind product": {productType: models.ProductTypeUnbind},
	} {
		_, err := orderSnapshotGrant(snapshot)
		require.ErrorIs(t, err, ErrItemCodeNotRedeemable, name)
		require.NoError(t, requireMintableSnapshot(snapshot), "rebind cards are issued, then spent at first authentication")
	}
}

func TestOrderGrantResolverReadsTheOrder(t *testing.T) {
	db := setupIdentityServiceTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.Order{}))
	require.NoError(t, db.Create(&models.Order{OrderID: "order-1", OrderNo: "ORD-1", AppID: "line-1", ProductType: models.ProductTypeTime, TimeValue: 10080}).Error)
	resolver := NewOrderGrantResolver(db)

	grant, err := resolver.GrantFor(context.Background(), "order-1")
	require.NoError(t, err)
	require.Equal(t, weekGrant, grant)
	_, err = resolver.GrantFor(context.Background(), "missing")
	require.ErrorIs(t, err, ErrPurchaseNotFound)
}
