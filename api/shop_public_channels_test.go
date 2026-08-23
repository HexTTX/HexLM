/******************************************************************************
 *  File: api/shop_public_channels_test.go
 *  Description: Unit tests for shop_public_channels module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-14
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
	"net/http"
	"testing"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func TestGetShopChannelsValidatesRequestBeforePaymentLookup(t *testing.T) {
	setupShopPaymentLimitTestEnv(t)

	missingProduct := invokeJSONHandler(t, GetShopChannels, http.MethodPost, "/api/shop/channels", map[string]any{"app_id": "shop-limit-app"}, nil)
	require.Equal(t, http.StatusBadRequest, missingProduct.Code)
	require.Equal(t, "invalid_channels_request", decodeJSONBody(t, missingProduct)["code"])

	for _, quantity := range []int{-1} {
		invalidQuantity := invokeJSONHandler(t, GetShopChannels, http.MethodPost, "/api/shop/channels", map[string]any{"app_id": "shop-limit-app", "product_id": "unknown", "quantity": quantity}, nil)
		require.Equal(t, http.StatusBadRequest, invalidQuantity.Code)
		body := decodeJSONBody(t, invalidQuantity)
		require.Equal(t, "invalid_quantity", body["code"])
		require.Equal(t, shopErrorInvalidQuantity, body["error"])
	}

	missingProductRecord := invokeJSONHandler(t, GetShopChannels, http.MethodPost, "/api/shop/channels", map[string]any{"app_id": "shop-limit-app", "product_id": "unknown"}, nil)
	require.Equal(t, http.StatusNotFound, missingProductRecord.Code)
	require.Equal(t, shopErrorProductUnavailable, decodeJSONBody(t, missingProductRecord)["error"])
}

func TestGetShopChannelsEnforcesPerOrderQuantityLimit(t *testing.T) {
	db := setupShopPaymentLimitTestEnv(t)
	require.NoError(t, db.Create(&models.Product{
		ProductID: "channels-quantity-product", AppID: "shop-limit-app", Name: "Channel Quantity Product",
		Type: models.ProductTypeTime, TimeValue: 60, CardUsageType: models.CardUsageLogin,
		Price: 10, Status: models.ProductStatusActive, MaxQuantityPerOrder: 1,
	}).Error)

	response := invokeJSONHandler(t, GetShopChannels, http.MethodPost, "/api/shop/channels", map[string]any{"app_id": "shop-limit-app", "product_id": "channels-quantity-product", "quantity": 2}, nil)
	require.Equal(t, http.StatusBadRequest, response.Code)
	body := decodeJSONBody(t, response)
	require.Equal(t, "quantity_exceeds_limit", body["code"])
	require.Equal(t, shopErrorQuantityExceeded, body["error"])
}
