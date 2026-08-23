/******************************************************************************
 *  File: internal/bootstrap/routes_agent_diagnostics_test.go
 *  Description: Unit tests for routes_agent_diagnostics module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-19
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package bootstrap

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupAgentDiagnosticRoutes(t *testing.T) (*gin.Engine, string) {
	t.Helper()
	setupAccessBoundaryRouteTest(t)

	oldDB := core.DB
	oldCache := core.Cache
	core.Cache = nil

	db, err := gorm.Open(sqlite.Open("file:"+strings.NewReplacer("/", "_", " ", "_").Replace(t.Name())+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.Agent{}))
	require.NoError(t, db.Create(&models.Agent{
		AgentID:  "agent-diagnostic-boundary",
		UserID:   "owner-diagnostic-boundary",
		Name:     "Diagnostic Boundary Agent",
		Username: "diagnostic_agent",
		Status:   models.AgentStatusActive,
	}).Error)
	core.DB = db

	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
		core.DB = oldDB
		core.Cache = oldCache
	})

	token, err := kit.GenerateToken("agent-diagnostic-boundary", "diagnostic_agent", models.UserRoleAgent)
	require.NoError(t, err)

	router := gin.New()
	registerAgentRoutes(router)
	return router, token
}

func performAgentDiagnosticRequest(router http.Handler, path, token, remoteAddr string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	req.RemoteAddr = remoteAddr
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestAgentDiagnosticRoutesExposeOnlyPortalAvailability(t *testing.T) {
	router, token := setupAgentDiagnosticRoutes(t)

	for _, tc := range []struct {
		path string
		want map[string]any
	}{
		{
			path: "/api/v1/agent/system/status",
			want: map[string]any{
				"services": []any{map[string]any{
					"id": "agent_portal", "name": "代理门户", "status": "operational",
				}},
			},
		},
		{
			path: "/api/v1/agent/system/metrics",
			want: map[string]any{
				"metrics": []any{},
			},
		},
		{
			path: "/api/v1/agent/system/services",
			want: map[string]any{
				"services": []any{map[string]any{
					"id": "agent_portal", "name": "代理门户", "status": "operational",
				}},
			},
		},
	} {
		t.Run(tc.path, func(t *testing.T) {
			rec := performAgentDiagnosticRequest(router, tc.path, token, "192.0.2.80:1234")
			require.Equal(t, http.StatusOK, rec.Code)

			body := map[string]any{}
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
			require.Equal(t, tc.want, body)
		})
	}
}

func TestAgentDiagnosticRoutesRateLimitAuthenticatedAgents(t *testing.T) {
	router, token := setupAgentDiagnosticRoutes(t)

	for i := 0; i < 6; i++ {
		rec := performAgentDiagnosticRequest(router, "/api/v1/agent/system/services", token, "192.0.2.81:1234")
		require.Equal(t, http.StatusOK, rec.Code, "request %d should remain within the burst", i+1)
	}

	rec := performAgentDiagnosticRequest(router, "/api/v1/agent/system/services", token, "192.0.2.81:1234")
	require.Equal(t, http.StatusTooManyRequests, rec.Code)
}

func TestAgentDiagnosticRoutesFailClosedWhenTheLimiterIsUnavailable(t *testing.T) {
	router, token := setupAgentDiagnosticRoutes(t)
	kit.SetGlobalRateLimiter(nil)

	rec := performAgentDiagnosticRequest(router, "/api/v1/agent/system/services", token, "192.0.2.82:1234")
	require.Equal(t, http.StatusTooManyRequests, rec.Code)
	require.Contains(t, rec.Body.String(), "限流")
}
