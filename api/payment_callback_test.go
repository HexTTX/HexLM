package api

import (
	"net/http"
	"testing"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupPaymentCallbackAPITestEnv(t *testing.T) *gorm.DB {
	t.Helper()

	gin.SetMode(gin.TestMode)
	oldDB := core.DB
	oldConfig := config.ConfigData

	config.ConfigData = config.DefaultConfig()
	require.NoError(t, kit.InitLogger("", "error", false))

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.PaymentChannel{}, &models.Order{}, &models.App{}, &models.LicenseUser{}, &models.BalanceLog{}, &models.OrderAuditLog{}))
	core.DB = db

	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
		core.DB = oldDB
		config.ConfigData = oldConfig
	})

	return db
}

func TestAlipayCallbackReturnsFailWhenChannelConfigIsMissing(t *testing.T) {
	_ = setupPaymentCallbackAPITestEnv(t)

	router := gin.New()
	RegisterPaymentCallbackRoutes(router)

	resp := performJSONRequest(t, router, http.MethodPost, "/payment/callback/alipay/missing-channel", map[string]any{
		"out_trade_no": "ORDER-MISSING",
	}, nil)

	require.Equal(t, http.StatusBadRequest, resp.Code)
	require.Equal(t, "fail", resp.Body.String())
}

func TestWxpayCallbackReturnsFailPayloadWhenChannelConfigIsMissing(t *testing.T) {
	_ = setupPaymentCallbackAPITestEnv(t)

	router := gin.New()
	RegisterPaymentCallbackRoutes(router)

	resp := performJSONRequest(t, router, http.MethodPost, "/payment/callback/wxpay/missing-channel", map[string]any{
		"out_trade_no": "ORDER-MISSING",
	}, nil)

	require.Equal(t, http.StatusOK, resp.Code)
	body := decodeJSONBody(t, resp)
	require.Equal(t, "FAIL", body["code"])
	require.Equal(t, "channel not found", body["message"])
}

func TestPaymentCallbackRoutesUseDefaultChannelCodes(t *testing.T) {
	db := setupPaymentCallbackAPITestEnv(t)
	require.NoError(t, db.Create(&models.PaymentChannel{
		ID:     "channel-alipay-default",
		UserID: "owner-payment",
		Name:   "Alipay Default",
		Code:   "alipay",
		Type:   "online",
		Status: models.PaymentChannelStatusActive,
		Config: `{"app_id":"app-only"}`,
	}).Error)

	router := gin.New()
	RegisterPaymentCallbackRoutes(router)

	resp := performJSONRequest(t, router, http.MethodPost, "/payment/callback/alipay", map[string]any{
		"out_trade_no": "ORDER-DEFAULT",
	}, nil)

	require.Equal(t, http.StatusBadRequest, resp.Code)
	require.Equal(t, "fail", resp.Body.String())
}
