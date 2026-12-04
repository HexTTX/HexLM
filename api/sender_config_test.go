package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/smtp"
	"strings"
	"testing"

	"hexlm/database/models"
	"hexlm/internal/delivery"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

const senderTestOwner = "sender-owner"

func setupSenderConfigTest(t *testing.T) *gorm.DB {
	t.Helper()
	db := setupCreateAppSecurityTest(t)
	require.NoError(t, db.AutoMigrate(&models.SenderConfig{}))
	return db
}

func invokeSenderHandler(t *testing.T, handler gin.HandlerFunc, method, ownerID, id, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, "/api/v1/system/sender-configs/"+id, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = req
	c.Set("user_id", ownerID)
	c.Params = gin.Params{{Key: "id", Value: id}}
	handler(c)
	return recorder
}

func decodeSenderView(t *testing.T, recorder *httptest.ResponseRecorder) services.SenderConfigView {
	t.Helper()
	var view services.SenderConfigView
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &view))
	return view
}

func listSenderConfigs(t *testing.T, ownerID string) []services.SenderConfigView {
	t.Helper()
	recorder := invokeSenderHandler(t, GetSenderConfigs, http.MethodGet, ownerID, "", "")
	require.Equal(t, http.StatusOK, recorder.Code)
	var body struct {
		Items []services.SenderConfigView `json:"items"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &body))
	return body.Items
}

const smtpSenderBody = `{"channel":"email","provider":"smtp","name":"主邮箱","sender_name":"HexLM","endpoint":"smtp.example.com","port":"587","account":"noreply@example.com","secret":"smtp-password","enabled":true}`

func TestSenderConfigsCreateEditAndNeverReturnSecrets(t *testing.T) {
	db := setupSenderConfigTest(t)

	created := invokeSenderHandler(t, CreateSenderConfig, http.MethodPost, senderTestOwner, "", smtpSenderBody)
	require.Equal(t, http.StatusOK, created.Code, created.Body.String())
	require.NotContains(t, created.Body.String(), "smtp-password")
	view := decodeSenderView(t, created)
	require.True(t, view.SecretSet)
	require.True(t, view.Enabled)

	var row models.SenderConfig
	require.NoError(t, db.First(&row, "id = ?", view.ID).Error)
	require.NotEqual(t, "smtp-password", row.Secret)
	plain, err := kit.DecryptBoundKey(row.Secret, "sender_config", row.ID, "secret")
	require.NoError(t, err)
	require.Equal(t, "smtp-password", plain)

	// Leaving the secret out keeps the stored one.
	updated := invokeSenderHandler(t, UpdateSenderConfig, http.MethodPut, senderTestOwner, view.ID,
		`{"channel":"email","provider":"smtp","name":"主邮箱","endpoint":"smtp.example.com","port":"465","account":"noreply@example.com","enabled":false}`)
	require.Equal(t, http.StatusOK, updated.Code, updated.Body.String())
	require.False(t, decodeSenderView(t, updated).Enabled)
	require.NoError(t, db.First(&row, "id = ?", view.ID).Error)
	require.Equal(t, "465", row.Port)
	plain, err = kit.DecryptBoundKey(row.Secret, "sender_config", row.ID, "secret")
	require.NoError(t, err)
	require.Equal(t, "smtp-password", plain)

	// Channel and provider are fixed once created.
	changed := invokeSenderHandler(t, UpdateSenderConfig, http.MethodPut, senderTestOwner, view.ID,
		`{"channel":"sms","provider":"aliyun","name":"x","enabled":false}`)
	require.Equal(t, http.StatusBadRequest, changed.Code)

	var audits int64
	require.NoError(t, db.Model(&models.OperationLog{}).Where("module = ?", "sender_config").Count(&audits).Error)
	require.Equal(t, int64(2), audits)
}

func TestSenderConfigsKeepOneEnabledPerChannel(t *testing.T) {
	setupSenderConfigTest(t)

	first := decodeSenderView(t, invokeSenderHandler(t, CreateSenderConfig, http.MethodPost, senderTestOwner, "", smtpSenderBody))
	second := decodeSenderView(t, invokeSenderHandler(t, CreateSenderConfig, http.MethodPost, senderTestOwner, "",
		strings.Replace(smtpSenderBody, "主邮箱", "备用邮箱", 1)))
	sms := invokeSenderHandler(t, CreateSenderConfig, http.MethodPost, senderTestOwner, "",
		`{"channel":"sms","provider":"juhe","name":"聚合短信","access_key":"juhe-key","template_id":"123","enabled":true}`)
	require.Equal(t, http.StatusOK, sms.Code, sms.Body.String())

	enabled := map[string]bool{}
	for _, item := range listSenderConfigs(t, senderTestOwner) {
		enabled[item.ID] = item.Enabled
	}
	// Enabling the second email service switched the first off; SMS is a separate channel.
	require.False(t, enabled[first.ID])
	require.True(t, enabled[second.ID])
	require.True(t, enabled[decodeSenderView(t, sms).ID])
	require.Equal(t, "****-key", decodeSenderView(t, sms).AccessKey)
}

func TestSenderConfigsRejectIncompleteOrUnsafeInput(t *testing.T) {
	setupSenderConfigTest(t)

	cases := map[string]string{
		"missing secret":   strings.Replace(smtpSenderBody, `"secret":"smtp-password",`, "", 1),
		"bad account":      strings.Replace(smtpSenderBody, "noreply@example.com", "not-an-address", 1),
		"loopback host":    strings.Replace(smtpSenderBody, "smtp.example.com", "127.0.0.1", 1),
		"unknown provider": `{"channel":"sms","provider":"nope","name":"x","enabled":false}`,
		"tencent app id":   `{"channel":"sms","provider":"tencent","name":"x","access_key":"a","secret":"b","sender_name":"s","template_id":"t","enabled":false}`,
		"unknown field":    `{"channel":"email","provider":"smtp","name":"x","enabled":false,"extra":1}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			recorder := invokeSenderHandler(t, CreateSenderConfig, http.MethodPost, senderTestOwner, "", body)
			require.Equal(t, http.StatusBadRequest, recorder.Code, recorder.Body.String())
		})
	}
	require.Empty(t, listSenderConfigs(t, senderTestOwner))
}

func TestSenderConfigsAreScopedToTheOwner(t *testing.T) {
	db := setupSenderConfigTest(t)
	mine := seedOwnerSMTPSender(t, db, senderTestOwner)

	require.Empty(t, listSenderConfigs(t, "someone-else"))
	for _, recorder := range []*httptest.ResponseRecorder{
		invokeSenderHandler(t, GetSenderConfig, http.MethodGet, "someone-else", mine.ID, ""),
		invokeSenderHandler(t, UpdateSenderConfig, http.MethodPut, "someone-else", mine.ID, smtpSenderBody),
		invokeSenderHandler(t, DeleteSenderConfig, http.MethodDelete, "someone-else", mine.ID, ""),
		invokeSenderHandler(t, TestSenderConfig, http.MethodPost, "someone-else", mine.ID, `{"target":"a@example.com"}`),
	} {
		require.Equal(t, http.StatusNotFound, recorder.Code)
	}

	deleted := invokeSenderHandler(t, DeleteSenderConfig, http.MethodDelete, senderTestOwner, mine.ID, "")
	require.Equal(t, http.StatusOK, deleted.Code)
	require.Empty(t, listSenderConfigs(t, senderTestOwner))
}

func TestTestSenderConfigSendsThroughThatService(t *testing.T) {
	db := setupSenderConfigTest(t)
	email := seedOwnerSMTPSender(t, db, senderTestOwner)
	// A disabled service can still be tested before it is switched on.
	require.NoError(t, db.Model(&models.SenderConfig{}).Where("id = ?", email.ID).Update("enabled", false).Error)

	var mailTo []string
	oldSendMail := messageSender.SMTP
	messageSender.SMTP = func(_ string, _ smtp.Auth, _ string, to []string, _ []byte) error {
		mailTo = to
		return nil
	}
	t.Cleanup(func() { messageSender.SMTP = oldSendMail })

	sent := invokeSenderHandler(t, TestSenderConfig, http.MethodPost, senderTestOwner, email.ID, `{"target":"me@example.com"}`)
	require.Equal(t, http.StatusOK, sent.Code, sent.Body.String())
	require.Equal(t, []string{"me@example.com"}, mailTo)
	badTarget := invokeSenderHandler(t, TestSenderConfig, http.MethodPost, senderTestOwner, email.ID, `{"target":"nope"}`)
	require.Equal(t, http.StatusBadRequest, badTarget.Code)

	for _, provider := range []string{models.SMSProviderTencent, models.SMSProviderJuhe} {
		t.Run(provider, func(t *testing.T) {
			sms := seedOwnerSMSSender(t, db, senderTestOwner, provider)
			stub := func(config delivery.SMSConfig, phone, code string) (string, error) {
				assert.Equal(t, "sms-access-key", config.AccessKey)
				assert.Equal(t, "SMS_123456789", config.TemplateID)
				assert.Equal(t, "13800000000", phone)
				assert.Equal(t, senderTestCode, code)
				return "message-id", nil
			}
			oldTencent, oldJuhe := messageSender.Tencent, messageSender.Juhe
			messageSender.Tencent, messageSender.Juhe = stub, stub
			t.Cleanup(func() { messageSender.Tencent, messageSender.Juhe = oldTencent, oldJuhe })

			recorder := invokeSenderHandler(t, TestSenderConfig, http.MethodPost, senderTestOwner, sms.ID, `{"target":"13800000000"}`)
			require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())

			failing := func(delivery.SMSConfig, string, string) (string, error) { return "", assert.AnError }
			messageSender.Tencent, messageSender.Juhe = failing, failing
			recorder = invokeSenderHandler(t, TestSenderConfig, http.MethodPost, senderTestOwner, sms.ID, `{"target":"13800000000"}`)
			require.Equal(t, http.StatusBadGateway, recorder.Code)
			require.Contains(t, decodeJSONBody(t, recorder)["error"], "发送失败")
		})
	}
}

func TestTestSenderConfigRejectsMalformedStoredSecret(t *testing.T) {
	db := setupSenderConfigTest(t)
	sms := seedOwnerSMSSender(t, db, senderTestOwner, models.SMSProviderTencent)
	require.NoError(t, db.Model(&models.SenderConfig{}).Where("id = ?", sms.ID).Update("secret", "malformed").Error)
	oldSender := messageSender.Tencent
	messageSender.Tencent = func(delivery.SMSConfig, string, string) (string, error) {
		t.Fatalf("malformed credentials must not reach the provider")
		return "", nil
	}
	t.Cleanup(func() { messageSender.Tencent = oldSender })

	recorder := invokeSenderHandler(t, TestSenderConfig, http.MethodPost, senderTestOwner, sms.ID, `{"target":"13800000000"}`)
	require.Equal(t, http.StatusInternalServerError, recorder.Code)
}
