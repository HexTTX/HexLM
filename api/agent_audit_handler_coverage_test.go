/******************************************************************************
 *  File: api/agent_audit_handler_coverage_test.go
 *  Description: Supplementary coverage tests for agent_audit_handler
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-26
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package api

import (
	"net/http"
	"testing"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupAgentAuditHandlerCoverageTest(t *testing.T) *gorm.DB {
	t.Helper()
	oldDB := core.DB
	oldLogger := kit.Logger
	oldSugaredLogger := kit.SugaredLogger
	oldMode := gin.Mode()
	gin.SetMode(gin.TestMode)
	require.NoError(t, kit.InitLogger("", "error", false))
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.AgentAuditRecord{}, &models.OperationLog{}, &models.RedeemCode{}, &models.Credential{}))
	core.DB = db
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
		core.DB = oldDB
		kit.Logger = oldLogger
		kit.SugaredLogger = oldSugaredLogger
		gin.SetMode(oldMode)
	})
	return db
}

func TestAgentAuditHandlersListStatsDetailAndSync(t *testing.T) {
	db := setupAgentAuditHandlerCoverageTest(t)
	ownerID := "audit-handler-owner"
	usedAt := time.Date(2026, 8, 26, 9, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&models.AgentAuditRecord{
		RecordID: "audit-handler-unused", UserID: ownerID, AppID: "audit-app", AgentID: "audit-agent",
		CardID: "audit-card-unused", CardCode: "UNUSED-CARD", AgentName: "Agent", SupplyOrder: "SUP-1",
		FetchTime: usedAt.Add(-time.Hour), Status: models.AuditRecordStatusUnused,
	}).Error)
	require.NoError(t, db.Create(&models.AgentAuditRecord{
		RecordID: "audit-handler-used", UserID: ownerID, AppID: "audit-app", AgentID: "audit-agent",
		CardID: "audit-card-used", CardCode: "USED-CARD", AgentName: "Agent", FetchTime: usedAt,
		Status: models.AuditRecordStatusUsed,
	}).Error)
	usedBy, userName := "end-user-handler", "handler-user"
	require.NoError(t, db.Create(&models.Credential{CredentialID: "credential-handler", AppID: "audit-app", EndUserID: usedBy, UserName: &userName, CreatedAt: usedAt, UpdatedAt: usedAt}).Error)
	require.NoError(t, db.Create(&models.RedeemCode{
		RedeemCodeID: "audit-card-unused", PurchaseID: "audit-purchase", AppID: "audit-app", CodeHash: "audit-card-hash", Kind: models.RedeemCodeKindPaid,
		CreatedAt: usedAt.Add(-time.Hour), ExpiresAt: usedAt.Add(24 * time.Hour), RedeemedByEndUserID: &usedBy, RedeemedAt: &usedAt,
	}).Error)

	withOwner := func(c *gin.Context, _ *http.Request) { c.Set("user_id", ownerID) }
	response := invokeJSONHandler(t, GetAgentAuditRecords, http.MethodGet,
		"/api/agents/audit/records?app_id=audit-app&status=unused&keyword=UNUSED&page=0&page_size=200", nil, withOwner)
	require.Equal(t, http.StatusOK, response.Code)
	list := decodeJSONBody(t, response)
	require.Equal(t, float64(1), list["total"])
	require.Len(t, list["items"], 1)

	response = invokeJSONHandler(t, GetAgentAuditStats, http.MethodGet, "/api/agents/audit/records/stats?app_id=audit-app", nil, withOwner)
	require.Equal(t, http.StatusOK, response.Code)
	stats := decodeJSONBody(t, response)
	require.Equal(t, float64(2), stats["total"])
	require.Equal(t, float64(1), stats["used"])

	response = invokeJSONHandler(t, GetAgentAuditRecord, http.MethodGet, "/api/agents/audit/records/audit-handler-used", nil, func(c *gin.Context, req *http.Request) {
		withOwner(c, req)
		c.Params = gin.Params{{Key: "id", Value: "audit-handler-used"}}
	})
	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, "audit-handler-used", decodeJSONBody(t, response)["id"])
	response = invokeJSONHandler(t, GetAgentAuditRecord, http.MethodGet, "/api/agents/audit/records/missing", nil, func(c *gin.Context, req *http.Request) {
		withOwner(c, req)
		c.Params = gin.Params{{Key: "id", Value: "missing"}}
	})
	require.Equal(t, http.StatusNotFound, response.Code)

	response = invokeJSONHandler(t, SyncAuditRecordStatus, http.MethodPost, "/api/agents/audit/records/sync", nil, withOwner)
	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, float64(1), decodeJSONBody(t, response)["updated"])
	var synced models.AgentAuditRecord
	require.NoError(t, db.First(&synced, "record_id = ?", "audit-handler-unused").Error)
	require.Equal(t, models.AuditRecordStatusUsed, synced.Status)
	require.Equal(t, "handler-user", synced.UseUser)
}

func TestGetAgentAuditRecordsRejectsInvalidDateRange(t *testing.T) {
	setupAgentAuditHandlerCoverageTest(t)
	response := invokeJSONHandler(t, GetAgentAuditRecords, http.MethodGet, "/api/agents/audit/records?start_date=bad-date", nil,
		func(c *gin.Context, _ *http.Request) { c.Set("user_id", "audit-owner") })
	require.Equal(t, http.StatusBadRequest, response.Code)
}
