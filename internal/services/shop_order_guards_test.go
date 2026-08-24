package services

import (
	"testing"

	"github.com/stretchr/testify/require"
	"hexlm/database/models"
)

func TestShopOrderGuardsClassifyManagedOrdersAndControlledStatusUpdates(t *testing.T) {
	t.Run("managed order classification", func(t *testing.T) {
		require.False(t, isManagedShopOrder(nil))
		require.True(t, isManagedShopOrder(&models.Order{Source: "shop"}))
		require.True(t, isManagedShopOrder(&models.Order{ShopContractVersion: 1}))
		require.False(t, isManagedShopOrder(&models.Order{Source: "admin"}))
	})

	t.Run("authoritative expiry reconciliation", func(t *testing.T) {
		require.False(t, requiresAuthoritativeShopExpiryReconciliation(nil))
		require.False(t, requiresAuthoritativeShopExpiryReconciliation(&models.Order{Source: "shop"}))
		require.False(t, requiresAuthoritativeShopExpiryReconciliation(&models.Order{ShopContractVersion: 1}))
		require.True(t, requiresAuthoritativeShopExpiryReconciliation(&models.Order{Source: "shop", ShopContractVersion: 1}))
	})

	t.Run("shop controlled status updates", func(t *testing.T) {
		require.False(t, hasShopControlledStatusUpdate(nil))
		require.False(t, hasShopControlledStatusUpdate(map[string]interface{}{"email": "buyer@example.com"}))
		require.True(t, hasShopControlledStatusUpdate(map[string]interface{}{"status": 1}))

		for _, status := range []string{
			models.OrderStatusPaid,
			models.OrderStatusDelivered,
			models.OrderStatusCompleted,
			models.OrderStatusRecharging,
			models.OrderStatusRefunding,
			models.OrderStatusRefunded,
			models.OrderStatusRefundFailed,
		} {
			require.True(t, hasShopControlledStatusUpdate(map[string]interface{}{"status": status}), status)
		}

		for _, status := range []string{models.OrderStatusPending, models.OrderStatusCancelled, ""} {
			require.False(t, hasShopControlledStatusUpdate(map[string]interface{}{"status": status}), status)
		}
	})
}
