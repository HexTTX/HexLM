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
	configs := map[string]string{
		models.ConfigEmailSMTPHost: "127.0.0.1", models.ConfigEmailSMTPPort: "2525",
		models.ConfigEmailUsername: "sender@example.com", models.ConfigEmailPassword: "smtp-password",
	}

	called := false
	oldSendMail := smtpSendMail
	smtpSendMail = func(string, smtp.Auth, string, []string, []byte) error {
		called = true
		return nil
	}
	t.Cleanup(func() { smtpSendMail = oldSendMail })

	err := sendEmailMessage(configs, "recipient@example.com", "subject", "body")
	require.Error(t, err)
	require.False(t, called, "unsafe SMTP host must not receive authentication")
}

func TestSendEmailMessageNormalizesBracketedIPv6SMTPHost(t *testing.T) {
	configs := map[string]string{
		models.ConfigEmailSMTPHost: "[2001:4860:4860::8888]", models.ConfigEmailSMTPPort: "587",
		models.ConfigEmailUsername: "sender@example.com", models.ConfigEmailPassword: "smtp-password",
	}

	var deliveredAddr string
	var deliveredAuth smtp.Auth
	oldSendMail := smtpSendMail
	smtpSendMail = func(addr string, auth smtp.Auth, _ string, _ []string, _ []byte) error {
		deliveredAddr = addr
		deliveredAuth = auth
		return nil
	}
	t.Cleanup(func() { smtpSendMail = oldSendMail })

	err := sendEmailMessage(configs, "recipient@example.com", "subject", "body")
	require.NoError(t, err)
	require.Equal(t, "[2001:4860:4860::8888]:587", deliveredAddr)
	require.NotNil(t, deliveredAuth)
	_, _, err = deliveredAuth.Start(&smtp.ServerInfo{Name: "2001:4860:4860::8888", TLS: true})
	require.NoError(t, err)
}

func encryptedSystemConfigAPITestValue(t *testing.T, plaintext string) string {
	t.Helper()

	ciphertext, err := kit.EncryptKey(plaintext)
	require.NoError(t, err)
	return "enc:v1:" + ciphertext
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
