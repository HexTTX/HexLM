/******************************************************************************
 *  File: api/api007_agent_audit_export_test.go
 *  Description: Unit tests for api007_agent_audit_export module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-22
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
	"encoding/json"
	"fmt"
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

type api007AgentAuditExportResponse struct {
	Count     int  `json:"count"`
	Limit     int  `json:"limit"`
	Truncated bool `json:"truncated"`
	Records   []struct {
		CardCode string `json:"card_code"`
	} `json:"records"`
}

func setupAPI007AgentAuditExportTestEnv(t *testing.T) *gorm.DB {
	t.Helper()

	oldDB := core.DB
	oldLogger := kit.Logger
	oldSugaredLogger := kit.SugaredLogger
	oldGinMode := gin.Mode()

	gin.SetMode(gin.TestMode)
	require.NoError(t, kit.InitLogger("", "error", false))

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.AgentAuditRecord{}, &models.OperationLog{}))
	core.DB = db

	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
		core.DB = oldDB
		kit.Logger = oldLogger
		kit.SugaredLogger = oldSugaredLogger
		gin.SetMode(oldGinMode)
	})

	return db
}

func withAPI007AgentAuditOwner(userID string) func(*gin.Context, *http.Request) {
	return func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", userID)
	}
}

func decodeAPI007AgentAuditExport(t *testing.T, responseBody []byte) api007AgentAuditExportResponse {
	t.Helper()

	var payload api007AgentAuditExportResponse
	require.NoError(t, json.Unmarshal(responseBody, &payload))
	return payload
}

func TestAPI007AgentAuditExportMasksCredentialsAndReportsMetadata(t *testing.T) {
	db := setupAPI007AgentAuditExportTestEnv(t)
	require.NoError(t, db.Create(&models.AgentAuditRecord{
		RecordID:  "api007-single-record",
		UserID:    "api007-owner",
		AppID:     "api007-app",
		AgentID:   "api007-agent",
		CardID:    "api007-card",
		CardCode:  "CARD-CODE-1234",
		Status:    models.AuditRecordStatusUnused,
		FetchTime: time.Date(2026, 7, 22, 10, 0, 0, 0, time.UTC),
	}).Error)

	response := invokeJSONHandler(t, ExportAgentAuditRecords, http.MethodGet, "/api/agents/audit/export?app_id=api007-app&agent_id=api007-agent&status=unused", nil, withAPI007AgentAuditOwner("api007-owner"))
	require.Equal(t, http.StatusOK, response.Code)
	require.NotContains(t, response.Body.String(), "CARD-CODE-1234")
	require.Contains(t, response.Body.String(), kit.MaskCardCredential("CARD-CODE-1234"))

	payload := decodeAPI007AgentAuditExport(t, response.Body.Bytes())
	require.Equal(t, 1, payload.Count)
	require.Equal(t, 10000, payload.Limit)
	require.False(t, payload.Truncated)
	require.Len(t, payload.Records, 1)
	require.Equal(t, kit.MaskCardCredential("CARD-CODE-1234"), payload.Records[0].CardCode)

	var log models.OperationLog
	require.NoError(t, db.Where("module = ? AND action = ?", "agent_audit", "export").First(&log).Error)
	require.Contains(t, log.Detail, "截断: false")
	require.NotContains(t, log.Detail, "CARD-CODE-1234")
}

func TestAPI007AgentAuditExportMarksTruncatedResults(t *testing.T) {
	db := setupAPI007AgentAuditExportTestEnv(t)
	now := time.Date(2026, 7, 22, 10, 0, 0, 0, time.UTC)
	records := make([]models.AgentAuditRecord, 10001)
	for i := range records {
		records[i] = models.AgentAuditRecord{
			RecordID:  fmt.Sprintf("api007-record-%05d", i),
			UserID:    "api007-owner",
			AppID:     "api007-app",
			AgentID:   "api007-agent",
			CardID:    fmt.Sprintf("api007-card-%05d", i),
			CardCode:  fmt.Sprintf("CARD-CODE-%05d", i),
			Status:    models.AuditRecordStatusUnused,
			FetchTime: now.Add(time.Duration(i) * time.Second),
		}
	}
	require.NoError(t, db.CreateInBatches(&records, 100).Error)

	response := invokeJSONHandler(t, ExportAgentAuditRecords, http.MethodGet, "/api/agents/audit/export?app_id=api007-app", nil, withAPI007AgentAuditOwner("api007-owner"))
	require.Equal(t, http.StatusOK, response.Code)
	require.NotContains(t, response.Body.String(), "CARD-CODE-10000")

	payload := decodeAPI007AgentAuditExport(t, response.Body.Bytes())
	require.Equal(t, 10000, payload.Count)
	require.Equal(t, 10000, payload.Limit)
	require.True(t, payload.Truncated)
	require.Len(t, payload.Records, 10000)
	require.Equal(t, kit.MaskCardCredential("CARD-CODE-10000"), payload.Records[0].CardCode)

	var log models.OperationLog
	require.NoError(t, db.Where("module = ? AND action = ?", "agent_audit", "export").First(&log).Error)
	require.Contains(t, log.Detail, "截断: true")
}
