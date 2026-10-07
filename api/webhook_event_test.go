package api

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestTheOwnerKeepsTheEventEndpointsOfHisLines(t *testing.T) {
	db, _ := setupOrderAPITest(t)
	require.NoError(t, db.AutoMigrate(&models.WebhookConfig{}, &models.WebhookDelivery{}, &models.LevelPolicy{}, &models.LevelCredit{}, &models.LevelTrial{}, &models.LevelLedger{}, &models.ActiveDay{}, &models.InviteReward{}, &models.Appeal{}, &models.Version{}))
	line := gin.Params{{Key: "appId", Value: "line-refund"}}

	recorder := callRefundHandler(t, SaveWebhookConfig, http.MethodPut, "/api/v1/system/webhooks/line-refund", merchantTestOwner, line,
		`{"endpoint_url":"http://hooks.example.com/a","events":["PurchaseFulfilled"]}`)
	require.Equal(t, http.StatusBadRequest, recorder.Code)
	require.Contains(t, recorder.Body.String(), "只收 https")
	recorder = callRefundHandler(t, SaveWebhookConfig, http.MethodPut, "/api/v1/system/webhooks/line-refund", "someone-else", line,
		`{"endpoint_url":"https://hooks.example.com/a","events":["PurchaseFulfilled"]}`)
	require.Equal(t, http.StatusForbidden, recorder.Code, "another owner's line")

	recorder = callRefundHandler(t, SaveWebhookConfig, http.MethodPut, "/api/v1/system/webhooks/line-refund", merchantTestOwner, line,
		`{"endpoint_url":"https://hooks.example.com/a","events":["PurchaseFulfilled","SessionOpened"]}`)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	var saved struct {
		Config        services.WebhookConfigView `json:"config"`
		SigningSecret string                     `json:"signing_secret"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &saved))
	require.Len(t, saved.SigningSecret, 64, "the secret shows once, when the endpoint is made")
	require.Equal(t, []string{models.EventSessionOpened, models.EventPurchaseFulfilled}, saved.Config.Events)
	recorder = callRefundHandler(t, SaveWebhookConfig, http.MethodPut, "/api/v1/system/webhooks/line-refund", merchantTestOwner, line,
		`{"endpoint_url":"https://hooks.example.com/b","events":["SessionOpened"],"enabled":false}`)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.NotContains(t, recorder.Body.String(), "signing_secret")

	recorder = callRefundHandler(t, GetWebhookLines, http.MethodGet, "/api/v1/system/webhooks", merchantTestOwner, nil, "")
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Contains(t, recorder.Body.String(), `"endpoint_url":"https://hooks.example.com/b"`)
	require.Contains(t, recorder.Body.String(), `"enabled":false`)
	require.NotContains(t, recorder.Body.String(), saved.SigningSecret)

	recorder = callRefundHandler(t, RotateWebhookSecret, http.MethodPost, "/api/v1/system/webhooks/line-refund/secret", merchantTestOwner, line, "")
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.NotContains(t, recorder.Body.String(), saved.SigningSecret)

	// A dead event of the line can be read and put back; another owner reads none of it.
	now := time.Now()
	var endpoint models.WebhookConfig
	require.NoError(t, db.Where("app_id = ?", "line-refund").Take(&endpoint).Error)
	require.NoError(t, db.Create(&models.WebhookDelivery{
		EventID: "evt_dead", AppID: "line-refund", ConfigID: endpoint.ConfigID, EventType: models.EventSessionOpened,
		Payload: `{"EndUserID":"u-1","DeviceID":"d-1","SchemaVer":"1"}`, Attempts: 8, Status: models.WebhookDeliveryDead,
		LastAttemptAt: &now, LastResult: "对方回了 500", CreatedAt: now,
	}).Error)
	recorder = callRefundHandler(t, GetWebhookDeliveries, http.MethodGet, "/api/v1/system/webhook-deliveries?status=Dead", merchantTestOwner, nil, "")
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Contains(t, recorder.Body.String(), `"event_id":"evt_dead"`)
	require.NotContains(t, recorder.Body.String(), "EndUserID", "the list carries no payload")
	recorder = callRefundHandler(t, GetWebhookDeliveries, http.MethodGet, "/api/v1/system/webhook-deliveries?app_id=line-refund", "someone-else", nil, "")
	require.Equal(t, http.StatusForbidden, recorder.Code)
	event := gin.Params{{Key: "eventId", Value: "evt_dead"}}
	recorder = callRefundHandler(t, GetWebhookDelivery, http.MethodGet, "/api/v1/system/webhook-deliveries/evt_dead", merchantTestOwner, event, "")
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Contains(t, recorder.Body.String(), "EndUserID")
	recorder = callRefundHandler(t, RedeliverWebhookEvent, http.MethodPost, "/api/v1/system/webhook-deliveries/evt_dead/redeliver", "someone-else", event, "")
	require.Equal(t, http.StatusNotFound, recorder.Code)
	recorder = callRefundHandler(t, RedeliverWebhookEvent, http.MethodPost, "/api/v1/system/webhook-deliveries/evt_dead/redeliver", merchantTestOwner, event, "")
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Contains(t, recorder.Body.String(), `"status":"Pending"`)
	recorder = callRefundHandler(t, RedeliverWebhookEvent, http.MethodPost, "/api/v1/system/webhook-deliveries/evt_dead/redeliver", merchantTestOwner, event, "")
	require.Equal(t, http.StatusConflict, recorder.Code)

	recorder = callRefundHandler(t, DeleteWebhookConfig, http.MethodDelete, "/api/v1/system/webhooks/line-refund", merchantTestOwner, line, "")
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Contains(t, recorder.Body.String(), `"dropped":1`)
	var log models.OperationLog
	require.NoError(t, db.Where("module = ? AND action = ?", "webhook", "delete").Take(&log).Error)
	recorder = callRefundHandler(t, DeleteWebhookConfig, http.MethodDelete, "/api/v1/system/webhooks/line-refund", merchantTestOwner, line, "")
	require.Equal(t, http.StatusNotFound, recorder.Code)
}
