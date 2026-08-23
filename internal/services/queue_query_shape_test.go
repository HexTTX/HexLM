/******************************************************************************
 *  File: internal/services/queue_query_shape_test.go
 *  Description: Unit tests for queue_query_shape module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-26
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
	"strings"
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func TestQueueClaimQueriesUseCompositeIndexes(t *testing.T) {
	webhookDB := setupSystemWebhookServiceTestDB(t)
	var webhookPlan []struct{ Detail string }
	require.NoError(t, webhookDB.Raw(
		"EXPLAIN QUERY PLAN SELECT * FROM webhook_deliveries WHERE status = ? ORDER BY created_at ASC LIMIT 20",
		models.WebhookDeliveryStatusPending,
	).Scan(&webhookPlan).Error)
	assertQueueQueryPlanUsesIndex(t, webhookPlan, "idx_webhook_deliveries_status_created_at")

	refundDB := setupRefundRetryTestDB(t)
	var refundPlan []struct{ Detail string }
	require.NoError(t, refundDB.Raw(
		"EXPLAIN QUERY PLAN SELECT * FROM refunds WHERE status = ? AND next_retry_at <= ? AND retry_count < max_retry ORDER BY next_retry_at ASC LIMIT 50",
		models.RefundStatusFailed,
		time.Now(),
	).Scan(&refundPlan).Error)
	assertQueueQueryPlanUsesIndex(t, refundPlan, "idx_refunds_status_next_retry_at")
}

func assertQueueQueryPlanUsesIndex(t *testing.T, plan []struct{ Detail string }, index string) {
	t.Helper()
	details := make([]string, 0, len(plan))
	for _, row := range plan {
		details = append(details, row.Detail)
	}
	queryPlan := strings.Join(details, " ")
	require.Contains(t, queryPlan, index)
	require.NotContains(t, queryPlan, "USE TEMP B-TREE FOR ORDER BY")
}
