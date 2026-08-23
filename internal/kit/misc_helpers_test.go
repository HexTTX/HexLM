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
	"go.uber.org/zap"
)

func TestAgentWriteRateLimitRegistry(t *testing.T) {
	limit, ok := AgentWriteRateLimitFor("agent.card.create")
	require.True(t, ok)
	require.Equal(t, 3*time.Second, limit.Interval)
	require.Equal(t, 40, limit.Burst)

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

func TestAppendContextStringSkipsMissingOrNonStringValues(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(w)
	ctx.Request = &http.Request{}

	// Missing key returns the fields unchanged.
	fields := []zap.Field{zap.String("event", "x")}
	require.Equal(t, fields, appendContextString(fields, ctx, "user_id"))

	// A non-string value is skipped.
	ctx.Set("app_id", 123)
	require.Equal(t, fields, appendContextString(append([]zap.Field{}, fields...), ctx, "app_id"))

	// A string value is appended.
	ctx.Set("app_id", "app-1")
	out := appendContextString(append([]zap.Field{}, fields...), ctx, "app_id")
	require.Len(t, out, 2)
	require.Equal(t, "app-1", out[1].String)
}

type ginRequestForTest struct{}

func (*ginRequestForTest) UserAgent() string     { return "test-agent" }
func (*ginRequestForTest) RemoteAddr() string    { return "127.0.0.1:0" }
func (*ginRequestForTest) Context() *gin.Context { return nil }
func (*ginRequestForTest) Method() string        { return "GET" }
func (*ginRequestForTest) URL() *struct{ Path string } {
	return &struct{ Path string }{Path: "/x"}
}