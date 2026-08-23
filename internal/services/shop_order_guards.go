/******************************************************************************
 *  File: internal/services/shop_order_guards.go
 *  Description: Business service for shop / order, with helper functions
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

	"hexlm/database/models"
)

var (
	ErrShopOrderStateManaged        = errors.New("shop order state is managed by the shop workflow")
	ErrShopOrderFulfillmentRequired = errors.New("shop order fulfillment requires the shop delivery workflow")
	ErrShopOrderDeletionForbidden   = errors.New("shop orders cannot be deleted through the generic order workflow")
)

func isManagedShopOrder(order *models.Order) bool {
	return order != nil && (order.ShopContractVersion > 0 || order.Source == "shop")
}

// requiresAuthoritativeShopExpiryReconciliation intentionally excludes legacy
// shop orders. Their expiration remains evidence-gated by the reconciliation scan.
func requiresAuthoritativeShopExpiryReconciliation(order *models.Order) bool {
	return order != nil && order.Source == "shop" && order.ShopContractVersion > 0
}

func hasShopControlledStatusUpdate(updates map[string]interface{}) bool {
	value, ok := updates["status"]
	if !ok {
		return false
	}
	status, ok := value.(string)
	if !ok {
		return true
	}
	switch status {
	case models.OrderStatusPaid, models.OrderStatusDelivered, models.OrderStatusCompleted,
		models.OrderStatusRecharging, models.OrderStatusRefunding, models.OrderStatusRefunded,
		models.OrderStatusRefundFailed:
		return true
	default:
		return false
	}
}
