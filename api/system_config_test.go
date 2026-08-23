/******************************************************************************
 *  File: api/system_config_test.go
 *  Description: Unit tests for system_config module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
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
	"io"
	"net/http"
	"net/smtp"
	"strings"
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

const systemConfigTestSuperAdminID = "system-config-super-admin"

type systemConfigRoundTripperFunc func(*http.Request) (*http.Response, error)

func (fn systemConfigRoundTripperFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return fn(request)
}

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
	require.NoError(t, db.AutoMigrate(&models.SystemConfig{}, &models.OperationLog{}, &models.User{}))
	core.DB = db
	require.NoError(t, db.Create(&models.User{
		UserID:       systemConfigTestSuperAdminID,
		Username:     "system-config-root",
		PasswordHash: "test-password-hash",
		Role:         models.UserRoleSuperAdmin,
		Status:       models.AdminAccountStatusEnabled,
	}).Error)

	return db
}

func withSystemConfigTestUser(userID string) func(*gin.Context, *http.Request) {
	return func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", userID)
	}
}

func withSystemConfigTestCategory(userID, category string) func(*gin.Context, *http.Request) {
	return func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", userID)
		c.Params = gin.Params{{Key: "category", Value: category}}
	}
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

func TestUpdateSystemConfigsRejectsNormalAdminBeforePersistence(t *testing.T) {
	db := setupSystemConfigTestEnv(t)
	normalAdminID := "system-config-normal-admin"
	require.NoError(t, db.Create(&models.User{
		UserID:       normalAdminID,
		Username:     "system-config-operator",
		PasswordHash: "test-password-hash",
		Role:         models.UserRoleAdmin,
		Status:       models.AdminAccountStatusEnabled,
	}).Error)

	resp := invokeJSONHandler(t, UpdateSystemConfigs, http.MethodPut, "/system/configs/email", map[string]any{
		"configs": map[string]string{models.ConfigEmailSMTPHost: "smtp.example.com"},
	}, withSystemConfigTestCategory(normalAdminID, "email"))

	require.Equal(t, http.StatusForbidden, resp.Code)
	var configCount int64
	require.NoError(t, db.Model(&models.SystemConfig{}).Count(&configCount).Error)
	require.Zero(t, configCount)
	var auditCount int64
	require.NoError(t, db.Model(&models.OperationLog{}).Count(&auditCount).Error)
	require.Zero(t, auditCount)
}

func TestTestEmailRejectsNormalAdminBeforeSMTPDelivery(t *testing.T) {
	db := setupSystemConfigTestEnv(t)
	normalAdminID := "system-email-normal-admin"
	require.NoError(t, db.Create(&models.User{
		UserID:       normalAdminID,
		Username:     "system-email-operator",
		PasswordHash: "test-password-hash",
		Role:         models.UserRoleAdmin,
		Status:       models.AdminAccountStatusEnabled,
	}).Error)
	require.NoError(t, db.Create([]models.SystemConfig{
		{ID: "email-host", Key: models.ConfigEmailSMTPHost, Value: "smtp.example.com", Category: "email"},
		{ID: "email-port", Key: models.ConfigEmailSMTPPort, Value: "587", Category: "email"},
		{ID: "email-user", Key: models.ConfigEmailUsername, Value: "sender@example.com", Category: "email"},
		{ID: "email-password", Key: models.ConfigEmailPassword, Value: encryptedSystemConfigAPITestValue(t, "smtp-password"), Category: "email", Encrypted: true},
	}).Error)

	called := false
	oldSendMail := smtpSendMail
	smtpSendMail = func(string, smtp.Auth, string, []string, []byte) error {
		called = true
		return nil
	}
	t.Cleanup(func() { smtpSendMail = oldSendMail })

	resp := invokeJSONHandler(t, TestEmail, http.MethodPost, "/system/config/test-email", map[string]any{
		"to": "recipient@example.com",
	}, withSystemConfigTestUser(normalAdminID))

	require.Equal(t, http.StatusForbidden, resp.Code)
	require.False(t, called, "normal admin must be rejected before SMTP delivery")
	var auditCount int64
	require.NoError(t, db.Model(&models.OperationLog{}).Count(&auditCount).Error)
	require.Zero(t, auditCount)
}

func TestTestEmailAllowsSuperAdminAndRecordsSuccessfulDelivery(t *testing.T) {
	db := setupSystemConfigTestEnv(t)
	require.NoError(t, db.Create([]models.SystemConfig{
		{ID: "email-host", Key: models.ConfigEmailSMTPHost, Value: "smtp.example.com", Category: "email"},
		{ID: "email-port", Key: models.ConfigEmailSMTPPort, Value: "587", Category: "email"},
		{ID: "email-user", Key: models.ConfigEmailUsername, Value: "sender@example.com", Category: "email"},
		{ID: "email-password", Key: models.ConfigEmailPassword, Value: encryptedSystemConfigAPITestValue(t, "smtp-password"), Category: "email", Encrypted: true},
	}).Error)

	called := false
	oldSendMail := smtpSendMail
	smtpSendMail = func(string, smtp.Auth, string, []string, []byte) error {
		called = true
		return nil
	}
	t.Cleanup(func() { smtpSendMail = oldSendMail })

	resp := invokeJSONHandler(t, TestEmail, http.MethodPost, "/system/config/test-email", map[string]any{
		"to": "recipient@example.com",
	}, withSystemConfigTestUser(systemConfigTestSuperAdminID))

	require.Equal(t, http.StatusOK, resp.Code)
	require.True(t, called)
	var auditCount int64
	require.NoError(t, db.Model(&models.OperationLog{}).Where("module = ? AND action = ? AND success = ?", "system_config", "test_email", true).Count(&auditCount).Error)
	require.Equal(t, int64(1), auditCount)
}

func TestTestSMSRejectsNormalAdminBeforeProviderDelivery(t *testing.T) {
	db := setupSystemConfigTestEnv(t)
	normalAdminID := "system-sms-normal-admin"
	require.NoError(t, db.Create(&models.User{
		UserID:       normalAdminID,
		Username:     "system-sms-operator",
		PasswordHash: "test-password-hash",
		Role:         models.UserRoleAdmin,
		Status:       models.AdminAccountStatusEnabled,
	}).Error)
	seedSMSConfig(t, db, models.SMSProviderTencent)

	called := false
	oldSender := sendTencentSMSMessage
	sendTencentSMSMessage = func(smsProviderConfig, string, string) (string, error) {
		called = true
		return "message-id", nil
	}
	t.Cleanup(func() { sendTencentSMSMessage = oldSender })

	resp := invokeJSONHandler(t, TestSMS, http.MethodPost, "/system/config/test-sms", map[string]any{
		"phone": "13800000000",
	}, withSystemConfigTestUser(normalAdminID))

	require.Equal(t, http.StatusForbidden, resp.Code)
	require.False(t, called, "normal admin must be rejected before SMS delivery")
	var auditCount int64
	require.NoError(t, db.Model(&models.OperationLog{}).Count(&auditCount).Error)
	require.Zero(t, auditCount)
}

func TestSystemConfigDeliveryAdaptersRejectUnsafeTargetsBeforeOutboundRequest(t *testing.T) {
	tests := []struct {
		name string
		send func(smsProviderConfig) error
	}{
		{
			name: "tencent",
			send: func(config smsProviderConfig) error {
				_, err := sendTencentSMSMessageViaAPI(config, "13800000000", "123456")
				return err
			},
		},
		{
			name: "juhe",
			send: func(config smsProviderConfig) error {
				_, err := sendJuheSMSMessageViaAPI(config, "13800000000", "123456")
				return err
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			outboundCalled := false
			oldClient := smsHTTPClient
			smsHTTPClient = &http.Client{Transport: systemConfigRoundTripperFunc(func(*http.Request) (*http.Response, error) {
				outboundCalled = true
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     make(http.Header),
					Body:       io.NopCloser(strings.NewReader(`{"error_code":0,"reason":"success","result":{"sid":"message-id"},"Response":{"RequestId":"message-id","SendStatusSet":[{"Code":"Ok"}]}}`)),
				}, nil
			})}
			t.Cleanup(func() { smsHTTPClient = oldClient })

			err := tt.send(smsProviderConfig{
				Provider:   tt.name,
				AccessKey:  "sms-access-key",
				SecretKey:  "sms-secret-key",
				SignName:   "HexLM",
				TemplateID: "template-id",
				AppID:      "app-id",
				Endpoint:   "http://127.0.0.1:8080/sms",
			})

			require.Error(t, err)
			require.False(t, outboundCalled, "unsafe target must not receive SMS credentials")
		})
	}
}

func TestSendEmailMessageRejectsUnsafeHostBeforeSMTPAuthentication(t *testing.T) {
	db := setupSystemConfigTestEnv(t)
	require.NoError(t, db.Create([]models.SystemConfig{
		{ID: "email-host", Key: models.ConfigEmailSMTPHost, Value: "127.0.0.1", Category: "email"},
		{ID: "email-port", Key: models.ConfigEmailSMTPPort, Value: "2525", Category: "email"},
		{ID: "email-user", Key: models.ConfigEmailUsername, Value: "sender@example.com", Category: "email"},
		{ID: "email-password", Key: models.ConfigEmailPassword, Value: encryptedSystemConfigAPITestValue(t, "smtp-password"), Category: "email", Encrypted: true},
	}).Error)

	called := false
	oldSendMail := smtpSendMail
	smtpSendMail = func(string, smtp.Auth, string, []string, []byte) error {
		called = true
		return nil
	}
	t.Cleanup(func() { smtpSendMail = oldSendMail })

	err := sendEmailMessage("recipient@example.com", "subject", "body")
	require.Error(t, err)
	require.False(t, called, "unsafe SMTP host must not receive authentication")
}

func TestSendEmailMessageNormalizesBracketedIPv6SMTPHost(t *testing.T) {
	db := setupSystemConfigTestEnv(t)
	require.NoError(t, db.Create([]models.SystemConfig{
		{ID: "email-host", Key: models.ConfigEmailSMTPHost, Value: "[2001:4860:4860::8888]", Category: "email"},
		{ID: "email-port", Key: models.ConfigEmailSMTPPort, Value: "587", Category: "email"},
		{ID: "email-user", Key: models.ConfigEmailUsername, Value: "sender@example.com", Category: "email"},
		{ID: "email-password", Key: models.ConfigEmailPassword, Value: encryptedSystemConfigAPITestValue(t, "smtp-password"), Category: "email", Encrypted: true},
	}).Error)

	var deliveredAddr string
	var deliveredAuth smtp.Auth
	oldSendMail := smtpSendMail
	smtpSendMail = func(addr string, auth smtp.Auth, _ string, _ []string, _ []byte) error {
		deliveredAddr = addr
		deliveredAuth = auth
		return nil
	}
	t.Cleanup(func() { smtpSendMail = oldSendMail })

	err := sendEmailMessage("recipient@example.com", "subject", "body")
	require.NoError(t, err)
	require.Equal(t, "[2001:4860:4860::8888]:587", deliveredAddr)
	require.NotNil(t, deliveredAuth)
	_, _, err = deliveredAuth.Start(&smtp.ServerInfo{Name: "2001:4860:4860::8888", TLS: true})
	require.NoError(t, err)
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
	}, withSystemConfigTestUser(systemConfigTestSuperAdminID))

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
			}, withSystemConfigTestUser(systemConfigTestSuperAdminID))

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
			}, withSystemConfigTestUser(systemConfigTestSuperAdminID))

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
	}, withSystemConfigTestUser(systemConfigTestSuperAdminID))

	require.Equal(t, http.StatusBadRequest, resp.Code)
	body := decodeJSONBody(t, resp)
	assert.Equal(t, "短信配置不完整", body["error"])
}

func TestTencentSMSHTTPAdapterParsesSuccessAndFailure(t *testing.T) {
	var action string
	var authorization string
	oldClient := smsHTTPClient
	smsHTTPClient = &http.Client{Transport: systemConfigRoundTripperFunc(func(request *http.Request) (*http.Response, error) {
		action = request.Header.Get("X-TC-Action")
		authorization = request.Header.Get("Authorization")
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"Response":{"RequestId":"req-1","SendStatusSet":[{"SerialNo":"serial-1","Code":"Ok","Message":"send success"}]}}`)),
		}, nil
	})}
	t.Cleanup(func() { smsHTTPClient = oldClient })
	config := smsProviderConfig{
		Provider:   models.SMSProviderTencent,
		AccessKey:  "secret-id",
		SecretKey:  "secret-key",
		SignName:   "HexLM",
		TemplateID: "123456",
		AppID:      "1400000000",
		Endpoint:   "https://api.example.test/tencent",
	}

	messageID, err := sendTencentSMSMessageViaAPI(config, "13800000000", "123456")
	require.NoError(t, err)
	assert.Equal(t, "serial-1", messageID)
	assert.Equal(t, "SendSms", action)
	assert.Contains(t, authorization, "TC3-HMAC-SHA256")
	assert.Contains(t, authorization, "Credential=secret-id/")

	smsHTTPClient = &http.Client{Transport: systemConfigRoundTripperFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"Response":{"RequestId":"req-2","SendStatusSet":[{"Code":"FailedOperation.SignatureIncorrect","Message":"bad sign"}]}}`)),
		}, nil
	})}

	messageID, err = sendTencentSMSMessageViaAPI(config, "13800000000", "123456")
	require.Error(t, err)
	assert.Empty(t, messageID)
	assert.Contains(t, err.Error(), "FailedOperation.SignatureIncorrect")
}

func TestJuheSMSHTTPAdapterParsesSuccessAndFailure(t *testing.T) {
	var formTemplateValue string
	oldClient := smsHTTPClient
	smsHTTPClient = &http.Client{Transport: systemConfigRoundTripperFunc(func(request *http.Request) (*http.Response, error) {
		require.NoError(t, request.ParseForm())
		formTemplateValue = request.FormValue("tpl_value")
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"error_code":0,"reason":"success","result":{"sid":"juhe-sid","fee":1,"count":1}}`)),
		}, nil
	})}
	t.Cleanup(func() { smsHTTPClient = oldClient })
	config := smsProviderConfig{
		Provider:    models.SMSProviderJuhe,
		AccessKey:   "juhe-key",
		TemplateID:  "12345",
		Endpoint:    "https://api.example.test/juhe",
		TemplateVar: "#code#",
	}

	messageID, err := sendJuheSMSMessageViaAPI(config, "13800000000", "123456")
	require.NoError(t, err)
	assert.Equal(t, "juhe-sid", messageID)
	assert.Equal(t, "#code#=123456", formTemplateValue)

	smsHTTPClient = &http.Client{Transport: systemConfigRoundTripperFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"error_code":205401,"reason":"invalid template"}`)),
		}, nil
	})}

	messageID, err = sendJuheSMSMessageViaAPI(config, "13800000000", "123456")
	require.Error(t, err)
	assert.Empty(t, messageID)
	assert.Contains(t, err.Error(), "205401: invalid template")
}
