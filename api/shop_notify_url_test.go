/******************************************************************************
 *  File: api/shop_notify_url_test.go
 *  Description: Unit tests for shop_notify_url module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-06-30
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
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/payment"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestShopPaymentNotifyURLBasePrefersConfiguredPublicBaseURL(t *testing.T) {
	oldConfig := config.ConfigData
	t.Cleanup(func() { config.ConfigData = oldConfig })
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.App.PublicBaseURL = "https://shop.example.com/"

	req := httptest.NewRequest(http.MethodPost, "/api/shop/orders", nil)
	req.Host = "evil.example"
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = req

	base, err := shopPaymentNotifyURLBase(ctx)

	require.NoError(t, err)
	require.Equal(t, "https://shop.example.com/payment/callback", base)
}

func TestShopPaymentNotifyURLBaseRejectsUntrustedHostWhenNoPublicBaseURL(t *testing.T) {
	oldConfig := config.ConfigData
	t.Cleanup(func() { config.ConfigData = oldConfig })
	config.ConfigData = config.DefaultConfig()

	req := httptest.NewRequest(http.MethodPost, "/api/shop/orders", nil)
	req.Host = "evil.example"
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = req

	_, err := shopPaymentNotifyURLBase(ctx)

	require.ErrorIs(t, err, errShopNotifyURLUntrustedHost)
}

func TestShopPaymentNotifyURLBaseAllowsLocalhostFallback(t *testing.T) {
	oldConfig := config.ConfigData
	t.Cleanup(func() { config.ConfigData = oldConfig })
	config.ConfigData = config.DefaultConfig()

	req := httptest.NewRequest(http.MethodPost, "/api/shop/orders", nil)
	req.Host = "localhost:5173"
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = req

	base, err := shopPaymentNotifyURLBase(ctx)

	require.NoError(t, err)
	require.Equal(t, "http://localhost:5173/payment/callback", base)
}

func TestShopPaymentExecutionChannelBindsTrustedProviderURLs(t *testing.T) {
	channel := &models.PaymentChannel{
		ID: "execution-channel", Code: "alipay",
		Config: `{"app_id":"app","notify_url":"https://untrusted.example/callback","return_url":"https://untrusted.example/return"}`,
	}

	executionChannel, err := shopPaymentExecutionChannel(
		channel,
		"https://shop.example.com/payment/callback",
		"https://shop.example.com/shop/demo/orders/ORD-TRUSTED",
	)

	require.NoError(t, err)
	require.NotSame(t, channel, executionChannel)
	require.Contains(t, channel.Config, "untrusted.example")
	var configSnapshot payment.AlipayConfig
	require.NoError(t, json.Unmarshal([]byte(executionChannel.Config), &configSnapshot))
	require.Equal(t, "https://shop.example.com/payment/callback/alipay/execution-channel", configSnapshot.NotifyURL)
	require.Equal(t, "https://shop.example.com/shop/demo/orders/ORD-TRUSTED", configSnapshot.ReturnURL)
}
