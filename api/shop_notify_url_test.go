package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"hexlm/config"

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
