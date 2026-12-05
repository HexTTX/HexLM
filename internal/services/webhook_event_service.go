package services

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

var (
	ErrWebhookEndpointInvalid  = errors.New("webhook endpoint invalid")
	ErrWebhookEventsInvalid    = errors.New("webhook events invalid")
	ErrWebhookConfigNotFound   = errors.New("webhook config not found")
	ErrWebhookDeliveryNotFound = errors.New("webhook delivery not found")
	ErrWebhookDeliveryNotDead  = errors.New("webhook delivery is not dead")
)

// eventRetryDelays are the waits after each failed try: 1, 5 and 15 minutes, then 1, 3, 6 and 12
// hours, about a day in all (PR RetryMax). Tries past the list wait as long as its last.
var eventRetryDelays = []time.Duration{
	time.Minute, 5 * time.Minute, 15 * time.Minute, time.Hour, 3 * time.Hour, 6 * time.Hour, 12 * time.Hour,
}

func eventRetryDelay(attempts int) time.Duration {
	if attempts < 1 {
		attempts = 1
	}
	if attempts > len(eventRetryDelays) {
		return eventRetryDelays[len(eventRetryDelays)-1]
	}
	return eventRetryDelays[attempts-1]
}

// eventDeliverBatch bounds the events one delivery pass takes.
const eventDeliverBatch = 100

// eventResultMax is how much of a failure reason a delivery keeps.
const eventResultMax = 200

// WebhookEventService keeps the lines' outbound event endpoints and posts their events.
type WebhookEventService struct {
	db     *gorm.DB
	client *http.Client
	// checkTarget vets an endpoint address before it is saved; tests point it at a local server.
	checkTarget func(string) error
}

// NewWebhookEventService returns the event service on the given or the default database.
func NewWebhookEventService(db ...*gorm.DB) *WebhookEventService {
	return &WebhookEventService{db: selectServiceDB(db...), client: newEventHTTPClient(), checkTarget: checkEventEndpoint}
}

// newEventHTTPClient posts events through the guarded dialer of the alert channels, which refuses
// private, loopback and link-local addresses again at connect time, and follows no redirect.
func newEventHTTPClient() *http.Client {
	client := newSafeSystemWebhookHTTPClient()
	client.Timeout = config.GetEventDelivery().Timeout
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return client
}

// checkEventEndpoint takes only an https address that does not name a private host.
func checkEventEndpoint(raw string) error {
	parsed, err := url.ParseRequestURI(raw)
	if err != nil || parsed.Scheme != "https" || parsed.Hostname() == "" {
		return fmt.Errorf("%w: 只收 https 地址", ErrWebhookEndpointInvalid)
	}
	if err := validateWebhookTargetURL(raw); err != nil {
		return fmt.Errorf("%w: 不能指向内网、本机或链路本地地址", ErrWebhookEndpointInvalid)
	}
	return nil
}

// WebhookLine is one line on the console's event page: its endpoint, if it has one, and the last
// try of any of its events.
type WebhookLine struct {
	AppID       string               `json:"app_id"`
	Name        string               `json:"name"`
	Config      *WebhookConfigView   `json:"config"`
	LastAttempt *WebhookLastDelivery `json:"last_delivery"`
}

// WebhookConfigView is an endpoint as the console shows it; the signing secret is never in it.
type WebhookConfigView struct {
	EndpointURL string     `json:"endpoint_url"`
	Events      []string   `json:"events"`
	Enabled     bool       `json:"enabled"`
	PausedUntil *time.Time `json:"paused_until,omitempty"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// WebhookLastDelivery is the last try of a line's events.
type WebhookLastDelivery struct {
	EventType string    `json:"event_type"`
	At        time.Time `json:"at"`
	Status    string    `json:"status"`
	Result    string    `json:"result"`
}

func configView(endpoint *models.WebhookConfig, now time.Time) *WebhookConfigView {
	view := &WebhookConfigView{
		EndpointURL: endpoint.EndpointURL, Events: splitEvents(endpoint.Events),
		Enabled: endpoint.Status == models.WebhookConfigActive, UpdatedAt: endpoint.UpdatedAt,
	}
	if endpoint.PausedUntil != nil && endpoint.PausedUntil.After(now) {
		paused := *endpoint.PausedUntil
		view.PausedUntil = &paused
	}
	return view
}

func splitEvents(events string) []string {
	picked := []string{}
	for _, event := range models.EventTypes {
		if subscribesTo(events, event) {
			picked = append(picked, event)
		}
	}
	return picked
}

// Lines lists the given lines with their endpoints, in the order given.
func (s *WebhookEventService) Lines(apps []models.App, now time.Time) ([]WebhookLine, error) {
	ids := make([]string, 0, len(apps))
	for _, app := range apps {
		ids = append(ids, app.AppID)
	}
	var endpoints []models.WebhookConfig
	if err := s.db.Where("app_id IN ?", ids).Find(&endpoints).Error; err != nil {
		return nil, err
	}
	byApp := make(map[string]*models.WebhookConfig, len(endpoints))
	for i := range endpoints {
		byApp[endpoints[i].AppID] = &endpoints[i]
	}
	lines := make([]WebhookLine, 0, len(apps))
	for _, app := range apps {
		line := WebhookLine{AppID: app.AppID, Name: app.Name}
		if endpoint := byApp[app.AppID]; endpoint != nil {
			line.Config = configView(endpoint, now)
			var last models.WebhookDelivery
			err := s.db.Where("app_id = ? AND last_attempt_at IS NOT NULL", app.AppID).Order("last_attempt_at DESC").Take(&last).Error
			switch {
			case err == nil:
				line.LastAttempt = &WebhookLastDelivery{EventType: last.EventType, At: *last.LastAttemptAt, Status: last.Status, Result: last.LastResult}
			case !errors.Is(err, gorm.ErrRecordNotFound):
				return nil, err
			}
		}
		lines = append(lines, line)
	}
	return lines, nil
}

// WebhookConfigInput is what the owner sets on a line's endpoint.
type WebhookConfigInput struct {
	EndpointURL string
	Events      []string
	Enabled     bool
}

// SaveConfig makes or changes a line's endpoint. Making one draws its signing secret, returned
// here once and never again; changing one keeps it.
func (s *WebhookEventService) SaveConfig(appID string, input WebhookConfigInput, now time.Time) (*WebhookConfigView, string, error) {
	endpointURL := strings.TrimSpace(input.EndpointURL)
	if endpointURL == "" || len(endpointURL) > 512 {
		return nil, "", fmt.Errorf("%w: 地址不能为空，最长 512 个字符", ErrWebhookEndpointInvalid)
	}
	if err := s.checkTarget(endpointURL); err != nil {
		return nil, "", err
	}
	events := []string{}
	for _, event := range models.EventTypes {
		if slices.Contains(input.Events, event) {
			events = append(events, event)
		}
	}
	if len(events) == 0 || len(events) != len(input.Events) {
		return nil, "", fmt.Errorf("%w: 至少订阅一种事件，且只能是事件清单里的", ErrWebhookEventsInvalid)
	}
	status := models.WebhookConfigDisabled
	if input.Enabled {
		status = models.WebhookConfigActive
	}
	var endpoint models.WebhookConfig
	secret := ""
	err := s.db.Transaction(func(tx *gorm.DB) error {
		err := tx.Where("app_id = ?", appID).Take(&endpoint).Error
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			plain, sealed, err := drawSigningSecret()
			if err != nil {
				return err
			}
			secret = plain
			endpoint = models.WebhookConfig{
				ConfigID: uuid.NewString(), AppID: appID, EndpointURL: endpointURL, SigningSecret: sealed,
				Events: strings.Join(events, ","), Status: status, CreatedAt: now, UpdatedAt: now,
			}
			return tx.Create(&endpoint).Error
		case err != nil:
			return err
		}
		changes := map[string]any{"endpoint_url": endpointURL, "events": strings.Join(events, ","), "status": status, "updated_at": now}
		// A new address is a new endpoint as far as the breaker is concerned.
		if endpointURL != endpoint.EndpointURL {
			changes["fail_streak"], changes["paused_until"] = 0, nil
		}
		if err := tx.Model(&endpoint).Updates(changes).Error; err != nil {
			return err
		}
		return tx.Where("config_id = ?", endpoint.ConfigID).Take(&endpoint).Error
	})
	if err != nil {
		return nil, "", err
	}
	return configView(&endpoint, now), secret, nil
}

// drawSigningSecret draws a new signing secret: 32 random bytes, written as hex for the owner and
// sealed with the storage key for the database.
func drawSigningSecret() (plain, sealed string, err error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", "", err
	}
	plain = hex.EncodeToString(raw)
	sealed, err = kit.EncryptKey(plain)
	return plain, sealed, err
}

// RotateSecret draws a new signing secret for a line's endpoint and returns it once. The old one
// stops at once; the events not yet delivered are signed with the new one when they go.
func (s *WebhookEventService) RotateSecret(appID string, now time.Time) (string, error) {
	plain, sealed, err := drawSigningSecret()
	if err != nil {
		return "", err
	}
	result := s.db.Model(&models.WebhookConfig{}).Where("app_id = ?", appID).
		Updates(map[string]any{"signing_secret": sealed, "updated_at": now})
	if result.Error != nil {
		return "", result.Error
	}
	if result.RowsAffected == 0 {
		return "", ErrWebhookConfigNotFound
	}
	return plain, nil
}

// DeleteConfig removes a line's endpoint; its events still waiting go with it. It returns how many
// waiting events were dropped.
func (s *WebhookEventService) DeleteConfig(appID string) (int64, error) {
	var dropped int64
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var endpoint models.WebhookConfig
		if err := tx.Where("app_id = ?", appID).Take(&endpoint).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrWebhookConfigNotFound
			}
			return err
		}
		result := tx.Where("config_id = ? AND status = ?", endpoint.ConfigID, models.WebhookDeliveryPending).Delete(&models.WebhookDelivery{})
		if result.Error != nil {
			return result.Error
		}
		dropped = result.RowsAffected
		return tx.Delete(&endpoint).Error
	})
	return dropped, err
}

// WebhookTestResult is what a test event got back.
type WebhookTestResult struct {
	EventID    string `json:"event_id"`
	StatusCode int    `json:"status_code,omitempty"`
	ElapsedMS  int64  `json:"elapsed_ms"`
	Error      string `json:"error,omitempty"`
}

// sampleEventPayloads are the made-up payloads of test events.
var sampleEventPayloads = map[string]eventPayload{
	models.EventSessionOpened:      {"EndUserID": "sample-end-user", "DeviceID": "sample-device"},
	models.EventTimeExpiringSoon:   {"EndUserID": "sample-end-user", "ActiveTier": models.TimeTierMonth, "ExpiresAt": "2026-01-31T16:00:00Z", "PromoOptOut": false},
	models.EventTimeExpired:        {"EndUserID": "sample-end-user", "ActiveTier": models.TimeTierMonth, "ExpiresAt": "2026-01-31T16:00:00Z", "PromoOptOut": false},
	models.EventDeviceRebound:      {"EndUserID": "sample-end-user", "OldDevice": "sample-old-device", "NewDevice": "sample-new-device"},
	models.EventEnforcementApplied: {"EndUserID": "sample-end-user", "Action": models.EnforceRestrictDevice, "TriggeredByTag": models.EnforceTagProtocolAnomaly, "ExpiresAt": "2026-01-31T16:00:00Z"},
	models.EventPurchaseFulfilled:  {"DisplayCode": "SAMPLE01", "BuyerRef": "sample-end-user", "ItemType": models.ItemTypeTime, "ItemCode": "Mont"},
	models.EventAppealResolved:     {"EndUserID": "sample-end-user", "AppealID": "sample-appeal", "RecordID": "sample-record", "Verdict": "Approved"},
}

// SendTest posts one made-up event of the given type to a line's endpoint at once, signed with its
// secret, and reports what came back. A test event is not kept and not tried again; its event ID
// starts with test- so the receiver can tell it apart.
func (s *WebhookEventService) SendTest(ctx context.Context, appID, eventType string, now time.Time) (*WebhookTestResult, error) {
	sample, ok := sampleEventPayloads[eventType]
	if !ok {
		return nil, ErrWebhookEventsInvalid
	}
	var endpoint models.WebhookConfig
	if err := s.db.Where("app_id = ?", appID).Take(&endpoint).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrWebhookConfigNotFound
		}
		return nil, err
	}
	payload := eventPayload{"SchemaVer": eventSchemaVer}
	for key, value := range sample {
		payload[key] = value
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	eventID := "test-" + strings.ReplaceAll(uuid.NewString(), "-", "")
	started := time.Now()
	code, sendErr := s.post(ctx, &endpoint, eventID, eventType, string(body), now)
	result := &WebhookTestResult{EventID: eventID, StatusCode: code, ElapsedMS: time.Since(started).Milliseconds()}
	if sendErr != nil {
		result.Error = sendErr.Error()
	}
	return result, nil
}

// post sends one event to an endpoint, signed over the exact bytes sent, and
// returns the status code the endpoint answered; anything but a 2xx is an error.
func (s *WebhookEventService) post(ctx context.Context, endpoint *models.WebhookConfig, eventID, eventType, payload string, now time.Time) (int, error) {
	secret, err := kit.DecryptKey(endpoint.SigningSecret)
	if err != nil {
		return 0, errors.New("验签密钥读不出来，请重置密钥")
	}
	body, err := json.Marshal(struct {
		EventID   string          `json:"EventID"`
		EventType string          `json:"EventType"`
		SentAt    string          `json:"SentAt"`
		Payload   json.RawMessage `json:"Payload"`
	}{eventID, eventType, now.UTC().Format(time.RFC3339), json.RawMessage(payload)})
	if err != nil {
		return 0, err
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint.EndpointURL, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("EventSign", hex.EncodeToString(mac.Sum(nil)))
	response, err := s.client.Do(request)
	if err != nil {
		return 0, errors.New(eventSendFailure(err))
	}
	defer func() { _ = response.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 64<<10))
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return response.StatusCode, fmt.Errorf("对方回了 %d", response.StatusCode)
	}
	return response.StatusCode, nil
}

// eventSendFailure says why a try reached no answer, without echoing the address back.
func eventSendFailure(err error) string {
	var targetErr *webhookDispatchError
	switch {
	case errors.As(err, &targetErr) && targetErr.kind == webhookDispatchErrorKindTargetPrivateAddress:
		return "地址解析到了内网或本机，没有发出"
	case errors.Is(err, context.DeadlineExceeded), strings.Contains(err.Error(), "Client.Timeout"):
		return "等回应超时"
	default:
		return "连不上对方"
	}
}

// DeliverDue posts the events that are due, oldest first, and returns how many it tried. An
// endpoint paused by the breaker is skipped until its pause ends; then one of its events probes
// it, and a delivered probe resumes it.
func (s *WebhookEventService) DeliverDue(ctx context.Context, now time.Time) (int, error) {
	var due []models.WebhookDelivery
	if err := s.db.Where("status = ? AND (next_retry_at IS NULL OR next_retry_at <= ?)", models.WebhookDeliveryPending, now).
		Order("created_at ASC").Order("event_id ASC").Limit(eventDeliverBatch).Find(&due).Error; err != nil {
		return 0, err
	}
	settings := config.GetEventDelivery()
	endpoints := map[string]*models.WebhookConfig{}
	probed := map[string]bool{}
	tried := 0
	for i := range due {
		if ctx.Err() != nil {
			return tried, ctx.Err()
		}
		event := &due[i]
		endpoint, seen := endpoints[event.ConfigID]
		if !seen {
			var loaded models.WebhookConfig
			err := s.db.Where("config_id = ?", event.ConfigID).Take(&loaded).Error
			switch {
			case err == nil:
				endpoint = &loaded
			case !errors.Is(err, gorm.ErrRecordNotFound):
				return tried, err
			}
			endpoints[event.ConfigID] = endpoint
		}
		if endpoint == nil {
			// The endpoint went away between the scan and now; its waiting events went with it.
			if err := s.db.Where("event_id = ? AND status = ?", event.EventID, models.WebhookDeliveryPending).Delete(&models.WebhookDelivery{}).Error; err != nil {
				return tried, err
			}
			continue
		}
		if endpoint.PausedUntil != nil {
			if endpoint.PausedUntil.After(now) || probed[endpoint.ConfigID] {
				continue
			}
			probed[endpoint.ConfigID] = true
		}
		tried++
		code, err := s.post(ctx, endpoint, event.EventID, event.EventType, event.Payload, now)
		if err := s.recordTry(endpoint, event, code, err, settings, now); err != nil {
			return tried, err
		}
	}
	return tried, nil
}

// recordTry writes what one try came to on the event and on its endpoint's breaker.
func (s *WebhookEventService) recordTry(endpoint *models.WebhookConfig, event *models.WebhookDelivery, code int, sendErr error, settings config.EventDelivery, now time.Time) error {
	attempts := event.Attempts + 1
	changes := map[string]any{"attempts": attempts, "last_attempt_at": now}
	breaker := map[string]any{}
	if sendErr == nil {
		changes["status"], changes["next_retry_at"], changes["last_result"] = models.WebhookDeliveryDone, nil, fmt.Sprintf("%d", code)
		endpoint.FailStreak, endpoint.PausedUntil = 0, nil
		breaker["fail_streak"], breaker["paused_until"] = 0, nil
	} else {
		reason := sendErr.Error()
		if len([]rune(reason)) > eventResultMax {
			reason = string([]rune(reason)[:eventResultMax])
		}
		changes["last_result"] = reason
		if attempts >= settings.RetryMax {
			changes["status"], changes["next_retry_at"] = models.WebhookDeliveryDead, nil
		} else {
			changes["next_retry_at"] = now.Add(kit.JitterDuration(eventRetryDelay(attempts), 0.20))
		}
		endpoint.FailStreak++
		breaker["fail_streak"] = endpoint.FailStreak
		if endpoint.FailStreak >= settings.BreakerFailures {
			paused := now.Add(settings.BreakerProbe)
			endpoint.PausedUntil = &paused
			breaker["paused_until"] = paused
		}
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&models.WebhookDelivery{}).Where("event_id = ? AND status = ? AND attempts = ?",
			event.EventID, models.WebhookDeliveryPending, event.Attempts).Updates(changes).Error; err != nil {
			return err
		}
		return tx.Model(&models.WebhookConfig{}).Where("config_id = ?", endpoint.ConfigID).Updates(breaker).Error
	})
}

// SweepDeliveries deletes delivered events and dead ones past their keep time (PR RetryMax) and
// returns how many went.
func (s *WebhookEventService) SweepDeliveries(now time.Time) (int64, error) {
	settings := config.GetEventDelivery()
	done := s.db.Where("status = ? AND last_attempt_at < ?", models.WebhookDeliveryDone, now.Add(-settings.DoneKeep)).Delete(&models.WebhookDelivery{})
	if done.Error != nil {
		return 0, done.Error
	}
	dead := s.db.Where("status = ? AND last_attempt_at < ?", models.WebhookDeliveryDead, now.Add(-settings.DeadKeep)).Delete(&models.WebhookDelivery{})
	return done.RowsAffected + dead.RowsAffected, dead.Error
}

// WebhookDeliveryFilter narrows the console's delivery list to the given lines.
type WebhookDeliveryFilter struct {
	AppIDs    []string
	EventType string
	Status    string
	Query     string
	Cursor    string
	Limit     int
}

// WebhookDeliveryView is one event on the console's delivery list; the payload comes only with
// one event read on its own.
type WebhookDeliveryView struct {
	EventID       string     `json:"event_id"`
	AppID         string     `json:"app_id"`
	EventType     string     `json:"event_type"`
	Status        string     `json:"status"`
	Attempts      int        `json:"attempts"`
	NextRetryAt   *time.Time `json:"next_retry_at,omitempty"`
	LastAttemptAt *time.Time `json:"last_attempt_at,omitempty"`
	LastResult    string     `json:"last_result"`
	CreatedAt     time.Time  `json:"created_at"`
	Payload       string     `json:"payload,omitempty"`
}

func deliveryView(row *models.WebhookDelivery, withPayload bool) WebhookDeliveryView {
	view := WebhookDeliveryView{
		EventID: row.EventID, AppID: row.AppID, EventType: row.EventType, Status: row.Status, Attempts: row.Attempts,
		NextRetryAt: row.NextRetryAt, LastAttemptAt: row.LastAttemptAt, LastResult: row.LastResult, CreatedAt: row.CreatedAt,
	}
	if withPayload {
		view.Payload = row.Payload
	}
	return view
}

// eventCursor is where a page of the delivery list ends: the queue time and event ID of its last row.
func eventCursor(row *models.WebhookDelivery) string {
	return row.CreatedAt.UTC().Format(time.RFC3339Nano) + "|" + row.EventID
}

// Deliveries lists the events of the given lines, newest first, a page at a time.
func (s *WebhookEventService) Deliveries(filter WebhookDeliveryFilter) ([]WebhookDeliveryView, string, error) {
	if len(filter.AppIDs) == 0 {
		return []WebhookDeliveryView{}, "", nil
	}
	if filter.Limit <= 0 || filter.Limit > 100 {
		filter.Limit = 50
	}
	query := s.db.Where("app_id IN ?", filter.AppIDs)
	if filter.EventType != "" {
		query = query.Where("event_type = ?", filter.EventType)
	}
	if filter.Status != "" {
		query = query.Where("status = ?", filter.Status)
	}
	// Event IDs are letters, digits, dashes and underscores; anything else in the search, the % LIKE
	// wildcard included, is dropped. An underscore stays: it matches itself among others.
	if q := eventIDSearch(filter.Query); q != "" {
		query = query.Where("event_id LIKE ?", "%"+q+"%")
	}
	if at, id, ok := strings.Cut(filter.Cursor, "|"); ok {
		moment, err := time.Parse(time.RFC3339Nano, at)
		if err != nil {
			return nil, "", fmt.Errorf("%w: cursor", ErrWebhookEventsInvalid)
		}
		query = query.Where("(created_at < ? OR (created_at = ? AND event_id < ?))", moment, moment, id)
	}
	var rows []models.WebhookDelivery
	if err := query.Order("created_at DESC").Order("event_id DESC").Limit(filter.Limit + 1).Find(&rows).Error; err != nil {
		return nil, "", err
	}
	next := ""
	if len(rows) > filter.Limit {
		rows = rows[:filter.Limit]
		next = eventCursor(&rows[len(rows)-1])
	}
	views := make([]WebhookDeliveryView, 0, len(rows))
	for i := range rows {
		views = append(views, deliveryView(&rows[i], false))
	}
	return views, next, nil
}

// Delivery reads one event of the given lines with its payload.
func (s *WebhookEventService) Delivery(appIDs []string, eventID string) (*WebhookDeliveryView, error) {
	var row models.WebhookDelivery
	err := s.db.Where("event_id = ? AND app_id IN ?", eventID, appIDs).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) || len(appIDs) == 0 {
		return nil, ErrWebhookDeliveryNotFound
	}
	if err != nil {
		return nil, err
	}
	view := deliveryView(&row, true)
	return &view, nil
}

// Redeliver puts a dead event of the given lines back to go at once, its tries counted afresh.
func (s *WebhookEventService) Redeliver(appIDs []string, eventID string) (*WebhookDeliveryView, error) {
	current, err := s.Delivery(appIDs, eventID)
	if err != nil {
		return nil, err
	}
	if current.Status != models.WebhookDeliveryDead {
		return nil, ErrWebhookDeliveryNotDead
	}
	result := s.db.Model(&models.WebhookDelivery{}).Where("event_id = ? AND status = ?", eventID, models.WebhookDeliveryDead).
		Updates(map[string]any{"status": models.WebhookDeliveryPending, "attempts": 0, "next_retry_at": nil})
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, ErrWebhookDeliveryNotDead
	}
	return s.Delivery(appIDs, eventID)
}

func eventIDSearch(raw string) string {
	var kept strings.Builder
	for _, r := range strings.TrimSpace(raw) {
		if r == '-' || r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' {
			kept.WriteRune(r)
		}
	}
	return kept.String()
}
