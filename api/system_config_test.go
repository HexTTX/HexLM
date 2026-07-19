package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupSystemConfigTestEnv(t *testing.T) *gorm.DB {
	t.Helper()

	gin.SetMode(gin.TestMode)

	oldDB := core.DB
	oldLogger := kit.Logger
	oldSugaredLogger := kit.SugaredLogger
	require.NoError(t, kit.InitLogger("", "error", false))
	t.Cleanup(func() {
		if core.DB != nil {
			if sqlDB, err := core.DB.DB(); err == nil {
				require.NoError(t, sqlDB.Close())
			}
		}
		core.DB = oldDB
		kit.Logger = oldLogger
		kit.SugaredLogger = oldSugaredLogger
	})

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.SystemConfig{}, &models.OperationLog{}))
	core.DB = db

	return db
}

func seedSMSConfig(t *testing.T, db *gorm.DB, provider string) {
	t.Helper()

	configs := []models.SystemConfig{
		{ID: models.ConfigSMSEnabled, Key: models.ConfigSMSEnabled, Value: "true", Category: "sms"},
		{ID: models.ConfigSMSProvider, Key: models.ConfigSMSProvider, Value: provider, Category: "sms"},
		{ID: models.ConfigSMSAccessKey, Key: models.ConfigSMSAccessKey, Value: encryptedSystemConfigAPITestValue(t, "sms-access-key"), Category: "sms", Encrypted: true},
		{ID: models.ConfigSMSSecretKey, Key: models.ConfigSMSSecretKey, Value: encryptedSystemConfigAPITestValue(t, "sms-secret-key"), Category: "sms", Encrypted: true},
		{ID: models.ConfigSMSSignName, Key: models.ConfigSMSSignName, Value: "HexLM", Category: "sms"},
		{ID: models.ConfigSMSTemplateID, Key: models.ConfigSMSTemplateID, Value: "SMS_123456789", Category: "sms"},
		{ID: models.ConfigSMSAppID, Key: models.ConfigSMSAppID, Value: "1400000000", Category: "sms"},
		{ID: models.ConfigSMSRegion, Key: models.ConfigSMSRegion, Value: "ap-guangzhou", Category: "sms"},
		{ID: models.ConfigSMSEndpoint, Key: models.ConfigSMSEndpoint, Value: "", Category: "sms"},
		{ID: models.ConfigSMSTemplateVar, Key: models.ConfigSMSTemplateVar, Value: "#code#", Category: "sms"},
	}
	for _, cfg := range configs {
		require.NoError(t, db.Where("key = ?", cfg.Key).Assign(cfg).FirstOrCreate(&cfg).Error)
	}
}

func TestGetSystemConfigsMasksStoredCredentialCiphertext(t *testing.T) {
	db := setupSystemConfigTestEnv(t)
	stored := encryptedSystemConfigAPITestValue(t, "smtp-password")
	require.NoError(t, db.Create(&models.SystemConfig{
		ID:        "cfg-email-password",
		Key:       models.ConfigEmailPassword,
		Value:     stored,
		Category:  "email",
		Encrypted: true,
	}).Error)

	resp := invokeJSONHandler(t, GetSystemConfigs, http.MethodGet, "/system/config?category=email", nil, nil)
	require.Equal(t, http.StatusOK, resp.Code)
	require.NotContains(t, resp.Body.String(), "smtp-password")
	require.NotContains(t, resp.Body.String(), stored)

	body := decodeJSONBody(t, resp)
	config := body[models.ConfigEmailPassword].(map[string]any)
	value := config["value"].(string)
	require.Equal(t, "****", value)
}

func TestGetSystemConfigsAlwaysMasksSensitiveCredentialKeys(t *testing.T) {
	db := setupSystemConfigTestEnv(t)
	require.NoError(t, db.Create([]models.SystemConfig{
		{ID: "cfg-short-password", Key: models.ConfigEmailPassword, Value: "abc", Category: "email", Encrypted: true},
		{ID: "cfg-unmarked-secret", Key: models.ConfigSMSSecretKey, Value: "unmarked-secret", Category: "sms", Encrypted: false},
	}).Error)

	emailResp := invokeJSONHandler(t, GetSystemConfigs, http.MethodGet, "/system/config?category=email", nil, nil)
	require.Equal(t, http.StatusOK, emailResp.Code)
	require.NotContains(t, emailResp.Body.String(), "abc")
	emailConfig := decodeJSONBody(t, emailResp)[models.ConfigEmailPassword].(map[string]any)
	require.Equal(t, "****", emailConfig["value"])

	smsResp := invokeJSONHandler(t, GetSystemConfigs, http.MethodGet, "/system/config?category=sms", nil, nil)
	require.Equal(t, http.StatusOK, smsResp.Code)
	require.NotContains(t, smsResp.Body.String(), "unmarked-secret")
	smsConfig := decodeJSONBody(t, smsResp)[models.ConfigSMSSecretKey].(map[string]any)
	require.Equal(t, "****", smsConfig["value"])
}

func TestSystemConfigTestSMSRejectsMalformedEncryptedCredential(t *testing.T) {
	db := setupSystemConfigTestEnv(t)
	seedSMSConfig(t, db, models.SMSProviderTencent)
	require.NoError(t, db.Model(&models.SystemConfig{}).Where("key = ?", models.ConfigSMSSecretKey).Update("value", "enc:v1:malformed").Error)
	oldSender := sendTencentSMSMessage
	sendTencentSMSMessage = func(config smsProviderConfig, phone, code string) (string, error) {
		t.Fatalf("malformed encrypted credentials must not reach the provider")
		return "", nil
	}
	t.Cleanup(func() { sendTencentSMSMessage = oldSender })

	resp := invokeJSONHandler(t, TestSMS, http.MethodPost, "/system/config/test-sms", map[string]any{
		"phone": "13800000000",
	}, nil)

	require.Equal(t, http.StatusBadRequest, resp.Code)
	body := decodeJSONBody(t, resp)
	require.Equal(t, "短信配置不完整", body["error"])
}

func encryptedSystemConfigAPITestValue(t *testing.T, plaintext string) string {
	t.Helper()

	ciphertext, err := kit.EncryptKey(plaintext)
	require.NoError(t, err)
	return "enc:v1:" + ciphertext
}

func TestSystemConfigTestSMSTencentAndJuheSendSuccessfully(t *testing.T) {
	tests := []struct {
		name     string
		provider string
		stub     func(t *testing.T, expectedPhone string)
	}{
		{
			name:     "tencent",
			provider: models.SMSProviderTencent,
			stub: func(t *testing.T, expectedPhone string) {
				t.Helper()
				oldSender := sendTencentSMSMessage
				sendTencentSMSMessage = func(config smsProviderConfig, phone, code string) (string, error) {
					assert.Equal(t, "sms-access-key", config.AccessKey)
					assert.Equal(t, "sms-secret-key", config.SecretKey)
					assert.Equal(t, "HexLM", config.SignName)
					assert.Equal(t, "SMS_123456789", config.TemplateID)
					assert.Equal(t, "1400000000", config.AppID)
					assert.Equal(t, "ap-guangzhou", config.Region)
					assert.Equal(t, expectedPhone, phone)
					assert.Equal(t, "123456", code)
					return "tencent-serial-no", nil
				}
				t.Cleanup(func() { sendTencentSMSMessage = oldSender })
			},
		},
		{
			name:     "juhe",
			provider: models.SMSProviderJuhe,
			stub: func(t *testing.T, expectedPhone string) {
				t.Helper()
				oldSender := sendJuheSMSMessage
				sendJuheSMSMessage = func(config smsProviderConfig, phone, code string) (string, error) {
					assert.Equal(t, "sms-access-key", config.AccessKey)
					assert.Equal(t, "SMS_123456789", config.TemplateID)
					assert.Equal(t, "#code#", config.TemplateVar)
					assert.Equal(t, expectedPhone, phone)
					assert.Equal(t, "123456", code)
					return "juhe-sid", nil
				}
				t.Cleanup(func() { sendJuheSMSMessage = oldSender })
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := setupSystemConfigTestEnv(t)
			seedSMSConfig(t, db, tt.provider)
			tt.stub(t, "13800000000")

			resp := invokeJSONHandler(t, TestSMS, http.MethodPost, "/system/config/test-sms", map[string]any{
				"phone": "13800000000",
			}, nil)

			require.Equal(t, http.StatusOK, resp.Code)
			body := decodeJSONBody(t, resp)
			assert.Equal(t, "测试短信已发送", body["message"])
		})
	}
}

func TestSystemConfigTestSMSTencentAndJuheFailures(t *testing.T) {
	tests := []struct {
		name     string
		provider string
		stub     func(t *testing.T)
	}{
		{
			name:     "tencent",
			provider: models.SMSProviderTencent,
			stub: func(t *testing.T) {
				oldSender := sendTencentSMSMessage
				sendTencentSMSMessage = func(config smsProviderConfig, phone, code string) (string, error) {
					return "", assert.AnError
				}
				t.Cleanup(func() { sendTencentSMSMessage = oldSender })
			},
		},
		{
			name:     "juhe",
			provider: models.SMSProviderJuhe,
			stub: func(t *testing.T) {
				oldSender := sendJuheSMSMessage
				sendJuheSMSMessage = func(config smsProviderConfig, phone, code string) (string, error) {
					return "", assert.AnError
				}
				t.Cleanup(func() { sendJuheSMSMessage = oldSender })
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := setupSystemConfigTestEnv(t)
			seedSMSConfig(t, db, tt.provider)
			tt.stub(t)

			resp := invokeJSONHandler(t, TestSMS, http.MethodPost, "/system/config/test-sms", map[string]any{
				"phone": "13800000000",
			}, nil)

			require.Equal(t, http.StatusInternalServerError, resp.Code)
			body := decodeJSONBody(t, resp)
			assert.Contains(t, body["error"], "发送失败: assert.AnError")
		})
	}
}

func TestSystemConfigTestSMSRejectsIncompleteConfig(t *testing.T) {
	db := setupSystemConfigTestEnv(t)
	seedSMSConfig(t, db, models.SMSProviderTencent)
	require.NoError(t, db.Where("key = ?", models.ConfigSMSAppID).Delete(&models.SystemConfig{}).Error)

	resp := invokeJSONHandler(t, TestSMS, http.MethodPost, "/system/config/test-sms", map[string]any{
		"phone": "13800000000",
	}, nil)

	require.Equal(t, http.StatusBadRequest, resp.Code)
	body := decodeJSONBody(t, resp)
	assert.Equal(t, "短信配置不完整", body["error"])
}

func TestTencentSMSHTTPAdapterParsesSuccessAndFailure(t *testing.T) {
	var action string
	var authorization string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		action = r.Header.Get("X-TC-Action")
		authorization = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"Response":{"RequestId":"req-1","SendStatusSet":[{"SerialNo":"serial-1","Code":"Ok","Message":"send success"}]}}`))
	}))
	defer server.Close()

	config := smsProviderConfig{
		Provider:   models.SMSProviderTencent,
		AccessKey:  "secret-id",
		SecretKey:  "secret-key",
		SignName:   "HexLM",
		TemplateID: "123456",
		AppID:      "1400000000",
		Endpoint:   server.URL,
	}
	oldClient := smsHTTPClient
	smsHTTPClient = server.Client()
	t.Cleanup(func() { smsHTTPClient = oldClient })

	messageID, err := sendTencentSMSMessageViaAPI(config, "13800000000", "123456")
	require.NoError(t, err)
	assert.Equal(t, "serial-1", messageID)
	assert.Equal(t, "SendSms", action)
	assert.Contains(t, authorization, "TC3-HMAC-SHA256")
	assert.Contains(t, authorization, "Credential=secret-id/")

	failServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"Response":{"RequestId":"req-2","SendStatusSet":[{"Code":"FailedOperation.SignatureIncorrect","Message":"bad sign"}]}}`))
	}))
	defer failServer.Close()
	config.Endpoint = failServer.URL
	smsHTTPClient = failServer.Client()

	messageID, err = sendTencentSMSMessageViaAPI(config, "13800000000", "123456")
	require.Error(t, err)
	assert.Empty(t, messageID)
	assert.Contains(t, err.Error(), "FailedOperation.SignatureIncorrect")
}

func TestJuheSMSHTTPAdapterParsesSuccessAndFailure(t *testing.T) {
	var formTemplateValue string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, r.ParseForm())
		formTemplateValue = r.FormValue("tpl_value")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"error_code":0,"reason":"success","result":{"sid":"juhe-sid","fee":1,"count":1}}`))
	}))
	defer server.Close()

	config := smsProviderConfig{
		Provider:    models.SMSProviderJuhe,
		AccessKey:   "juhe-key",
		TemplateID:  "12345",
		Endpoint:    server.URL,
		TemplateVar: "#code#",
	}
	oldClient := smsHTTPClient
	smsHTTPClient = server.Client()
	t.Cleanup(func() { smsHTTPClient = oldClient })

	messageID, err := sendJuheSMSMessageViaAPI(config, "13800000000", "123456")
	require.NoError(t, err)
	assert.Equal(t, "juhe-sid", messageID)
	assert.Equal(t, "#code#=123456", formTemplateValue)

	failServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"error_code":205401,"reason":"invalid template"}`))
	}))
	defer failServer.Close()
	config.Endpoint = failServer.URL
	smsHTTPClient = failServer.Client()

	messageID, err = sendJuheSMSMessageViaAPI(config, "13800000000", "123456")
	require.Error(t, err)
	assert.Empty(t, messageID)
	assert.Contains(t, err.Error(), "205401: invalid template")
}
