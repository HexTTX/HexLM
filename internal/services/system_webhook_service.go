/******************************************************************************
 *  File: internal/services/system_webhook_service.go
 *  Description: Business service for system / webhook / service, providing SystemWebhookDeliveryScheduler and related types
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-01
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package services

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

var (
	ErrInvalidWebhookProvider       = errors.New("invalid webhook provider")
	ErrWebhookDeliveryNotReplayable = errors.New("webhook delivery is not replayable")
	ErrInvalidWebhookRetryPolicy    = errors.New("invalid webhook retry policy")
	ErrInvalidWebhookChannelSort    = errors.New("invalid webhook channel sort request")
	ErrWebhookDeliveryClaimLost     = errors.New("webhook delivery claim lost")
	// ErrSQLiteWriteAdmissionBusy distinguishes application admission saturation
	// from an SQLite engine busy or locked error.
	ErrSQLiteWriteAdmissionBusy = errors.New("SQLite write admission busy")
)

const MaxWebhookDeliveryAttempts = 3

const (
	webhookRetryStrategyQuadratic         = "quadratic"
	webhookRetryStrategyFixed             = "fixed"
	webhookRetryStrategyExponential       = "exponential"
	maxWebhookDeliveryAttempts            = 20
	maxWebhookRetryIntervalSeconds        = 24 * 60 * 60
	maxWebhookRetryDelaySeconds           = 7 * 24 * 60 * 60
	maxWebhookRetryMultiplier       int64 = 1<<63 - 1
)

const (
	SystemWebhookDeliveryCheckInterval = 5 * time.Second
	SystemWebhookDeliveryBatchSize     = 20
	SystemWebhookDeliveryClaimTTL      = 2 * time.Minute
	webhookChannelDeletedMessage       = "Webhook channel deleted"
	webhookDeliveryStatusFilter        = "status = ?"
	webhookChannelIDCondition          = "channel_id = ?"
	webhookDeliveryIDCondition         = "delivery_id = ?"
)

type SystemWebhookDeliveryScheduler struct {
	service   *SystemWebhookService
	interval  time.Duration
	stopChan  chan struct{}
	stopOnce  sync.Once
	done      chan struct{}
	mu        sync.Mutex
	isRunning bool
}

type SystemWebhookChannelFilters struct {
	// AccountID keeps the list to one operator account's channels; empty lists them all.
	AccountID string
	Provider  string
	Enabled   *bool
	Status    string
}

type SystemWebhookDeliveryFilters struct {
	// AccountID keeps the list to the deliveries of one operator account's channels.
	AccountID string
	ChannelID string
	Status    string
	EventType string
	Level     string
}

type SystemWebhookChannelListResult struct {
	Total int64
	Items []models.AlertChannel
}

type SystemWebhookDeliveryListResult struct {
	Total int64
	Items []models.AlertDelivery
}

var globalSystemWebhookDeliveryScheduler *SystemWebhookDeliveryScheduler
var systemWebhookDeliverySchedulerMu sync.Mutex

type WebhookChannelUpdates struct {
	Name                 *string
	Provider             *string
	Enabled              *bool
	Status               *string
	MinLevel             *string
	EventTypes           *string
	ConfigJSON           string
	Description          *string
	MaxRetries           *int
	RetryStrategy        *string
	RetryIntervalSeconds *int
	MaxRetryDelaySeconds *int
	UpdatedBy            string
}

type WebhookChannelSortOrder struct {
	ID        string
	SortOrder int
}

type WebhookDispatcher interface {
	Dispatch(channel models.AlertChannel, event SystemWebhookEvent) (SystemWebhookDispatchResult, error)
}

type contextWebhookDispatcher interface {
	DispatchContext(context.Context, models.AlertChannel, SystemWebhookEvent) (SystemWebhookDispatchResult, error)
}

func dispatchWebhook(ctx context.Context, dispatcher WebhookDispatcher, channel models.AlertChannel, event SystemWebhookEvent) (SystemWebhookDispatchResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if contextual, ok := dispatcher.(contextWebhookDispatcher); ok {
		return contextual.DispatchContext(ctx, channel, event)
	}
	if err := ctx.Err(); err != nil {
		return SystemWebhookDispatchResult{}, err
	}
	return dispatcher.Dispatch(channel, event)
}

type SystemWebhookService struct {
	db         *gorm.DB
	dispatcher WebhookDispatcher
}

func NewSystemWebhookService(db ...*gorm.DB) *SystemWebhookService {
	return &SystemWebhookService{
		db:         selectServiceDB(db...),
		dispatcher: NewSystemWebhookDispatcher(nil),
	}
}

func NewSystemWebhookDeliveryScheduler(service *SystemWebhookService, interval time.Duration) *SystemWebhookDeliveryScheduler {
	if interval <= 0 {
		interval = SystemWebhookDeliveryCheckInterval
	}
	return &SystemWebhookDeliveryScheduler{
		service:  service,
		interval: interval,
		stopChan: make(chan struct{}),
		done:     make(chan struct{}),
	}
}

func StartSystemWebhookDeliveryScheduler(db *gorm.DB) {
	systemWebhookDeliverySchedulerMu.Lock()
	if globalSystemWebhookDeliveryScheduler != nil {
		systemWebhookDeliverySchedulerMu.Unlock()
		kit.SugaredLogger.Warn("system webhook delivery scheduler already running")
		return
	}
	globalSystemWebhookDeliveryScheduler = NewSystemWebhookDeliveryScheduler(
		NewSystemWebhookService(db),
		SystemWebhookDeliveryCheckInterval,
	)
	scheduler := globalSystemWebhookDeliveryScheduler
	systemWebhookDeliverySchedulerMu.Unlock()
	scheduler.Start()
}

func StopSystemWebhookDeliveryScheduler() {
	systemWebhookDeliverySchedulerMu.Lock()
	scheduler := globalSystemWebhookDeliveryScheduler
	systemWebhookDeliverySchedulerMu.Unlock()
	if scheduler != nil {
		scheduler.Stop()
		kit.SugaredLogger.Info("system webhook delivery scheduler stopped")
	}
}

func WaitSystemWebhookDeliveryScheduler(ctx context.Context) error {
	systemWebhookDeliverySchedulerMu.Lock()
	scheduler := globalSystemWebhookDeliveryScheduler
	systemWebhookDeliverySchedulerMu.Unlock()
	if scheduler == nil {
		return nil
	}
	return scheduler.Wait(ctx)
}

func (s *SystemWebhookDeliveryScheduler) Start() {
	if s == nil || s.service == nil {
		return
	}
	s.mu.Lock()
	if s.isRunning {
		s.mu.Unlock()
		return
	}
	s.isRunning = true
	s.mu.Unlock()
	go s.run()
	kit.SugaredLogger.Infof("system webhook delivery scheduler started, interval: %v", s.interval)
}

func (s *SystemWebhookDeliveryScheduler) Stop() {
	if s == nil {
		return
	}
	s.mu.Lock()
	running := s.isRunning
	s.isRunning = false
	s.mu.Unlock()
	if !running {
		return
	}
	s.stopOnce.Do(func() { close(s.stopChan) })
}

func (s *SystemWebhookDeliveryScheduler) Wait(ctx context.Context) error {
	if s == nil {
		return nil
	}
	select {
	case <-s.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *SystemWebhookDeliveryScheduler) run() {
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()
	defer close(s.done)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		select {
		case <-s.stopChan:
			cancel()
		case <-ctx.Done():
		}
	}()
	for {
		select {
		case <-ticker.C:
			select {
			case <-s.stopChan:
				return
			default:
			}
			if _, err := s.service.ProcessPendingDeliveriesContext(ctx, SystemWebhookDeliveryBatchSize); err != nil {
				kit.SugaredLogger.Error("failed to process system webhook deliveries: %v", err)
			}
		case <-s.stopChan:
			return
		}
	}
}

func (s *SystemWebhookService) SetDispatcher(dispatcher WebhookDispatcher) {
	if dispatcher != nil {
		s.dispatcher = dispatcher
	}
}

func (s *SystemWebhookService) ListChannels(filters SystemWebhookChannelFilters, page, pageSize int) (*SystemWebhookChannelListResult, error) {
	page, pageSize = normalizePage(page, pageSize)
	query := s.applyChannelFilters(s.db.Model(&models.AlertChannel{}), filters)

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, err
	}

	var items []models.AlertChannel
	if err := query.Order("sort_order ASC, created_at DESC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&items).Error; err != nil {
		return nil, err
	}
	maskWebhookChannels(items)
	return &SystemWebhookChannelListResult{Total: total, Items: items}, nil
}

func (s *SystemWebhookService) GetChannel(channelID string) (*models.AlertChannel, error) {
	var channel models.AlertChannel
	if err := s.db.Where(webhookChannelIDCondition, channelID).First(&channel).Error; err != nil {
		return nil, err
	}
	maskWebhookChannel(&channel)
	return &channel, nil
}

// OwnsChannel reports whether the channel belongs to the operator account.
func (s *SystemWebhookService) OwnsChannel(accountID, channelID string) (bool, error) {
	if accountID == "" || channelID == "" {
		return false, nil
	}
	var count int64
	err := s.db.Model(&models.AlertChannel{}).Where("channel_id = ? AND account_id = ?", channelID, accountID).Count(&count).Error
	return count > 0, err
}

// OwnsDelivery reports whether the delivery went to a channel of the operator account; the channel
// may have been deleted since.
func (s *SystemWebhookService) OwnsDelivery(accountID, deliveryID string) (bool, error) {
	if accountID == "" || deliveryID == "" {
		return false, nil
	}
	var count int64
	err := s.db.Model(&models.AlertDelivery{}).
		Where("delivery_id = ? AND channel_id IN (?)", deliveryID, s.accountChannelIDs(accountID)).Count(&count).Error
	return count > 0, err
}

// accountChannelIDs selects the IDs of every channel the account has made, deleted ones too.
func (s *SystemWebhookService) accountChannelIDs(accountID string) *gorm.DB {
	return s.db.Unscoped().Model(&models.AlertChannel{}).Select("channel_id").Where("account_id = ?", accountID)
}

func (s *SystemWebhookService) CreateChannel(channel *models.AlertChannel) error {
	if !IsSupportedWebhookProvider(channel.Provider) {
		return ErrInvalidWebhookProvider
	}
	if channel.Status == "" {
		channel.Status = models.WebhookChannelStatusActive
	}
	if channel.MinLevel == "" {
		channel.MinLevel = models.WebhookLevelWarning
	}
	if err := normalizeWebhookRetryPolicy(channel); err != nil {
		return err
	}
	return s.db.Create(channel).Error
}

func (s *SystemWebhookService) UpdateChannel(channelID string, updates WebhookChannelUpdates) (*models.AlertChannel, error) {
	var channel models.AlertChannel
	if err := s.db.Where(webhookChannelIDCondition, channelID).First(&channel).Error; err != nil {
		return nil, err
	}

	values, err := webhookChannelUpdateValues(channel, updates)
	if err != nil {
		return nil, err
	}
	if len(values) > 0 {
		if err := s.db.Model(&channel).Updates(values).Error; err != nil {
			return nil, err
		}
	}
	return s.GetChannel(channelID)
}

func webhookChannelUpdateValues(channel models.AlertChannel, updates WebhookChannelUpdates) (map[string]interface{}, error) {
	values := map[string]interface{}{}
	if err := appendWebhookChannelFieldUpdates(values, updates); err != nil {
		return nil, err
	}
	if updates.ConfigJSON != "" {
		values["config_json"] = mergeWebhookConfig(channel.ConfigJSON, updates.ConfigJSON)
	}
	if err := appendWebhookRetryPolicyUpdate(values, channel, updates); err != nil {
		return nil, err
	}
	if updates.UpdatedBy != "" {
		values["updated_by"] = updates.UpdatedBy
	}
	return values, nil
}

func appendWebhookChannelFieldUpdates(values map[string]interface{}, updates WebhookChannelUpdates) error {
	if updates.Name != nil {
		values["name"] = *updates.Name
	}
	if updates.Provider != nil {
		if !IsSupportedWebhookProvider(*updates.Provider) {
			return ErrInvalidWebhookProvider
		}
		values["provider"] = *updates.Provider
	}
	if updates.Enabled != nil {
		values["enabled"] = *updates.Enabled
	}
	if updates.Status != nil {
		values["status"] = *updates.Status
	}
	if updates.MinLevel != nil {
		values["min_level"] = *updates.MinLevel
	}
	if updates.EventTypes != nil {
		values["event_types"] = *updates.EventTypes
	}
	if updates.Description != nil {
		values["description"] = *updates.Description
	}
	return nil
}

func appendWebhookRetryPolicyUpdate(values map[string]interface{}, channel models.AlertChannel, updates WebhookChannelUpdates) error {
	if !hasWebhookRetryPolicyUpdate(updates) {
		return nil
	}
	updatedPolicy := channel
	if updates.MaxRetries != nil {
		updatedPolicy.MaxRetries = *updates.MaxRetries
	}
	if updates.RetryStrategy != nil {
		updatedPolicy.RetryStrategy = *updates.RetryStrategy
	}
	if updates.RetryIntervalSeconds != nil {
		updatedPolicy.RetryIntervalSeconds = *updates.RetryIntervalSeconds
	}
	if updates.MaxRetryDelaySeconds != nil {
		updatedPolicy.MaxRetryDelaySeconds = *updates.MaxRetryDelaySeconds
	}
	if err := normalizeWebhookRetryPolicy(&updatedPolicy); err != nil {
		return err
	}
	values["max_retries"] = updatedPolicy.MaxRetries
	values["retry_strategy"] = updatedPolicy.RetryStrategy
	values["retry_interval_seconds"] = updatedPolicy.RetryIntervalSeconds
	values["max_retry_delay_seconds"] = updatedPolicy.MaxRetryDelaySeconds
	return nil
}

func hasWebhookRetryPolicyUpdate(updates WebhookChannelUpdates) bool {
	return updates.MaxRetries != nil ||
		updates.RetryStrategy != nil ||
		updates.RetryIntervalSeconds != nil ||
		updates.MaxRetryDelaySeconds != nil
}

func (s *SystemWebhookService) DeleteChannel(channelID string) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		result := tx.Where(webhookChannelIDCondition, channelID).Delete(&models.AlertChannel{})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return tx.Model(&models.AlertDelivery{}).
			Where(webhookChannelIDCondition+" AND status IN ?", channelID, []string{
				models.AlertDeliveryStatusPending,
				models.AlertDeliveryStatusRetrying,
				models.AlertDeliveryStatusProcessing,
			}).
			Updates(webhookChannelDeletedDeliveryValues()).Error
	})
}

func (s *SystemWebhookService) SortChannels(orders []WebhookChannelSortOrder) error {
	ids, err := collectWebhookChannelSortIDs(orders)
	if err != nil {
		return err
	}

	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := ensureWebhookChannelsExist(tx, ids); err != nil {
			return err
		}
		return updateWebhookChannelSortOrders(tx, orders)
	})
}

func collectWebhookChannelSortIDs(orders []WebhookChannelSortOrder) ([]string, error) {
	ids := make([]string, 0, len(orders))
	seen := make(map[string]struct{}, len(orders))
	for _, order := range orders {
		if strings.TrimSpace(order.ID) == "" || order.SortOrder < 0 {
			return nil, ErrInvalidWebhookChannelSort
		}
		if _, exists := seen[order.ID]; exists {
			return nil, ErrInvalidWebhookChannelSort
		}
		seen[order.ID] = struct{}{}
		ids = append(ids, order.ID)
	}
	return ids, nil
}

func ensureWebhookChannelsExist(tx *gorm.DB, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	var channels []models.AlertChannel
	if err := tx.Where("channel_id IN ?", ids).Find(&channels).Error; err != nil {
		return err
	}
	if len(channels) != len(ids) {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func updateWebhookChannelSortOrders(tx *gorm.DB, orders []WebhookChannelSortOrder) error {
	for _, order := range orders {
		result := tx.Model(&models.AlertChannel{}).
			Where(webhookChannelIDCondition, order.ID).
			Update("sort_order", order.SortOrder)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return gorm.ErrRecordNotFound
		}
	}
	return nil
}

func (s *SystemWebhookService) TestChannel(channelID string, now time.Time) (SystemWebhookDispatchResult, error) {
	var channel models.AlertChannel
	if err := s.db.Where(webhookChannelIDCondition, channelID).First(&channel).Error; err != nil {
		return SystemWebhookDispatchResult{}, err
	}
	event := newSystemWebhookTestEvent(channel, now)
	result, dispatchErr := dispatchWebhook(context.Background(), s.dispatcher, channel, event)
	result.ResponseBodyExcerpt = sanitizeWebhookDiagnosticText(result.ResponseBodyExcerpt)
	payload, payloadErr := json.Marshal(event)
	if payloadErr != nil {
		return result, payloadErr
	}
	outcome := newWebhookTestDeliveryOutcome(now, dispatchErr, result)
	release, acquired := kit.TryAcquireSQLiteWriteAdmissionFor(kit.SQLiteWriteAdmissionOperationWebhookTestPersistence)
	if !acquired {
		return result, ErrSQLiteWriteAdmissionBusy
	}
	defer release()

	if err := s.persistWebhookTestDelivery(channel, event, payload, result, outcome, now); err != nil {
		return result, err
	}
	if outcome.failed {
		return result, newWebhookLocalizedError(dispatchErr, result.StatusCode)
	}
	return result, nil
}

type webhookTestDeliveryOutcome struct {
	status       string
	sentAt       *time.Time
	errorMessage string
	failed       bool
}

func newSystemWebhookTestEvent(channel models.AlertChannel, now time.Time) SystemWebhookEvent {
	return SystemWebhookEvent{
		Type:      "system.webhook_test",
		Level:     models.WebhookLevelInfo,
		Title:     "HexLM Webhook Test",
		Message:   "This is a test notification from HexLM.",
		Source:    "HexLM",
		Timestamp: now,
		Fields: map[string]string{
			"provider": channel.Provider,
		},
	}
}

func newWebhookTestDeliveryOutcome(now time.Time, dispatchErr error, result SystemWebhookDispatchResult) webhookTestDeliveryOutcome {
	outcome := webhookTestDeliveryOutcome{status: models.AlertDeliveryStatusSuccess, sentAt: &now}
	if dispatchErr == nil && result.Success {
		return outcome
	}
	outcome.status = models.AlertDeliveryStatusFailed
	outcome.sentAt = nil
	outcome.errorMessage = webhookDispatchErrorMessage(dispatchErr, result.StatusCode)
	outcome.failed = true
	return outcome
}

func (s *SystemWebhookService) persistWebhookTestDelivery(channel models.AlertChannel, event SystemWebhookEvent, payload []byte, result SystemWebhookDispatchResult, outcome webhookTestDeliveryOutcome, now time.Time) error {
	persistenceStartedAt := time.Now()
	persistenceErr := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&models.AlertDelivery{
			ChannelID:           channel.ChannelID,
			EventType:           event.Type,
			Level:               event.Level,
			Status:              outcome.status,
			PayloadJSON:         string(payload),
			Attempts:            1,
			SentAt:              outcome.sentAt,
			RequestSummary:      result.RequestSummary,
			ResponseStatus:      result.StatusCode,
			ResponseBodyExcerpt: result.ResponseBodyExcerpt,
			ErrorMessage:        outcome.errorMessage,
		}).Error; err != nil {
			return err
		}
		values := map[string]interface{}{"last_test_at": now, "last_error": outcome.errorMessage}
		return tx.Model(&channel).Updates(values).Error
	})
	kit.RecordSQLiteWriteAdmissionTransaction(kit.SQLiteWriteAdmissionOperationWebhookTestPersistence, time.Since(persistenceStartedAt))
	return persistenceErr
}

func (s *SystemWebhookService) ListDeliveries(filters SystemWebhookDeliveryFilters, page, pageSize int) (*SystemWebhookDeliveryListResult, error) {
	page, pageSize = normalizePage(page, pageSize)
	query := s.applyDeliveryFilters(s.db.Model(&models.AlertDelivery{}), filters)

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, err
	}

	var items []models.AlertDelivery
	if err := query.Order("created_at DESC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&items).Error; err != nil {
		return nil, err
	}
	maskWebhookDeliveries(items)
	return &SystemWebhookDeliveryListResult{Total: total, Items: items}, nil
}

func (s *SystemWebhookService) DeleteDeliveries(filters SystemWebhookDeliveryFilters) (int64, error) {
	query := s.applyDeliveryFilters(s.db.Model(&models.AlertDelivery{}), filters)
	result := query.Delete(&models.AlertDelivery{})
	if result.Error != nil {
		return 0, result.Error
	}
	return result.RowsAffected, nil
}

// ReplayDelivery creates a fresh pending delivery from a failed delivery while preserving the original audit record.
func (s *SystemWebhookService) ReplayDelivery(deliveryID string) (*models.AlertDelivery, error) {
	var original models.AlertDelivery
	if err := s.db.Where(webhookDeliveryIDCondition, deliveryID).First(&original).Error; err != nil {
		return nil, err
	}
	if original.Status != models.AlertDeliveryStatusFailed {
		return nil, ErrWebhookDeliveryNotReplayable
	}

	replayed := &models.AlertDelivery{
		ChannelID:   original.ChannelID,
		EventType:   original.EventType,
		Level:       original.Level,
		Status:      models.AlertDeliveryStatusPending,
		PayloadJSON: original.PayloadJSON,
	}
	if err := s.db.Create(replayed).Error; err != nil {
		return nil, err
	}
	return replayed, nil
}

func (s *SystemWebhookService) EnqueueEvent(event SystemWebhookEvent) ([]models.AlertDelivery, error) {
	if event.Timestamp.IsZero() {
		event.Timestamp = time.Now()
	}
	var channels []models.AlertChannel
	if err := s.db.Where("enabled = ? AND status = ?", true, models.WebhookChannelStatusActive).
		Find(&channels).Error; err != nil {
		return nil, err
	}

	payload, err := json.Marshal(event)
	if err != nil {
		return nil, err
	}
	deliveries := make([]models.AlertDelivery, 0, len(channels))
	for _, channel := range channels {
		if !webhookChannelMatchesEvent(channel, event) {
			continue
		}
		deliveries = append(deliveries, models.AlertDelivery{
			ChannelID:   channel.ChannelID,
			EventType:   event.Type,
			Level:       event.Level,
			Status:      models.AlertDeliveryStatusPending,
			PayloadJSON: string(payload),
		})
	}
	if len(deliveries) == 0 {
		return deliveries, nil
	}
	if err := s.db.Create(&deliveries).Error; err != nil {
		return nil, err
	}
	return deliveries, nil
}

func (s *SystemWebhookService) ProcessPendingDeliveries(limit int) ([]models.AlertDelivery, error) {
	return s.ProcessPendingDeliveriesContext(context.Background(), limit)
}

func (s *SystemWebhookService) ProcessPendingDeliveriesContext(ctx context.Context, limit int) ([]models.AlertDelivery, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	now := time.Now()
	deliveries, err := s.claimableDeliveries(now, limit)
	if err != nil {
		return nil, err
	}

	processedDeliveries := make([]models.AlertDelivery, 0, len(deliveries))
	for i := range deliveries {
		claimed, claimedByThisInstance, err := s.claimDelivery(deliveries[i], now)
		if err != nil {
			return nil, err
		}
		if !claimedByThisInstance {
			continue
		}
		processed, err := s.processDelivery(ctx, claimed, now)
		if errors.Is(err, ErrWebhookDeliveryClaimLost) {
			continue
		}
		if err != nil {
			return nil, err
		}
		processedDeliveries = append(processedDeliveries, processed)
	}
	return processedDeliveries, nil
}

func (s *SystemWebhookService) claimableDeliveries(now time.Time, limit int) ([]models.AlertDelivery, error) {
	queries := []*gorm.DB{
		s.db.Where(webhookDeliveryStatusFilter, models.AlertDeliveryStatusPending),
		s.db.Where("status = ? AND (next_retry_at IS NULL OR next_retry_at <= ?)", models.AlertDeliveryStatusRetrying, now),
		s.db.Where("status = ? AND (claim_expires_at IS NULL OR claim_expires_at <= ?)", models.AlertDeliveryStatusProcessing, now),
	}

	deliveries := make([]models.AlertDelivery, 0, len(queries)*limit)
	for _, query := range queries {
		var candidates []models.AlertDelivery
		if err := query.Order("created_at ASC").Limit(limit).Find(&candidates).Error; err != nil {
			return nil, err
		}
		deliveries = append(deliveries, candidates...)
	}

	sort.SliceStable(deliveries, func(i, j int) bool {
		return deliveries[i].CreatedAt.Before(deliveries[j].CreatedAt)
	})
	if len(deliveries) > limit {
		deliveries = deliveries[:limit]
	}
	return deliveries, nil
}

func (s *SystemWebhookService) claimDelivery(delivery models.AlertDelivery, now time.Time) (models.AlertDelivery, bool, error) {
	claimToken := uuid.NewString()
	claimExpiresAt := now.Add(SystemWebhookDeliveryClaimTTL)
	result := s.db.Model(&models.AlertDelivery{}).Where(
		"delivery_id = ? AND (status = ? OR (status = ? AND (next_retry_at IS NULL OR next_retry_at <= ?)) OR (status = ? AND (claim_expires_at IS NULL OR claim_expires_at <= ?)))",
		delivery.DeliveryID,
		models.AlertDeliveryStatusPending,
		models.AlertDeliveryStatusRetrying,
		now,
		models.AlertDeliveryStatusProcessing,
		now,
	).Updates(map[string]interface{}{
		"status":           models.AlertDeliveryStatusProcessing,
		"claim_token":      claimToken,
		"claimed_at":       now,
		"claim_expires_at": claimExpiresAt,
	})
	if result.Error != nil {
		return delivery, false, result.Error
	}
	if result.RowsAffected == 0 {
		return delivery, false, nil
	}
	delivery.Status = models.AlertDeliveryStatusProcessing
	delivery.ClaimToken = claimToken
	delivery.ClaimedAt = &now
	delivery.ClaimExpiresAt = &claimExpiresAt
	return delivery, true, nil
}

func (s *SystemWebhookService) processDelivery(ctx context.Context, delivery models.AlertDelivery, now time.Time) (models.AlertDelivery, error) {
	var channel models.AlertChannel
	if err := s.db.Where(webhookChannelIDCondition, delivery.ChannelID).First(&channel).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return s.finalizeClaimedDeliveryForDeletedChannel(delivery)
		}
		return delivery, err
	}
	event, err := parseWebhookDeliveryEvent(delivery.PayloadJSON)
	if err != nil {
		return delivery, err
	}
	result, dispatchErr := dispatchWebhook(ctx, s.dispatcher, channel, event)
	attempts := delivery.Attempts + 1

	values := map[string]interface{}{
		"attempts":              attempts,
		"request_summary":       result.RequestSummary,
		"response_status":       result.StatusCode,
		"response_body_excerpt": sanitizeWebhookDiagnosticText(result.ResponseBodyExcerpt),
		"claim_token":           "",
		"claimed_at":            nil,
		"claim_expires_at":      nil,
	}
	if dispatchErr == nil && result.Success {
		values["status"] = models.AlertDeliveryStatusSuccess
		values["sent_at"] = now
		values["next_retry_at"] = nil
		values["error_message"] = ""
	} else {
		values["error_message"] = webhookDispatchErrorMessage(dispatchErr, result.StatusCode)
		if attempts >= webhookMaxRetries(channel) {
			values["status"] = models.AlertDeliveryStatusFailed
			values["next_retry_at"] = nil
		} else {
			nextRetry := now.Add(kit.JitterDuration(webhookRetryDelay(channel, attempts), 0.20))
			values["status"] = models.AlertDeliveryStatusRetrying
			values["next_retry_at"] = &nextRetry
		}
	}
	update := s.db.Model(&models.AlertDelivery{}).Where(
		"delivery_id = ? AND status = ? AND claim_token = ?",
		delivery.DeliveryID,
		models.AlertDeliveryStatusProcessing,
		delivery.ClaimToken,
	).Updates(values)
	if update.Error != nil {
		return delivery, update.Error
	}
	if update.RowsAffected == 0 {
		return delivery, ErrWebhookDeliveryClaimLost
	}
	if err := s.db.Where(webhookDeliveryIDCondition, delivery.DeliveryID).First(&delivery).Error; err != nil {
		return delivery, err
	}
	return delivery, nil
}

func (s *SystemWebhookService) finalizeClaimedDeliveryForDeletedChannel(delivery models.AlertDelivery) (models.AlertDelivery, error) {
	update := s.db.Model(&models.AlertDelivery{}).Where(
		"delivery_id = ? AND status = ? AND claim_token = ?",
		delivery.DeliveryID,
		models.AlertDeliveryStatusProcessing,
		delivery.ClaimToken,
	).Updates(webhookChannelDeletedDeliveryValues())
	if update.Error != nil {
		return delivery, update.Error
	}
	if update.RowsAffected == 0 {
		return delivery, ErrWebhookDeliveryClaimLost
	}
	if err := s.db.Where(webhookDeliveryIDCondition, delivery.DeliveryID).First(&delivery).Error; err != nil {
		return delivery, err
	}
	return delivery, nil
}

func webhookChannelDeletedDeliveryValues() map[string]interface{} {
	return map[string]interface{}{
		"status":           models.AlertDeliveryStatusFailed,
		"next_retry_at":    nil,
		"claim_token":      "",
		"claimed_at":       nil,
		"claim_expires_at": nil,
		"error_message":    webhookChannelDeletedMessage,
	}
}

func (s *SystemWebhookService) applyChannelFilters(query *gorm.DB, filters SystemWebhookChannelFilters) *gorm.DB {
	if filters.AccountID != "" {
		query = query.Where("account_id = ?", filters.AccountID)
	}
	if filters.Provider != "" && filters.Provider != "all" {
		query = query.Where("provider = ?", filters.Provider)
	}
	if filters.Enabled != nil {
		query = query.Where("enabled = ?", *filters.Enabled)
	}
	if filters.Status != "" && filters.Status != "all" {
		query = query.Where(webhookDeliveryStatusFilter, filters.Status)
	}
	return query
}

func (s *SystemWebhookService) applyDeliveryFilters(query *gorm.DB, filters SystemWebhookDeliveryFilters) *gorm.DB {
	if filters.AccountID != "" {
		query = query.Where("channel_id IN (?)", s.accountChannelIDs(filters.AccountID))
	}
	if filters.ChannelID != "" {
		query = query.Where(webhookChannelIDCondition, filters.ChannelID)
	}
	if filters.Status != "" && filters.Status != "all" {
		query = query.Where(webhookDeliveryStatusFilter, filters.Status)
	}
	if filters.EventType != "" {
		query = query.Where("event_type = ?", filters.EventType)
	}
	if filters.Level != "" && filters.Level != "all" {
		query = query.Where("level = ?", filters.Level)
	}
	return query
}

func IsSupportedWebhookProvider(provider string) bool {
	switch provider {
	case models.WebhookProviderGeneric, models.WebhookProviderTelegram, models.WebhookProviderDingTalk,
		models.WebhookProviderWeCom, models.WebhookProviderFeishu, models.WebhookProviderDiscord, models.WebhookProviderBark,
		models.WebhookProviderSlack, models.WebhookProviderTeams, models.WebhookProviderMatrix:
		return true
	default:
		return false
	}
}

func webhookChannelMatchesEvent(channel models.AlertChannel, event SystemWebhookEvent) bool {
	return webhookLevelAllowed(channel.MinLevel, event.Level) && webhookEventTypeAllowed(channel.EventTypes, event.Type)
}

func webhookLevelAllowed(minLevel, eventLevel string) bool {
	return webhookLevelRank(eventLevel) >= webhookLevelRank(minLevel)
}

func webhookLevelRank(level string) int {
	switch level {
	case models.WebhookLevelCritical:
		return 3
	case models.WebhookLevelWarning:
		return 2
	case models.WebhookLevelInfo, "":
		return 1
	default:
		return 0
	}
}

func webhookEventTypeAllowed(raw, eventType string) bool {
	if raw == "" || raw == "[]" || raw == "null" {
		return true
	}
	var eventTypes []string
	if err := json.Unmarshal([]byte(raw), &eventTypes); err != nil {
		return false
	}
	if len(eventTypes) == 0 {
		return true
	}
	for _, allowed := range eventTypes {
		if allowed == eventType || allowed == "*" {
			return true
		}
	}
	return false
}

func parseWebhookDeliveryEvent(raw string) (SystemWebhookEvent, error) {
	var event SystemWebhookEvent
	if err := json.Unmarshal([]byte(raw), &event); err != nil {
		return event, err
	}
	return event, nil
}

func webhookMaxRetries(channel models.AlertChannel) int {
	if channel.MaxRetries <= 0 {
		return MaxWebhookDeliveryAttempts
	}
	return channel.MaxRetries
}

func webhookRetryDelay(channel models.AlertChannel, attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	baseSeconds := channel.RetryIntervalSeconds
	if baseSeconds <= 0 {
		baseSeconds = 60
	}
	delay := time.Duration(baseSeconds) * time.Second
	multiplier := webhookRetryMultiplier(channel.RetryStrategy, attempt)
	// Apply the configured cap before multiplying so large, valid policy
	// values cannot overflow time.Duration and schedule a negative retry.
	if channel.MaxRetryDelaySeconds > 0 {
		maxDelay := time.Duration(channel.MaxRetryDelaySeconds) * time.Second
		if multiplier > int64(maxDelay/delay) {
			return maxDelay
		}
	} else if multiplier > int64((time.Duration(1<<63-1))/delay) {
		return time.Duration(1<<63 - 1)
	}
	return delay * time.Duration(multiplier)
}

func webhookRetryMultiplier(strategy string, attempt int) int64 {
	if attempt < 1 {
		attempt = 1
	}
	switch strategy {
	case webhookRetryStrategyFixed:
		return 1
	case webhookRetryStrategyExponential:
		multiplier := int64(1)
		for i := 1; i < attempt; i++ {
			if multiplier > maxWebhookRetryMultiplier/2 {
				return maxWebhookRetryMultiplier
			}
			multiplier *= 2
		}
		return multiplier
	default:
		value := int64(attempt)
		if value > maxWebhookRetryMultiplier/value {
			return maxWebhookRetryMultiplier
		}
		return value * value
	}
}

func normalizeWebhookRetryPolicy(channel *models.AlertChannel) error {
	if channel.MaxRetries == 0 {
		channel.MaxRetries = MaxWebhookDeliveryAttempts
	}
	if channel.MaxRetries < 1 || channel.MaxRetries > maxWebhookDeliveryAttempts {
		return ErrInvalidWebhookRetryPolicy
	}
	if channel.RetryStrategy == "" {
		channel.RetryStrategy = webhookRetryStrategyQuadratic
	}
	switch channel.RetryStrategy {
	case webhookRetryStrategyQuadratic, webhookRetryStrategyFixed, webhookRetryStrategyExponential:
	default:
		return ErrInvalidWebhookRetryPolicy
	}
	if channel.RetryIntervalSeconds == 0 {
		channel.RetryIntervalSeconds = 60
	}
	if channel.RetryIntervalSeconds < 1 || channel.RetryIntervalSeconds > maxWebhookRetryIntervalSeconds {
		return ErrInvalidWebhookRetryPolicy
	}
	if channel.MaxRetryDelaySeconds < 0 || channel.MaxRetryDelaySeconds > maxWebhookRetryDelaySeconds {
		return ErrInvalidWebhookRetryPolicy
	}
	return nil
}

func webhookDispatchErrorMessage(err error, statusCode int) string {
	if err == nil {
		if statusCode >= http.StatusBadRequest {
			return webhookHTTPStatusErrorMessage(statusCode)
		}
		return "渠道投递失败，请检查渠道配置。"
	}
	return webhookLocalizedErrorMessage(err, statusCode)
}

func normalizePage(page, pageSize int) (int, int) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	return page, pageSize
}

func maskWebhookChannels(items []models.AlertChannel) {
	for i := range items {
		maskWebhookChannel(&items[i])
	}
}

func maskWebhookChannel(channel *models.AlertChannel) {
	channel.ConfigJSON = maskWebhookConfig(channel.ConfigJSON)
	channel.LastError = webhookStoredErrorMessage(channel.LastError, 0)
}

func maskWebhookDeliveries(items []models.AlertDelivery) {
	for index := range items {
		items[index].RequestSummary = sanitizeWebhookRequestSummary(items[index].RequestSummary)
		items[index].ResponseBodyExcerpt = sanitizeWebhookDiagnosticText(items[index].ResponseBodyExcerpt)
		items[index].ErrorMessage = webhookStoredErrorMessage(items[index].ErrorMessage, items[index].ResponseStatus)
	}
}

func maskWebhookConfig(config string) string {
	var data map[string]interface{}
	if err := json.Unmarshal([]byte(config), &data); err != nil {
		return config
	}
	for key, value := range data {
		if isWebhookHeadersKey(key) {
			data[key] = maskWebhookHeaderConfigValue(value)
			continue
		}
		if isWebhookSecretKey(key) {
			if text, ok := value.(string); ok {
				if isWebhookURLKey(key) {
					data[key] = maskWebhookURLValue(text)
				} else {
					data[key] = maskSecretValue(text)
				}
			}
		}
	}
	out, err := json.Marshal(data)
	if err != nil {
		return config
	}
	return string(out)
}

func mergeWebhookConfig(current, incoming string) string {
	var currentData map[string]interface{}
	var incomingData map[string]interface{}
	if err := json.Unmarshal([]byte(current), &currentData); err != nil || currentData == nil {
		currentData = map[string]interface{}{}
	}
	if err := json.Unmarshal([]byte(incoming), &incomingData); err != nil {
		return incoming
	}
	for key, value := range incomingData {
		if isWebhookHeadersKey(key) {
			currentData[key] = mergeWebhookHeaderConfigValue(currentData[key], value)
			continue
		}
		if text, ok := value.(string); ok && isWebhookSecretKey(key) && isMaskedSecretValue(text) {
			continue
		}
		currentData[key] = value
	}
	out, err := json.Marshal(currentData)
	if err != nil {
		return incoming
	}
	return string(out)
}

func isWebhookHeadersKey(key string) bool {
	normalized := strings.ToLower(key)
	return normalized == "headers" || normalized == "headers_json" || normalized == "headersjson"
}

func maskWebhookHeaderConfigValue(value interface{}) interface{} {
	switch typed := value.(type) {
	case string:
		return maskWebhookHeaderJSONString(typed)
	case map[string]interface{}:
		return maskWebhookHeaderMap(typed)
	default:
		return value
	}
}

func maskWebhookHeaderJSONString(value string) string {
	var headers map[string]interface{}
	if err := json.Unmarshal([]byte(value), &headers); err != nil {
		return value
	}
	out, err := json.Marshal(maskWebhookHeaderMap(headers))
	if err != nil {
		return value
	}
	return string(out)
}

func maskWebhookHeaderMap(headers map[string]interface{}) map[string]interface{} {
	masked := make(map[string]interface{}, len(headers))
	for key, value := range headers {
		masked[key] = maskWebhookHeaderValue(key, value)
	}
	return masked
}

func maskWebhookHeaderValue(key string, value interface{}) interface{} {
	if !isWebhookSecretHeaderKey(key) {
		return value
	}
	text, ok := value.(string)
	if !ok {
		return value
	}
	return maskSecretValue(text)
}

func mergeWebhookHeaderConfigValue(current, incoming interface{}) interface{} {
	currentHeaders, currentOK := parseWebhookHeaderConfigValue(current)
	incomingHeaders, incomingOK := parseWebhookHeaderConfigValue(incoming)
	if !incomingOK {
		return incoming
	}
	if !currentOK {
		currentHeaders = map[string]interface{}{}
	}
	for key, value := range incomingHeaders {
		if text, ok := value.(string); ok && isWebhookSecretHeaderKey(key) && isMaskedSecretValue(text) {
			continue
		}
		currentHeaders[key] = value
	}
	if _, ok := incoming.(string); ok {
		out, err := json.Marshal(currentHeaders)
		if err != nil {
			return incoming
		}
		return string(out)
	}
	return currentHeaders
}

func parseWebhookHeaderConfigValue(value interface{}) (map[string]interface{}, bool) {
	switch typed := value.(type) {
	case string:
		var headers map[string]interface{}
		if err := json.Unmarshal([]byte(typed), &headers); err != nil {
			return nil, false
		}
		return headers, true
	case map[string]interface{}:
		return typed, true
	}
	return nil, false
}

func isWebhookSecretHeaderKey(key string) bool {
	normalized := strings.ToLower(key)
	return normalized == "authorization" ||
		normalized == "proxy-authorization" ||
		strings.Contains(normalized, "token") ||
		strings.Contains(normalized, "secret") ||
		strings.Contains(normalized, "api-key") ||
		strings.Contains(normalized, "apikey")
}

func isWebhookSecretKey(key string) bool {
	normalized := strings.ToLower(key)
	return strings.Contains(normalized, "secret") ||
		strings.Contains(normalized, "token") ||
		strings.Contains(normalized, "key") ||
		strings.Contains(normalized, "url")
}

func isWebhookURLKey(key string) bool {
	return strings.Contains(strings.ToLower(key), "url")
}

func maskWebhookURLValue(value string) string {
	if value == "" {
		return ""
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return maskSecretValue(value)
	}
	origin := parsed.Scheme + "://" + parsed.Host
	if parsed.Path == "" && parsed.RawQuery == "" && parsed.Fragment == "" {
		return origin
	}
	secretPart := strings.TrimPrefix(value, origin+"/")
	if secretPart == value {
		secretPart = strings.TrimPrefix(value, origin)
	}
	return origin + "/" + strings.Repeat("*", len([]rune(secretPart)))
}

func maskSecretValue(value string) string {
	if value == "" {
		return ""
	}
	runes := []rune(value)
	if len(runes) <= 4 {
		return "****"
	}
	return string(runes[:2]) + "****" + string(runes[len(runes)-2:])
}

func isMaskedSecretValue(value string) bool {
	return strings.Contains(value, "****")
}
