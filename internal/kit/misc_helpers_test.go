/******************************************************************************
 *  File: internal/kit/misc_helpers_test.go
 *  Description: Unit tests for misc_helpers module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-23
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package kit

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestAgentWriteRateLimitRegistry(t *testing.T) {
	limit, ok := AgentWriteRateLimitFor("agent.card.issue_trial")
	require.True(t, ok)
	require.Equal(t, 10*time.Second, limit.Interval)
	require.Equal(t, 10, limit.Burst)

	_, ok = AgentWriteRateLimitFor("agent.card.unknown")
	require.False(t, ok)
}

func TestShopSensitiveResponseHelpersRespectNilContext(t *testing.T) {
	// Nil context guards must not panic.
	SetShopSensitiveResponseHeaders(nil)
	ShopSensitiveJSON(nil, 200, "payload")
}

func TestShopSensitiveResponseHeadersSetOnContext(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(w)
	ctx.Request = &http.Request{}
	SetShopSensitiveResponseHeaders(ctx)
	require.Equal(t, ShopSensitiveCacheControl, ctx.Writer.Header().Get("Cache-Control"))
	require.Equal(t, ShopSensitivePragma, ctx.Writer.Header().Get("Pragma"))
	require.Equal(t, ShopSensitiveReferrerPolicy, ctx.Writer.Header().Get("Referrer-Policy"))
}
