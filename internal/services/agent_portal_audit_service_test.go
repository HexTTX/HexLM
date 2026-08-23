/******************************************************************************
 *  File: internal/services/agent_portal_audit_service_test.go
 *  Description: Unit tests for agent_portal_audit_service module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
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
	"fmt"
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupAgentPortalAuditServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.AgentAuditRecord{}))
	return db
}

func createAgentPortalAuditRecord(t *testing.T, db *gorm.DB, record models.AgentAuditRecord) {
	t.Helper()

	if record.RecordID == "" {
		record.RecordID = fmt.Sprintf("record-%d", time.Now().UnixNano())
	}
	require.NoError(t, db.Create(&record).Error)
}

func TestAgentPortalAuditServiceListRecordsFiltersAuthorizedScope(t *testing.T) {
	db := setupAgentPortalAuditServiceTestDB(t)
	service := NewAgentPortalAuditService(db)
	now := time.Date(2026, 5, 14, 10, 0, 0, 0, time.UTC)

	records := []models.AgentAuditRecord{
		{RecordID: "record-visible", UserID: "owner-1", AgentID: "agent-1", AppID: "app-1", CardID: "card-1", CardCode: "CARD-1", Status: models.AuditRecordStatusUnused, FetchTime: now},
		{RecordID: "record-other-agent", UserID: "owner-1", AgentID: "agent-2", AppID: "app-1", CardID: "card-2", CardCode: "CARD-2", Status: models.AuditRecordStatusUnused, FetchTime: now},
		{RecordID: "record-other-owner", UserID: "owner-2", AgentID: "agent-1", AppID: "app-1", CardID: "card-3", CardCode: "CARD-3", Status: models.AuditRecordStatusUnused, FetchTime: now},
		{RecordID: "record-other-app", UserID: "owner-1", AgentID: "agent-1", AppID: "app-2", CardID: "card-4", CardCode: "CARD-4", Status: models.AuditRecordStatusUnused, FetchTime: now},
	}
	for _, record := range records {
		createAgentPortalAuditRecord(t, db, record)
	}

	result, err := service.ListRecords("owner-1", "agent-1", []string{"app-1"}, AgentPortalAuditFilters{}, 1, 20)
	require.NoError(t, err)
	require.Equal(t, int64(1), result.Total)
	require.Len(t, result.Items, 1)
	require.Equal(t, "record-visible", result.Items[0].RecordID)
}

func TestAgentPortalAuditServiceListRecordsFiltersStatusKeywordAndPaginates(t *testing.T) {
	db := setupAgentPortalAuditServiceTestDB(t)
	service := NewAgentPortalAuditService(db)
	baseTime := time.Date(2026, 5, 14, 10, 0, 0, 0, time.UTC)

	records := []models.AgentAuditRecord{
		{RecordID: "record-old-match", UserID: "owner-1", AgentID: "agent-1", AppID: "app-1", CardID: "card-1", CardCode: "ALPHA-001", ProductName: "基础套餐", Status: models.AuditRecordStatusUsed, FetchTime: baseTime},
		{RecordID: "record-new-match", UserID: "owner-1", AgentID: "agent-1", AppID: "app-1", CardID: "card-2", CardCode: "BETA-002", SupplyOrder: "SO-ALPHA", Status: models.AuditRecordStatusUsed, FetchTime: baseTime.Add(time.Hour)},
		{RecordID: "record-keyword-miss", UserID: "owner-1", AgentID: "agent-1", AppID: "app-1", CardID: "card-3", CardCode: "GAMMA-003", ProductName: "高级套餐", Status: models.AuditRecordStatusUsed, FetchTime: baseTime.Add(2 * time.Hour)},
		{RecordID: "record-status-miss", UserID: "owner-1", AgentID: "agent-1", AppID: "app-1", CardID: "card-4", CardCode: "ALPHA-004", Status: models.AuditRecordStatusUnused, FetchTime: baseTime.Add(3 * time.Hour)},
	}
	for _, record := range records {
		createAgentPortalAuditRecord(t, db, record)
	}

	result, err := service.ListRecords("owner-1", "agent-1", []string{"app-1"}, AgentPortalAuditFilters{
		Status:  models.AuditRecordStatusUsed,
		Keyword: "ALPHA",
	}, 1, 1)
	require.NoError(t, err)
	require.Equal(t, int64(2), result.Total)
	require.Len(t, result.Items, 1)
	require.Equal(t, "record-new-match", result.Items[0].RecordID)

	result, err = service.ListRecords("owner-1", "agent-1", []string{"app-1"}, AgentPortalAuditFilters{
		Status:  models.AuditRecordStatusUsed,
		Keyword: "ALPHA",
	}, 2, 1)
	require.NoError(t, err)
	require.Equal(t, int64(2), result.Total)
	require.Len(t, result.Items, 1)
	require.Equal(t, "record-old-match", result.Items[0].RecordID)
}

func TestNormalizeAgentPortalAuditPageBoundsOffset(t *testing.T) {
	maxInt := int(^uint(0) >> 1)
	for _, test := range []struct {
		name         string
		page         int
		pageSize     int
		wantPage     int
		wantPageSize int
	}{
		{name: "defaults invalid values", page: 0, pageSize: 0, wantPage: 1, wantPageSize: defaultServicePageSize},
		{name: "caps maximum integer", page: maxInt, pageSize: maxInt, wantPage: maxAgentPortalAuditOffset/defaultServicePageSize + 1, wantPageSize: defaultServicePageSize},
		{name: "uses maximum page size", page: maxInt, pageSize: maxServicePageSize, wantPage: maxAgentPortalAuditOffset/maxServicePageSize + 1, wantPageSize: maxServicePageSize},
	} {
		t.Run(test.name, func(t *testing.T) {
			page, pageSize := normalizeAgentPortalAuditPage(test.page, test.pageSize)
			require.Equal(t, test.wantPage, page)
			require.Equal(t, test.wantPageSize, pageSize)
			require.LessOrEqual(t, (page-1)*pageSize, maxAgentPortalAuditOffset)
		})
	}
}

func TestAgentPortalAuditServiceListRecordsReturnsEmptyForCappedPage(t *testing.T) {
	db := setupAgentPortalAuditServiceTestDB(t)
	service := NewAgentPortalAuditService(db)
	createAgentPortalAuditRecord(t, db, models.AgentAuditRecord{
		RecordID: "record-capped-page", UserID: "owner-1", AgentID: "agent-1", AppID: "app-1", CardID: "card-1",
	})

	result, err := service.ListRecords("owner-1", "agent-1", []string{"app-1"}, AgentPortalAuditFilters{}, int(^uint(0)>>1), maxServicePageSize)
	require.NoError(t, err)
	require.Equal(t, int64(1), result.Total)
	require.Empty(t, result.Items)
}

func TestAgentPortalAuditServiceGetStats(t *testing.T) {
	db := setupAgentPortalAuditServiceTestDB(t)
	service := NewAgentPortalAuditService(db)
	now := time.Date(2026, 5, 14, 10, 0, 0, 0, time.UTC)

	records := []models.AgentAuditRecord{
		{RecordID: "record-unused", UserID: "owner-1", AgentID: "agent-1", AppID: "app-1", CardID: "card-1", CardCode: "CARD-1", Status: models.AuditRecordStatusUnused, FetchTime: now},
		{RecordID: "record-used-1", UserID: "owner-1", AgentID: "agent-1", AppID: "app-1", CardID: "card-2", CardCode: "CARD-2", Status: models.AuditRecordStatusUsed, FetchTime: now},
		{RecordID: "record-used-2", UserID: "owner-1", AgentID: "agent-1", AppID: "app-2", CardID: "card-3", CardCode: "CARD-3", Status: models.AuditRecordStatusUsed, FetchTime: now},
		{RecordID: "record-expired", UserID: "owner-1", AgentID: "agent-1", AppID: "app-1", CardID: "card-4", CardCode: "CARD-4", Status: models.AuditRecordStatusExpired, FetchTime: now},
		{RecordID: "record-outside-app", UserID: "owner-1", AgentID: "agent-1", AppID: "app-3", CardID: "card-5", CardCode: "CARD-5", Status: models.AuditRecordStatusUsed, FetchTime: now},
	}
	for _, record := range records {
		createAgentPortalAuditRecord(t, db, record)
	}

	stats, err := service.GetStats("owner-1", "agent-1", []string{"app-1", "app-2"})
	require.NoError(t, err)
	require.Equal(t, int64(4), stats.Total)
	require.Equal(t, int64(1), stats.Unused)
	require.Equal(t, int64(2), stats.Used)
	require.Equal(t, int64(1), stats.Expired)
	require.Equal(t, 50.0, stats.UseRate)
	require.Equal(t, stats.Total, stats.Unused+stats.Used+stats.Expired)
}

func TestAgentPortalAuditServiceReturnsEmptyForEmptyAppIDs(t *testing.T) {
	db := setupAgentPortalAuditServiceTestDB(t)
	service := NewAgentPortalAuditService(db)

	result, err := service.ListRecords("owner-1", "agent-1", nil, AgentPortalAuditFilters{}, 1, 20)
	require.NoError(t, err)
	require.Zero(t, result.Total)
	require.Empty(t, result.Items)

	stats, err := service.GetStats("owner-1", "agent-1", nil)
	require.NoError(t, err)
	require.Zero(t, stats.Total)
	require.Zero(t, stats.UseRate)
}
