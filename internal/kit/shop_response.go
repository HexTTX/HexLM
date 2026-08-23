/******************************************************************************
 *  File: internal/kit/shop_response.go
 *  Description: Shared utilities for shop, exposing SetShopSensitiveResponseHeaders, ShopSensitiveJSON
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

package kit

import "github.com/gin-gonic/gin"

const (
	ShopSensitiveCacheControl   = "no-store"
	ShopSensitivePragma         = "no-cache"
	ShopSensitiveReferrerPolicy = "no-referrer"
)

// SetShopSensitiveResponseHeaders prevents authenticated order details and
// card credentials from being cached or leaked through a referrer.
func SetShopSensitiveResponseHeaders(c *gin.Context) {
	if c == nil {
		return
	}
	c.Header("Cache-Control", ShopSensitiveCacheControl)
	c.Header("Pragma", ShopSensitivePragma)
	c.Header("Referrer-Policy", ShopSensitiveReferrerPolicy)
}

// ShopSensitiveJSON writes a JSON response with the mandatory secret-bearing
// response policy. Public order handlers should use this for every outcome.
func ShopSensitiveJSON(c *gin.Context, status int, payload interface{}) {
	if c == nil {
		return
	}
	SetShopSensitiveResponseHeaders(c)
	c.JSON(status, payload)
}
