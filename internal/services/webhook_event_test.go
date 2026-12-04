package services

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/models"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

var eventTestNow = time.Date(2026, 10, 4, 12, 0, 0, 0, time.UTC)

// eventTestService is the event service on a fresh database with its address check and client
// pointed at the local test server.
func eventTestService(t *testing.T, client *http.Client) (*WebhookEventService, *gorm.DB) {
	t.Helper()
	db := setupIdentityServiceTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.WebhookConfig{}, &models.WebhookDelivery{}, &models.LevelPolicy{}, &models.LevelCredit{}, &models.LevelTrial{}, &models.LevelLedger{}, &models.ActiveDay{}, &models.InviteReward{}, &models.Appeal{}, &models.Purchase{}))
	service := NewWebhookEventService(db)
	service.checkTarget = func(string) error { return nil }
	if client != nil {
		service.client = client
	}
	return service, db
}

// withEventDelivery runs the test under the given event delivery setting.
func withEventDelivery(t *testing.T, setting config.EventDeliveryConfig) {
	t.Helper()
	previous := config.ConfigData
	cfg := config.DefaultConfig()
	cfg.EventDelivery = setting
	config.ConfigData = cfg
	t.Cleanup(func() { config.ConfigData = previous })
}

func saveEventEndpoint(t *testing.T, service *WebhookEventService, appID, address string, events ...string) string {
	t.Helper()
	_, secret, err := service.SaveConfig(appID, WebhookConfigInput{EndpointURL: address, Events: events, Enabled: true}, eventTestNow)
	require.NoError(t, err)
	require.Len(t, secret, 64)
	return secret
}

func eventRows(t *testing.T, db *gorm.DB) []models.WebhookDelivery {
	t.Helper()
	var rows []models.WebhookDelivery
	require.NoError(t, db.Order("created_at").Order("event_id").Find(&rows).Error)
	return rows
}

func TestEventsQueueOnlyForAnEnabledEndpointThatSubscribes(t *testing.T) {
	service, db := eventTestService(t, nil)

	// No endpoint: nothing is written.
	require.NoError(t, QueueSessionOpened(context.Background(), db, "line-1", "user-1", "device-1", eventTestNow))
	require.Empty(t, eventRows(t, db))

	saveEventEndpoint(t, service, "line-1", "https://hooks.example.com/a", models.EventSessionOpened)
	require.NoError(t, QueueSessionOpened(context.Background(), db, "line-1", "user-1", "device-1", eventTestNow))
	rows := eventRows(t, db)
	require.Len(t, rows, 1)
	require.Equal(t, models.EventSessionOpened, rows[0].EventType)
	require.Equal(t, models.WebhookDeliveryPending, rows[0].Status)
	require.True(t, strings.HasPrefix(rows[0].EventID, "evt_"))
	var payload map[string]any
	require.NoError(t, json.Unmarshal([]byte(rows[0].Payload), &payload))
	require.Equal(t, map[string]any{"EndUserID": "user-1", "DeviceID": "device-1", "SchemaVer": "1"}, payload)

	// An event the endpoint does not subscribe to, or a disabled endpoint, queues nothing.
	owner := "user-1"
	require.NoError(t, createEnforcementInTx(db, &models.EnforcementRecord{
		RecordID: "rec-1", EndUserID: &owner, AppID: "line-1", Action: models.EnforceHold,
		TriggeredByTag: models.EnforceTagManualHold, OccurredAt: eventTestNow, Status: models.EnforceStatusActive,
	}))
	_, _, err := service.SaveConfig("line-1", WebhookConfigInput{EndpointURL: "https://hooks.example.com/a", Events: []string{models.EventSessionOpened}}, eventTestNow)
	require.NoError(t, err)
	require.NoError(t, QueueSessionOpened(context.Background(), db, "line-1", "user-1", "device-1", eventTestNow))
	require.Len(t, eventRows(t, db), 1)
}

func TestEnforcementsPurchasesAndRebindsCarryTheirPayloads(t *testing.T) {
	service, db := eventTestService(t, nil)
	saveEventEndpoint(t, service, "line-1", "https://hooks.example.com/a",
		models.EventEnforcementApplied, models.EventPurchaseFulfilled, models.EventDeviceRebound)

	owner := "user-1"
	expires := eventTestNow.Add(24 * time.Hour)
	require.NoError(t, createEnforcementInTx(db, &models.EnforcementRecord{
		RecordID: "rec-1", EndUserID: &owner, AppID: "line-1", Action: models.EnforceRestrictDevice,
		TriggeredByTag: models.EnforceTagProtocolAnomaly, OccurredAt: eventTestNow, ExpiresAt: &expires, Status: models.EnforceStatusActive,
	}))
	organization := "org-1"
	require.NoError(t, db.Create(&models.Purchase{
		PurchaseID: "pur-1", AppID: "line-1", DisplayCode: "7KQ2M9XA", OrganizationID: &organization, ItemType: models.ItemTypeSeatPack,
		ItemCode: "Seat:10:365", Status: models.PurchaseStatusFulfilled, Currency: "CNY", PurchasedAt: eventTestNow,
	}).Error)
	require.NoError(t, queuePurchaseFulfilledInTx(db, "pur-1", eventTestNow))
	require.NoError(t, db.Create(&models.ReissueCredential{
		ChainID: "chain-old", EndUserID: owner, AppID: "line-1", DeviceID: "device-old", ReissueKeyID: "key-old", ReissueKey: "sealed",
		CreatedAt: eventTestNow, ExpiresAt: eventTestNow.Add(time.Hour),
	}).Error)
	require.NoError(t, queueDeviceReboundInTx(db, "line-1", owner, "chain-old", "device-new", eventTestNow))

	payloads := map[string]map[string]any{}
	for _, row := range eventRows(t, db) {
		var payload map[string]any
		require.NoError(t, json.Unmarshal([]byte(row.Payload), &payload))
		payloads[row.EventType] = payload
	}
	require.Equal(t, map[string]any{
		"EndUserID": "user-1", "Action": models.EnforceRestrictDevice, "TriggeredByTag": models.EnforceTagProtocolAnomaly,
		"ExpiresAt": "2026-10-05T12:00:00Z", "SchemaVer": "1",
	}, payloads[models.EventEnforcementApplied])
	// The order is named by its display code, its buyer is the organization, and no amount goes out.
	require.Equal(t, map[string]any{
		"DisplayCode": "7KQ2M9XA", "BuyerRef": "org-1", "ItemType": models.ItemTypeSeatPack, "ItemCode": "Seat:10:365", "SchemaVer": "1",
	}, payloads[models.EventPurchaseFulfilled])
	require.Equal(t, map[string]any{"EndUserID": "user-1", "OldDevice": "device-old", "NewDevice": "device-new", "SchemaVer": "1"},
		payloads[models.EventDeviceRebound])
}

func TestTimeScansQueueEachExpiryOnce(t *testing.T) {
	service, db := eventTestService(t, nil)
	saveEventEndpoint(t, service, "line-1", "https://hooks.example.com/a", models.EventTimeExpiringSoon, models.EventTimeExpired)

	soon := eventTestNow.Add(config.GetReachExpiryLead() - time.Hour)
	gone := eventTestNow.Add(-time.Hour)
	longAgo := eventTestNow.Add(-48 * time.Hour)
	opened := soon.Add(-config.GetReachExpiryLead()).Add(-time.Minute)
	require.NoError(t, db.Create(&[]models.EndUser{
		{EndUserID: "user-soon", AppID: "line-1", Mode: models.EndUserModeAccount, CreatedAt: eventTestNow, PromoOptOut: true},
		{EndUserID: "user-gone", AppID: "line-1", Mode: models.EndUserModeAccount, CreatedAt: eventTestNow},
		{EndUserID: "user-old", AppID: "line-1", Mode: models.EndUserModeAccount, CreatedAt: eventTestNow},
		{EndUserID: "user-life", AppID: "line-1", Mode: models.EndUserModeAccount, CreatedAt: eventTestNow},
	}).Error)
	require.NoError(t, db.Create(&[]models.Entitlement{
		{EntitlementID: "ent-soon", AppID: "line-1", EndUserID: "user-soon", ActiveTier: models.TimeTierMonth, ExpiresAt: &soon, UpdatedAt: opened},
		{EntitlementID: "ent-gone", AppID: "line-1", EndUserID: "user-gone", ActiveTier: models.TimeTierWeek, ExpiresAt: &gone, UpdatedAt: opened},
		{EntitlementID: "ent-old", AppID: "line-1", EndUserID: "user-old", ActiveTier: models.TimeTierWeek, ExpiresAt: &longAgo, UpdatedAt: opened},
		{EntitlementID: "ent-life", AppID: "line-1", EndUserID: "user-life", ActiveTier: models.TimeTierLife, ExpiresAt: &soon, UpdatedAt: opened},
	}).Error)

	queued, err := service.ScanTimeEvents(eventTestNow)
	require.NoError(t, err)
	require.Equal(t, 2, queued)
	queued, err = service.ScanTimeEvents(eventTestNow.Add(time.Minute))
	require.NoError(t, err)
	require.Zero(t, queued, "a second scan finds the same events and queues nothing")

	byType := map[string]map[string]any{}
	for _, row := range eventRows(t, db) {
		var payload map[string]any
		require.NoError(t, json.Unmarshal([]byte(row.Payload), &payload))
		byType[row.EventType] = payload
	}
	require.Equal(t, "user-soon", byType[models.EventTimeExpiringSoon]["EndUserID"])
	require.Equal(t, true, byType[models.EventTimeExpiringSoon]["PromoOptOut"])
	require.Equal(t, "user-gone", byType[models.EventTimeExpired]["EndUserID"])
	require.Equal(t, gone.UTC().Format(time.RFC3339), byType[models.EventTimeExpired]["ExpiresAt"])
}

// eventReceiver is a test endpoint that answers the given codes in turn and keeps what it got.
type eventReceiver struct {
	mu     sync.Mutex
	codes  []int
	bodies [][]byte
	signs  []string
}

func (r *eventReceiver) serve(w http.ResponseWriter, req *http.Request) {
	body, _ := io.ReadAll(req.Body)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.bodies = append(r.bodies, body)
	r.signs = append(r.signs, req.Header.Get("EventSign"))
	code := http.StatusOK
	if len(r.codes) > 0 {
		code, r.codes = r.codes[0], r.codes[1:]
	}
	w.WriteHeader(code)
}

func TestDeliveryRetriesSignsTheBytesSentAndKillsAfterTheLastTry(t *testing.T) {
	withEventDelivery(t, config.EventDeliveryConfig{RetryMax: 2})
	receiver := &eventReceiver{codes: []int{http.StatusBadGateway, http.StatusOK, http.StatusInternalServerError, http.StatusInternalServerError}}
	server := httptest.NewServer(http.HandlerFunc(receiver.serve))
	defer server.Close()
	service, db := eventTestService(t, server.Client())
	secret := saveEventEndpoint(t, service, "line-1", server.URL, models.EventSessionOpened)
	require.NoError(t, QueueSessionOpened(context.Background(), db, "line-1", "user-1", "device-1", eventTestNow))

	tried, err := service.DeliverDue(context.Background(), eventTestNow)
	require.NoError(t, err)
	require.Equal(t, 1, tried)
	row := eventRows(t, db)[0]
	require.Equal(t, models.WebhookDeliveryPending, row.Status)
	require.Equal(t, 1, row.Attempts)
	require.Equal(t, "对方回了 502", row.LastResult)
	require.WithinDuration(t, eventTestNow.Add(time.Minute), *row.NextRetryAt, 13*time.Second)

	// Not due yet: nothing goes.
	tried, err = service.DeliverDue(context.Background(), eventTestNow.Add(30*time.Second))
	require.NoError(t, err)
	require.Zero(t, tried)

	retryAt := *row.NextRetryAt
	tried, err = service.DeliverDue(context.Background(), retryAt)
	require.NoError(t, err)
	require.Equal(t, 1, tried)
	row = eventRows(t, db)[0]
	require.Equal(t, models.WebhookDeliveryDone, row.Status)
	require.Equal(t, "200", row.LastResult)

	// Every try is signed over the exact bytes sent, with the same event ID.
	var first, second map[string]any
	require.NoError(t, json.Unmarshal(receiver.bodies[0], &first))
	require.NoError(t, json.Unmarshal(receiver.bodies[1], &second))
	require.Equal(t, row.EventID, first["EventID"])
	require.Equal(t, first["EventID"], second["EventID"])
	require.Equal(t, models.EventSessionOpened, second["EventType"])
	require.Equal(t, retryAt.UTC().Format(time.RFC3339), second["SentAt"])
	require.Equal(t, "1", second["Payload"].(map[string]any)["SchemaVer"])
	for i, body := range receiver.bodies {
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write(body)
		require.Equal(t, hex.EncodeToString(mac.Sum(nil)), receiver.signs[i])
	}

	// A second event fails both of its tries and is dead after the last.
	require.NoError(t, QueueSessionOpened(context.Background(), db, "line-1", "user-2", "device-2", eventTestNow.Add(2*time.Minute)))
	_, err = service.DeliverDue(context.Background(), eventTestNow.Add(2*time.Minute))
	require.NoError(t, err)
	_, err = service.DeliverDue(context.Background(), eventTestNow.Add(4*time.Minute))
	require.NoError(t, err)
	dead := eventRows(t, db)[1]
	require.Equal(t, models.WebhookDeliveryDead, dead.Status)
	require.Equal(t, 2, dead.Attempts)
	require.Nil(t, dead.NextRetryAt)

	// Only a dead event can be redelivered; it goes back to wait with its tries counted afresh.
	_, err = service.Redeliver([]string{"line-1"}, row.EventID)
	require.ErrorIs(t, err, ErrWebhookDeliveryNotDead)
	back, err := service.Redeliver([]string{"line-1"}, dead.EventID)
	require.NoError(t, err)
	require.Equal(t, models.WebhookDeliveryPending, back.Status)
	require.Zero(t, back.Attempts)
	_, err = service.Redeliver([]string{"line-2"}, dead.EventID)
	require.ErrorIs(t, err, ErrWebhookDeliveryNotFound)
}

func TestAnEndpointThatKeepsFailingIsPausedAndOneProbeResumesIt(t *testing.T) {
	withEventDelivery(t, config.EventDeliveryConfig{BreakerFailures: 2, BreakerProbeSeconds: 300})
	receiver := &eventReceiver{codes: []int{http.StatusInternalServerError, http.StatusInternalServerError}}
	server := httptest.NewServer(http.HandlerFunc(receiver.serve))
	defer server.Close()
	service, db := eventTestService(t, server.Client())
	saveEventEndpoint(t, service, "line-1", server.URL, models.EventSessionOpened)
	for i := 0; i < 3; i++ {
		require.NoError(t, QueueSessionOpened(context.Background(), db, "line-1", "user-1", "device-1", eventTestNow.Add(time.Duration(i)*time.Second)))
	}

	tried, err := service.DeliverDue(context.Background(), eventTestNow.Add(time.Minute))
	require.NoError(t, err)
	require.Equal(t, 2, tried, "the second failure pauses the endpoint, so the third event waits")
	var endpoint models.WebhookConfig
	require.NoError(t, db.Take(&endpoint).Error)
	require.Equal(t, 2, endpoint.FailStreak)
	require.WithinDuration(t, eventTestNow.Add(6*time.Minute), *endpoint.PausedUntil, time.Second)

	tried, err = service.DeliverDue(context.Background(), eventTestNow.Add(3*time.Minute))
	require.NoError(t, err)
	require.Zero(t, tried)

	// When the pause ends one event probes; it is taken, so the endpoint resumes and the rest follow.
	tried, err = service.DeliverDue(context.Background(), eventTestNow.Add(7*time.Minute))
	require.NoError(t, err)
	require.Equal(t, 3, tried)
	var resumed models.WebhookConfig
	require.NoError(t, db.Take(&resumed).Error)
	require.Zero(t, resumed.FailStreak)
	require.Nil(t, resumed.PausedUntil)
}

func TestAFullQueueDropsItsOldestEvents(t *testing.T) {
	withEventDelivery(t, config.EventDeliveryConfig{QueueCap: 100})
	service, db := eventTestService(t, nil)
	saveEventEndpoint(t, service, "line-1", "https://hooks.example.com/a", models.EventSessionOpened)
	for i := 0; i < 102; i++ {
		require.NoError(t, QueueSessionOpened(context.Background(), db, "line-1", "user-1", "device-1", eventTestNow.Add(time.Duration(i)*time.Second)))
	}
	rows := eventRows(t, db)
	require.Len(t, rows, 100)
	require.Equal(t, eventTestNow.Add(2*time.Second), rows[0].CreatedAt.UTC())
}

func TestSavingAnEndpointDrawsItsSecretOnceAndRefusesUnsafeAddresses(t *testing.T) {
	db := setupIdentityServiceTestDB(t)
	require.NoError(t, db.AutoMigrate(&models.WebhookConfig{}, &models.WebhookDelivery{}))
	service := NewWebhookEventService(db)

	for _, address := range []string{"http://hooks.example.com/a", "https://127.0.0.1/a", "https://10.1.2.3/a", "https://localhost/a", "not a url"} {
		_, _, err := service.SaveConfig("line-1", WebhookConfigInput{EndpointURL: address, Events: []string{models.EventSessionOpened}, Enabled: true}, eventTestNow)
		require.ErrorIs(t, err, ErrWebhookEndpointInvalid, address)
	}
	for _, events := range [][]string{nil, {"OrderPaid"}, {models.EventSessionOpened, "OrderPaid"}} {
		_, _, err := service.SaveConfig("line-1", WebhookConfigInput{EndpointURL: "https://hooks.example.com/a", Events: events, Enabled: true}, eventTestNow)
		require.ErrorIs(t, err, ErrWebhookEventsInvalid)
	}

	view, secret, err := service.SaveConfig("line-1", WebhookConfigInput{
		EndpointURL: "https://hooks.example.com/a", Events: []string{models.EventPurchaseFulfilled, models.EventSessionOpened}, Enabled: true,
	}, eventTestNow)
	require.NoError(t, err)
	require.Len(t, secret, 64)
	require.Equal(t, []string{models.EventSessionOpened, models.EventPurchaseFulfilled}, view.Events, "kept in the catalog's order")
	var stored models.WebhookConfig
	require.NoError(t, db.Take(&stored).Error)
	require.NotContains(t, stored.SigningSecret, secret, "the secret is sealed at rest")

	_, again, err := service.SaveConfig("line-1", WebhookConfigInput{EndpointURL: "https://hooks.example.com/b", Events: []string{models.EventSessionOpened}}, eventTestNow)
	require.NoError(t, err)
	require.Empty(t, again, "changing an endpoint keeps its secret and shows none")

	rotated, err := service.RotateSecret("line-1", eventTestNow)
	require.NoError(t, err)
	require.NotEqual(t, secret, rotated)
	_, err = service.RotateSecret("line-2", eventTestNow)
	require.ErrorIs(t, err, ErrWebhookConfigNotFound)
}

func TestDeletingAnEndpointDropsItsWaitingEventsAndTheSweepClearsOldOnes(t *testing.T) {
	service, db := eventTestService(t, nil)
	saveEventEndpoint(t, service, "line-1", "https://hooks.example.com/a", models.EventSessionOpened)
	require.NoError(t, QueueSessionOpened(context.Background(), db, "line-1", "user-1", "device-1", eventTestNow))
	old := eventTestNow.Add(-8 * 24 * time.Hour)
	require.NoError(t, db.Create(&[]models.WebhookDelivery{
		{EventID: "evt_done", AppID: "line-1", ConfigID: "gone", EventType: models.EventSessionOpened, Payload: "{}", Status: models.WebhookDeliveryDone, LastAttemptAt: &old, CreatedAt: old},
		{EventID: "evt_dead", AppID: "line-1", ConfigID: "gone", EventType: models.EventSessionOpened, Payload: "{}", Status: models.WebhookDeliveryDead, LastAttemptAt: &old, CreatedAt: old},
	}).Error)

	swept, err := service.SweepDeliveries(eventTestNow)
	require.NoError(t, err)
	require.EqualValues(t, 1, swept, "a delivered event goes after 7 days, a dead one stays 30")

	dropped, err := service.DeleteConfig("line-1")
	require.NoError(t, err)
	require.EqualValues(t, 1, dropped)
	rows := eventRows(t, db)
	require.Len(t, rows, 1)
	require.Equal(t, "evt_dead", rows[0].EventID)
	_, err = service.DeleteConfig("line-1")
	require.ErrorIs(t, err, ErrWebhookConfigNotFound)
}

func TestATestEventIsSignedSentAtOnceAndNotKept(t *testing.T) {
	receiver := &eventReceiver{codes: []int{http.StatusAccepted}}
	server := httptest.NewServer(http.HandlerFunc(receiver.serve))
	defer server.Close()
	service, db := eventTestService(t, server.Client())
	saveEventEndpoint(t, service, "line-1", server.URL, models.EventSessionOpened)

	result, err := service.SendTest(context.Background(), "line-1", models.EventPurchaseFulfilled, eventTestNow)
	require.NoError(t, err)
	require.Equal(t, http.StatusAccepted, result.StatusCode)
	require.Empty(t, result.Error)
	require.True(t, strings.HasPrefix(result.EventID, "test-"))
	var body map[string]any
	require.NoError(t, json.Unmarshal(receiver.bodies[0], &body))
	require.Equal(t, models.EventPurchaseFulfilled, body["EventType"])
	require.Equal(t, "SAMPLE01", body["Payload"].(map[string]any)["DisplayCode"])
	require.Empty(t, eventRows(t, db))

	_, err = service.SendTest(context.Background(), "line-1", "OrderPaid", eventTestNow)
	require.ErrorIs(t, err, ErrWebhookEventsInvalid)
	_, err = service.SendTest(context.Background(), "line-2", models.EventSessionOpened, eventTestNow)
	require.ErrorIs(t, err, ErrWebhookConfigNotFound)
}
