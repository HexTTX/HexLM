/******************************************************************************
 *  File: internal/services/system_webhook_coverage_test.go
 *  Description: Supplementary coverage tests for system_webhook
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-24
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
	"errors"
	"strings"
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func TestWebhookChannelPolicyHelpersCoverValidationAndRetryStrategies(t *testing.T) {
	valid := models.WebhookChannel{}
	require.NoError(t, normalizeWebhookRetryPolicy(&valid))
	require.Equal(t, MaxWebhookDeliveryAttempts, valid.MaxRetries)
	require.Equal(t, webhookRetryStrategyQuadratic, valid.RetryStrategy)
	require.Equal(t, 60, valid.RetryIntervalSeconds)

	invalidPolicies := []models.WebhookChannel{
		{MaxRetries: -1},
		{MaxRetries: maxWebhookDeliveryAttempts + 1},
		{RetryStrategy: "unknown"},
		{RetryIntervalSeconds: -1},
		{RetryIntervalSeconds: maxWebhookRetryIntervalSeconds + 1},
		{MaxRetryDelaySeconds: -1},
		{MaxRetryDelaySeconds: maxWebhookRetryDelaySeconds + 1},
	}
	for _, channel := range invalidPolicies {
		require.ErrorIs(t, normalizeWebhookRetryPolicy(&channel), ErrInvalidWebhookRetryPolicy)
	}

	require.Equal(t, int64(1), webhookRetryMultiplier(webhookRetryStrategyFixed, 0))
	require.Equal(t, int64(8), webhookRetryMultiplier(webhookRetryStrategyExponential, 4))
	require.Equal(t, int64(9), webhookRetryMultiplier(webhookRetryStrategyQuadratic, 3))
	require.Equal(t, int64(1<<62), webhookRetryMultiplier(webhookRetryStrategyExponential, 63))
	require.Equal(t, 2*time.Second, webhookRetryDelay(models.WebhookChannel{RetryIntervalSeconds: 2, RetryStrategy: webhookRetryStrategyFixed}, 0))
	require.Equal(t, 5*time.Second, webhookRetryDelay(models.WebhookChannel{RetryIntervalSeconds: 2, RetryStrategy: webhookRetryStrategyQuadratic, MaxRetryDelaySeconds: 5}, 3))
	require.Equal(t, MaxWebhookDeliveryAttempts, webhookMaxRetries(models.WebhookChannel{}))
	require.Equal(t, 4, webhookMaxRetries(models.WebhookChannel{MaxRetries: 4}))
}

func TestWebhookEventFiltersAndDispatchRespectContext(t *testing.T) {
	channel := models.WebhookChannel{MinLevel: models.WebhookLevelWarning, EventTypes: `["order.created", "*"]`}
	require.True(t, webhookChannelMatchesEvent(channel, SystemWebhookEvent{Type: "user.login", Level: models.WebhookLevelCritical}))
	require.False(t, webhookChannelMatchesEvent(channel, SystemWebhookEvent{Type: "user.login", Level: models.WebhookLevelInfo}))
	require.True(t, webhookEventTypeAllowed("", "any"))
	require.True(t, webhookEventTypeAllowed("[]", "any"))
	require.True(t, webhookEventTypeAllowed("null", "any"))
	require.True(t, webhookEventTypeAllowed(`["order.created"]`, "order.created"))
	require.False(t, webhookEventTypeAllowed(`["order.created"]`, "user.login"))
	require.False(t, webhookEventTypeAllowed("not-json", "user.login"))
	require.Equal(t, 0, webhookLevelRank("unsupported"))
	require.Equal(t, models.WebhookLevelCritical, SystemWebhookEvent{Level: models.WebhookLevelCritical}.Level)

	dispatched := false
	dispatcher := webhookDispatchFunc(func(models.WebhookChannel, SystemWebhookEvent) (SystemWebhookDispatchResult, error) {
		dispatched = true
		return SystemWebhookDispatchResult{Success: true}, nil
	})
	_, err := dispatchWebhook(context.Background(), dispatcher, channel, SystemWebhookEvent{Type: "order.created"})
	require.NoError(t, err)
	require.True(t, dispatched)
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = dispatchWebhook(canceled, dispatcher, channel, SystemWebhookEvent{})
	require.ErrorIs(t, err, context.Canceled)
}

func TestWebhookConfigMaskingAndMergingPreserveSecrets(t *testing.T) {
	masked := maskWebhookConfig(`{"url":"https://hooks.example.test/secret/path","token":"top-secret","headers":{"Authorization":"Bearer hidden","X-Trace":"visible"}}`)
	require.NotContains(t, masked, "top-secret")
	require.NotContains(t, masked, "Bearer hidden")
	require.Contains(t, masked, "hooks.example.test")
	require.Equal(t, "invalid", maskWebhookConfig("invalid"))

	merged := mergeWebhookConfig(`{"token":"keep-me","headers":{"Authorization":"Bearer real","X-Trace":"old"}}`, `{"token":"****","headers":{"Authorization":"****","X-Trace":"new"}}`)
	require.Contains(t, merged, "keep-me")
	require.Contains(t, merged, "Bearer real")
	require.Contains(t, merged, "new")
	newConfig := mergeWebhookConfig("invalid", `{"token":"fresh"}`)
	require.Contains(t, newConfig, "fresh")

	require.Equal(t, "ab****yz", maskSecretValue("absecretxyz"))
	require.Equal(t, "****", maskSecretValue("abc"))
	require.Equal(t, "https://example.test/******", maskWebhookURLValue("https://example.test/secret"))
	require.Equal(t, "no****rl", maskWebhookURLValue("not a url"))
	require.True(t, isWebhookSecretHeaderKey("X-Api-Key"))
	require.False(t, isWebhookSecretHeaderKey("X-Trace"))
	require.True(t, isMaskedSecretValue("ab****yz"))
}

func TestWebhookDeliveryEventParsingAndMessages(t *testing.T) {
	event, err := parseWebhookDeliveryEvent(`{"event_type":"order.created","level":"info"}`)
	require.NoError(t, err)
	require.Equal(t, "order.created", event.Type)
	_, err = parseWebhookDeliveryEvent("not-json")
	require.Error(t, err)
	require.Equal(t, "渠道投递失败，请检查渠道配置。", webhookDispatchErrorMessage(nil, 0))
	require.NotEmpty(t, webhookDispatchErrorMessage(nil, 500))
	require.NotEmpty(t, webhookDispatchErrorMessage(errors.New("boom"), 500))
	require.Equal(t, "https://example.test", maskWebhookURLValue("https://example.test"))
	require.True(t, IsSupportedWebhookProvider(models.WebhookProviderGeneric))
	require.False(t, IsSupportedWebhookProvider(strings.Repeat("x", 10)))
}
