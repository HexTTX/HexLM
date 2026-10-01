package api

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"hexlm/database/models"
	"hexlm/internal/services"
	"hexlm/payment"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

const merchantTestOwner = "merchant-owner"

func setupMerchantConfigAPITest(t *testing.T) *gorm.DB {
	t.Helper()
	db := setupCreateAppSecurityTest(t)
	require.NoError(t, db.AutoMigrate(&models.MerchantConfig{}, &models.Purchase{}))
	tests := 0
	restore := services.SetMerchantConnectionForTest(func(m *models.MerchantConfig) string {
		tests++
		if m.Name == "测不通" {
			return "微信不认这套密钥"
		}
		return models.MerchantTestPass
	}, func(*payment.WxpayConfig) (string, error) { return "[]", nil })
	t.Cleanup(restore)
	return db
}

func callMerchantHandler(t *testing.T, handler gin.HandlerFunc, method, owner string, params gin.Params, body any) *httptest.ResponseRecorder {
	t.Helper()
	payload := ""
	if body != nil {
		data, err := json.Marshal(body)
		require.NoError(t, err)
		payload = string(data)
	}
	request := httptest.NewRequest(method, "/api/v1/system/merchant-configs", strings.NewReader(payload))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = request
	c.Set("user_id", owner)
	c.Params = params
	handler(c)
	return recorder
}

func merchantKeyPair(t *testing.T) (string, string) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	privateDER, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)
	publicDER, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	require.NoError(t, err)
	return string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privateDER})),
		string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: publicDER}))
}

func weChatMerchantBody(t *testing.T, name, merchantID string) map[string]any {
	privatePEM, publicPEM := merchantKeyPair(t)
	return map[string]any{
		"name": name, "pay_channel": "WeChat", "merchant_id": merchantID, "app_id": "wx1234567890abcdef",
		"merchant_key": privatePEM, "merchant_key_serial": "3775B6A45ACD5888", "api_v3_key": "12345678901234567890123456789012",
		"verify_mode": "PubKey", "channel_key_id": "PUB_KEY_ID_0001", "channel_key": publicPEM,
		"daily_cap_minor": nil, "is_default": true, "enabled": true,
	}
}

func decodeMerchantView(t *testing.T, recorder *httptest.ResponseRecorder) services.MerchantConfigView {
	t.Helper()
	var view services.MerchantConfigView
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &view), recorder.Body.String())
	return view
}

func TestMerchantConfigAPIKeepsConfigsForTheOwner(t *testing.T) {
	db := setupMerchantConfigAPITest(t)
	require.NoError(t, db.Create(&models.App{AppID: "line-1", UserID: merchantTestOwner, Name: "绘图工坊"}).Error)

	body := weChatMerchantBody(t, "公司 A 微信", "1900000001")
	created := callMerchantHandler(t, CreateMerchantConfig, http.MethodPost, merchantTestOwner, nil, body)
	require.Equal(t, http.StatusOK, created.Code, created.Body.String())
	require.NotContains(t, created.Body.String(), "PRIVATE KEY", "secrets never come back")
	require.NotContains(t, created.Body.String(), "12345678901234567890123456789012")
	view := decodeMerchantView(t, created)
	require.Equal(t, "pass", view.TestStatus)
	require.True(t, view.IsDefault)
	id := view.MerchantConfigID

	require.Equal(t, http.StatusConflict, callMerchantHandler(t, CreateMerchantConfig, http.MethodPost, merchantTestOwner, nil,
		weChatMerchantBody(t, "重复", "1900000001")).Code)
	bad := weChatMerchantBody(t, "坏的", "1900000002")
	bad["api_v3_key"] = "short"
	response := callMerchantHandler(t, CreateMerchantConfig, http.MethodPost, merchantTestOwner, nil, bad)
	require.Equal(t, http.StatusBadRequest, response.Code)
	require.Contains(t, response.Body.String(), "32 位")
	badCap := weChatMerchantBody(t, "坏上限", "1900000002")
	badCap["daily_cap_minor"] = "5000 元"
	require.Equal(t, http.StatusBadRequest, callMerchantHandler(t, CreateMerchantConfig, http.MethodPost, merchantTestOwner, nil, badCap).Code)

	list := callMerchantHandler(t, GetMerchantConfigs, http.MethodGet, merchantTestOwner, nil, nil)
	require.Equal(t, http.StatusOK, list.Code)
	var listed struct {
		Items        []services.MerchantConfigView `json:"items"`
		MaxNameChars int                           `json:"max_name_chars"`
	}
	require.NoError(t, json.Unmarshal(list.Body.Bytes(), &listed))
	require.Len(t, listed.Items, 1)
	require.Equal(t, 30, listed.MaxNameChars)
	other := callMerchantHandler(t, GetMerchantConfigs, http.MethodGet, "someone-else", nil, nil)
	require.Equal(t, `{"items":[],"max_name_chars":30}`, other.Body.String())

	update := map[string]any{"name": "改名了", "merchant_key_serial": "3775B6A45ACD5888", "verify_mode": "PubKey",
		"channel_key_id": view.ChannelKeyID, "channel_key": view.ChannelKey, "daily_cap_minor": 500000, "is_default": true, "enabled": true}
	updated := callMerchantHandler(t, UpdateMerchantConfig, http.MethodPut, merchantTestOwner, gin.Params{{Key: "id", Value: id}}, update)
	require.Equal(t, http.StatusOK, updated.Code, updated.Body.String())
	require.Equal(t, "改名了", decodeMerchantView(t, updated).Name)
	withIdentity := map[string]any{"name": "x", "merchant_id": "1900000009", "enabled": true}
	require.Equal(t, http.StatusBadRequest, callMerchantHandler(t, UpdateMerchantConfig, http.MethodPut, merchantTestOwner,
		gin.Params{{Key: "id", Value: id}}, withIdentity).Code, "the merchant number cannot be sent on update")
	require.Equal(t, http.StatusNotFound, callMerchantHandler(t, UpdateMerchantConfig, http.MethodPut, "someone-else",
		gin.Params{{Key: "id", Value: id}}, update).Code)

	tested := callMerchantHandler(t, TestMerchantConfig, http.MethodPost, merchantTestOwner, gin.Params{{Key: "id", Value: id}}, nil)
	require.Equal(t, http.StatusOK, tested.Code)
	require.Equal(t, "pass", decodeMerchantView(t, tested).TestStatus)

	picked := callMerchantHandler(t, SetPayRef, http.MethodPut, merchantTestOwner, gin.Params{{Key: "sid", Value: "line-1"}},
		map[string]any{"wallet": "WeChat", "merchant_config_id": id})
	require.Equal(t, http.StatusOK, picked.Code, picked.Body.String())
	var item services.PayRefItem
	require.NoError(t, json.Unmarshal(picked.Body.Bytes(), &item))
	require.Equal(t, id, item.Wallets["WeChat"].EffectiveID)
	require.Equal(t, http.StatusNotFound, callMerchantHandler(t, SetPayRef, http.MethodPut, "someone-else",
		gin.Params{{Key: "sid", Value: "line-1"}}, map[string]any{"wallet": "WeChat", "merchant_config_id": ""}).Code)
	refs := callMerchantHandler(t, GetPayRefs, http.MethodGet, merchantTestOwner, nil, nil)
	require.Contains(t, refs.Body.String(), `"effective_name":"改名了"`)

	require.Equal(t, http.StatusConflict, callMerchantHandler(t, DeleteMerchantConfig, http.MethodDelete, merchantTestOwner,
		gin.Params{{Key: "id", Value: id}}, nil).Code, "a picked config only disables")
	require.Equal(t, http.StatusOK, callMerchantHandler(t, SetPayRef, http.MethodPut, merchantTestOwner, gin.Params{{Key: "sid", Value: "line-1"}},
		map[string]any{"wallet": "WeChat", "merchant_config_id": ""}).Code)
	require.Equal(t, http.StatusOK, callMerchantHandler(t, DeleteMerchantConfig, http.MethodDelete, merchantTestOwner,
		gin.Params{{Key: "id", Value: id}}, nil).Code)

	var actions []string
	require.NoError(t, db.Model(&models.OperationLog{}).Where("module = ?", merchantConfigAuditModule).Order("created_at").Pluck("action", &actions).Error)
	require.Equal(t, []string{"create", "update", "test", "pay_refs", "pay_refs", "delete"}, actions)
}

func TestMerchantConfigAPIReportsAFailedTestAsAResult(t *testing.T) {
	setupMerchantConfigAPITest(t)
	created := callMerchantHandler(t, CreateMerchantConfig, http.MethodPost, merchantTestOwner, nil, weChatMerchantBody(t, "测不通", "1900000003"))
	require.Equal(t, http.StatusOK, created.Code, "a failed test does not undo the save")
	view := decodeMerchantView(t, created)
	require.Equal(t, "fail", view.TestStatus)
	require.Equal(t, "微信不认这套密钥", view.TestMessage)
}
