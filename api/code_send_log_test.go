package api

import (
	"net/http"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/stretchr/testify/require"
)

// TestCodeSendLogsShowTheOwnersRequests checks the send log lists only the current owner's code
// requests, newest first with the line and service names, filters them, finds a contact only by
// its complete value, and counts the last 30 days.
func TestCodeSendLogsShowTheOwnersRequests(t *testing.T) {
	db := setupEndUserAPITest(t)
	require.NoError(t, db.AutoMigrate(&models.CodeSendLog{}, &models.SenderConfig{}))
	require.NoError(t, db.Create(&models.SenderConfig{ID: "sms-1", UserID: endUserTestOwner, Channel: models.SenderChannelSMS, Provider: models.SMSProviderAliyun, Name: "主短信"}).Error)
	phone, err := kit.ContactDigest(kit.ContactPhone, "13800138000")
	require.NoError(t, err)
	email, err := kit.ContactDigest(kit.ContactEmail, "amy@example.com")
	require.NoError(t, err)
	now := time.Now()
	smsID := "sms-1"
	require.NoError(t, db.Create(&[]models.CodeSendLog{
		{LogID: "sent", TenantAccountID: endUserTestOwner, AppID: "end-user-line", Purpose: models.VerifyPurposeSignup, Channel: models.SenderChannelSMS,
			Result: models.CodeSendSent, ContactMasked: "138****8000", ContactDigest: phone, CreatedAt: now.Add(-time.Minute), SenderConfigID: &smsID},
		{LogID: "failed", TenantAccountID: endUserTestOwner, AppID: "end-user-line", Purpose: models.VerifyPurposeSignup, Channel: models.SenderChannelEmail,
			Result: models.CodeSendFailed, ContactMasked: "a***@example.com", ContactDigest: email, CreatedAt: now.Add(-2 * time.Minute), Reason: "535 auth failed"},
		{LogID: "skipped", TenantAccountID: endUserTestOwner, AppID: "end-user-line", Purpose: models.VerifyPurposeRecover, Channel: models.SenderChannelEmail,
			Result: models.CodeSendSkipped, ContactMasked: "a***@example.com", ContactDigest: email, CreatedAt: now.Add(-3 * time.Minute)},
		{LogID: "someone-else", TenantAccountID: "other-owner", AppID: "other-line", Purpose: models.VerifyPurposeSignup, Channel: models.SenderChannelSMS,
			Result: models.CodeSendSent, ContactMasked: "138****8000", ContactDigest: phone, CreatedAt: now},
	}).Error)

	ids := func(path string) []string {
		t.Helper()
		response := callEndUserAPI(t, GetCodeSendLogs, http.MethodGet, path, "", endUserTestOwner, nil)
		require.Equal(t, http.StatusOK, response.Code, response.Body.String())
		var out []string
		for _, item := range decodeJSONBody(t, response)["items"].([]any) {
			out = append(out, item.(map[string]any)["log_id"].(string))
		}
		return out
	}
	require.Equal(t, []string{"sent", "failed", "skipped"}, ids("/system/code-logs"))
	require.Equal(t, []string{"failed"}, ids("/system/code-logs?result=failed"))
	require.Equal(t, []string{"skipped"}, ids("/system/code-logs?purpose=recover&channel=email"))
	require.Equal(t, []string{"sent"}, ids("/system/code-logs?contact=%2B86%20138%200013%208000"), "the country code and spaces do not matter")
	require.Empty(t, ids("/system/code-logs?app_id=other-line"), "another owner's line shows nothing")

	first := decodeJSONBody(t, callEndUserAPI(t, GetCodeSendLogs, http.MethodGet, "/system/code-logs", "", endUserTestOwner, nil))["items"].([]any)[0].(map[string]any)
	require.Equal(t, "主短信", first["sender_name"])
	require.NotEmpty(t, first["app_name"])
	require.Equal(t, "138****8000", first["contact_masked"])

	for _, path := range []string{"/system/code-logs?contact=12345", "/system/code-logs?result=queued", "/system/code-logs?purpose=login"} {
		response := callEndUserAPI(t, GetCodeSendLogs, http.MethodGet, path, "", endUserTestOwner, nil)
		require.Equal(t, http.StatusBadRequest, response.Code, path)
	}

	stats := callEndUserAPI(t, GetCodeSendLogStats, http.MethodGet, "/system/code-logs/stats", "", endUserTestOwner, nil)
	require.Equal(t, http.StatusOK, stats.Code, stats.Body.String())
	require.Equal(t, map[string]any{"sms": float64(1), "email": float64(0), "failed": float64(1)}, decodeJSONBody(t, stats))
}
