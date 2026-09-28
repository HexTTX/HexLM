/******************************************************************************
 *  File: api/shop_order_admin_dto.go
 *  Description: HTTP API handlers for shop / order / admin, providing adminShopOrderFulfillmentDTO and related types
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-09
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package api

import (
	"time"

	"hexlm/database/models"
	"hexlm/internal/services"

	"gorm.io/gorm"
)

type adminShopOrderFulfillmentDTO struct {
	Status       string  `json:"status"`
	ReviewReason string  `json:"review_reason,omitempty"`
	RedeemCodeID *string `json:"redeem_code_id,omitempty"`
	// CardState says where the delivered card stands; its number is never shown in the console.
	CardState   string  `json:"card_state,omitempty"`
	DeliveredAt *string `json:"delivered_at,omitempty"`
}

type adminShopOrderReceiptDTO struct {
	Status string `json:"status"`
}

type adminShopOrderResponse struct {
	models.Order
	IsShopOrder   bool                          `json:"is_shop_order"`
	Fulfillment   *adminShopOrderFulfillmentDTO `json:"fulfillment,omitempty"`
	Receipt       *adminShopOrderReceiptDTO     `json:"receipt,omitempty"`
	Notifications map[string]string             `json:"notifications,omitempty"`
}

const adminShopOrderIDsCondition = "order_id IN ?"

type adminShopOrderFacts struct {
	fulfillments  map[string]models.OrderFulfillment
	cardStates    map[string]string
	receipts      map[string]models.ShopPaymentReceipt
	notifications map[string]map[string]string
}

func buildAdminShopOrderResponses(db *gorm.DB, orders []models.Order) ([]adminShopOrderResponse, error) {
	responses := make([]adminShopOrderResponse, len(orders))
	if len(orders) == 0 {
		return responses, nil
	}
	orderIDs := make([]string, 0, len(orders))
	for _, order := range orders {
		if isAdminShopOrder(order) {
			orderIDs = append(orderIDs, order.OrderID)
		}
	}
	facts, err := loadAdminShopOrderFacts(db, orderIDs)
	if err != nil {
		return nil, err
	}
	for index, order := range orders {
		responses[index] = buildAdminShopOrderResponse(order, facts)
	}
	return responses, nil
}

func isAdminShopOrder(order models.Order) bool {
	return order.Source == "shop" || order.ShopContractVersion > 0
}

func loadAdminShopOrderFacts(db *gorm.DB, orderIDs []string) (adminShopOrderFacts, error) {
	facts := adminShopOrderFacts{
		fulfillments:  make(map[string]models.OrderFulfillment, len(orderIDs)),
		cardStates:    make(map[string]string, len(orderIDs)),
		receipts:      make(map[string]models.ShopPaymentReceipt, len(orderIDs)),
		notifications: make(map[string]map[string]string, len(orderIDs)),
	}
	if len(orderIDs) == 0 {
		return facts, nil
	}
	var fulfillmentRows []models.OrderFulfillment
	if err := db.Where(adminShopOrderIDsCondition, orderIDs).Find(&fulfillmentRows).Error; err != nil {
		return adminShopOrderFacts{}, err
	}
	cardIDs := make([]string, 0, len(fulfillmentRows))
	for _, fulfillment := range fulfillmentRows {
		facts.fulfillments[fulfillment.OrderID] = fulfillment
		if fulfillment.RedeemCodeID != nil {
			cardIDs = append(cardIDs, *fulfillment.RedeemCodeID)
		}
	}
	if len(cardIDs) > 0 {
		var cards []models.RedeemCode
		if err := db.Where("redeem_code_id IN ?", cardIDs).Find(&cards).Error; err != nil {
			return adminShopOrderFacts{}, err
		}
		now := time.Now()
		for index := range cards {
			facts.cardStates[cards[index].RedeemCodeID] = services.RedeemCodeState(&cards[index], now)
		}
	}
	var receiptRows []models.ShopPaymentReceipt
	if err := db.Where(adminShopOrderIDsCondition, orderIDs).Find(&receiptRows).Error; err != nil {
		return adminShopOrderFacts{}, err
	}
	for _, receipt := range receiptRows {
		facts.receipts[receipt.OrderID] = receipt
	}
	var deliveryRows []models.ShopNotificationDelivery
	if err := db.Where(adminShopOrderIDsCondition, orderIDs).Order("generation_sequence ASC, created_at ASC, delivery_id ASC").Find(&deliveryRows).Error; err != nil {
		return adminShopOrderFacts{}, err
	}
	for _, delivery := range deliveryRows {
		addAdminShopOrderNotification(facts.notifications, delivery)
	}
	return facts, nil
}

func addAdminShopOrderNotification(notifications map[string]map[string]string, delivery models.ShopNotificationDelivery) {
	if notifications[delivery.OrderID] == nil {
		notifications[delivery.OrderID] = map[string]string{}
	}
	if bucket, ok := shopNotificationResponseBucket(delivery.EventType); ok {
		notifications[delivery.OrderID][bucket] = delivery.Status
	}
}

func buildAdminShopOrderResponse(order models.Order, facts adminShopOrderFacts) adminShopOrderResponse {
	response := adminShopOrderResponse{Order: order, IsShopOrder: isAdminShopOrder(order)}
	if !response.IsShopOrder {
		return response
	}
	if fulfillment, ok := facts.fulfillments[order.OrderID]; ok {
		response.Fulfillment = buildAdminShopOrderFulfillmentDTO(fulfillment)
		if fulfillment.RedeemCodeID != nil {
			response.Fulfillment.CardState = facts.cardStates[*fulfillment.RedeemCodeID]
		}
	}
	if receipt, ok := facts.receipts[order.OrderID]; ok {
		response.Receipt = &adminShopOrderReceiptDTO{Status: receipt.Status}
	}
	response.Notifications = facts.notifications[order.OrderID]
	return response
}

func buildAdminShopOrderFulfillmentDTO(fulfillment models.OrderFulfillment) *adminShopOrderFulfillmentDTO {
	item := &adminShopOrderFulfillmentDTO{Status: fulfillment.Status, ReviewReason: fulfillment.ReviewReason, RedeemCodeID: fulfillment.RedeemCodeID}
	if fulfillment.DeliveredAt != nil {
		formatted := fulfillment.DeliveredAt.UTC().Format(time.RFC3339Nano)
		item.DeliveredAt = &formatted
	}
	return item
}
