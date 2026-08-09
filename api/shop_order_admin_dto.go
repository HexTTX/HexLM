package api

import (
	"hexlm/database/models"

	"gorm.io/gorm"
)

type adminShopOrderFulfillmentDTO struct {
	Status       string  `json:"status"`
	ReviewReason string  `json:"review_reason,omitempty"`
	CardID       *string `json:"card_id,omitempty"`
	DeliveredAt  *string `json:"delivered_at,omitempty"`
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

func buildAdminShopOrderResponses(db *gorm.DB, orders []models.Order) ([]adminShopOrderResponse, error) {
	responses := make([]adminShopOrderResponse, len(orders))
	if len(orders) == 0 {
		return responses, nil
	}
	orderIDs := make([]string, 0, len(orders))
	for _, order := range orders {
		if order.Source == "shop" || order.ShopContractVersion > 0 {
			orderIDs = append(orderIDs, order.OrderID)
		}
	}
	fulfillments := make(map[string]models.OrderFulfillment, len(orderIDs))
	receipts := make(map[string]models.ShopPaymentReceipt, len(orderIDs))
	notifications := make(map[string]map[string]string, len(orderIDs))
	if len(orderIDs) > 0 {
		var fulfillmentRows []models.OrderFulfillment
		if err := db.Where("order_id IN ?", orderIDs).Find(&fulfillmentRows).Error; err != nil {
			return nil, err
		}
		for _, fulfillment := range fulfillmentRows {
			fulfillments[fulfillment.OrderID] = fulfillment
		}
		var receiptRows []models.ShopPaymentReceipt
		if err := db.Where("order_id IN ?", orderIDs).Find(&receiptRows).Error; err != nil {
			return nil, err
		}
		for _, receipt := range receiptRows {
			receipts[receipt.OrderID] = receipt
		}
		var deliveryRows []models.ShopNotificationDelivery
		if err := db.Where("order_id IN ?", orderIDs).Order("created_at ASC, delivery_id ASC").Find(&deliveryRows).Error; err != nil {
			return nil, err
		}
		for _, delivery := range deliveryRows {
			if notifications[delivery.OrderID] == nil {
				notifications[delivery.OrderID] = map[string]string{}
			}
			if bucket, ok := shopNotificationResponseBucket(delivery.EventType); ok {
				notifications[delivery.OrderID][bucket] = delivery.Status
			}
		}
	}
	for index, order := range orders {
		response := adminShopOrderResponse{Order: order, IsShopOrder: order.Source == "shop" || order.ShopContractVersion > 0}
		if !response.IsShopOrder {
			responses[index] = response
			continue
		}
		if fulfillment, ok := fulfillments[order.OrderID]; ok {
			item := adminShopOrderFulfillmentDTO{Status: fulfillment.Status, ReviewReason: fulfillment.ReviewReason, CardID: fulfillment.CardID}
			if fulfillment.DeliveredAt != nil {
				formatted := fulfillment.DeliveredAt.UTC().Format("2006-01-02 15:04:05")
				item.DeliveredAt = &formatted
			}
			response.Fulfillment = &item
		}
		if receipt, ok := receipts[order.OrderID]; ok {
			response.Receipt = &adminShopOrderReceiptDTO{Status: receipt.Status}
		}
		response.Notifications = notifications[order.OrderID]
		responses[index] = response
	}
	return responses, nil
}
