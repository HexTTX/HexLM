/******************************************************************************
 *  File: internal/services/agent_audit_service_test.go
 *  Description: Unit tests for agent_audit_service module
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
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupAgentAuditServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.AgentAuditRecord{}, &models.Card{}, &models.LicenseUser{}, &models.RedeemCode{}, &models.Credential{}, &models.OperationLog{}))
	return db
}

func createAgentAuditRecord(t *testing.T, db *gorm.DB, record models.AgentAuditRecord) {
	t.Helper()
	require.NoError(t, db.Create(&record).Error)
}

func TestAgentAuditServiceListRecordsFiltersAndPaginates(t *testing.T) {
	db := setupAgentAuditServiceTestDB(t)
	service := NewAgentAuditService(db)
	now := time.Date(2026, 5, 14, 10, 0, 0, 0, time.UTC)
	records := []models.AgentAuditRecord{
		{RecordID: "record-old", UserID: "owner-1", AppID: "app-1", AgentID: "agent-1", AgentName: "Agent A", CardID: "card-old", CardCode: "CARD-OLD", SupplyOrder: "SUP-OLD", Status: models.AuditRecordStatusUnused, FetchTime: now.Add(-time.Hour)},
		{RecordID: "record-new", UserID: "owner-1", AppID: "app-1", AgentID: "agent-1", AgentName: "Agent A", CardID: "card-new", CardCode: "CARD-NEW", SupplyOrder: "SUP-NEW", Status: models.AuditRecordStatusUnused, FetchTime: now},
		{RecordID: "record-used", UserID: "owner-1", AppID: "app-1", AgentID: "agent-1", AgentName: "Agent A", CardID: "card-used", CardCode: "CARD-USED", SupplyOrder: "SUP-USED", Status: models.AuditRecordStatusUsed, FetchTime: now.Add(time.Hour)},
		{RecordID: "record-other-agent", UserID: "owner-1", AppID: "app-1", AgentID: "agent-2", AgentName: "Agent B", CardID: "card-other-agent", CardCode: "CARD-OTHER", SupplyOrder: "SUP-OTHER", Status: models.AuditRecordStatusUnused, FetchTime: now},
		{RecordID: "record-other-owner", UserID: "owner-2", AppID: "app-1", AgentID: "agent-1", AgentName: "Agent A", CardID: "card-other-owner", CardCode: "CARD-OWNER", SupplyOrder: "SUP-OWNER", Status: models.AuditRecordStatusUnused, FetchTime: now},
	}
	for _, record := range records {
		createAgentAuditRecord(t, db, record)
	}
	start := now.Add(-2 * time.Hour)
	end := now.Add(30 * time.Minute)

	result, err := service.ListRecords("owner-1", AgentAuditFilters{
		AppID:     "app-1",
		AgentID:   "agent-1",
		Status:    models.AuditRecordStatusUnused,
		Keyword:   "CARD",
		StartDate: &start,
		EndDate:   &end,
	}, 1, 1)
	require.NoError(t, err)
	require.Equal(t, int64(2), result.Total)
	require.Len(t, result.Items, 1)
	require.Equal(t, "record-new", result.Items[0].RecordID)
}

func TestAgentAuditServiceListRecordsIncludesFractionalEndOfDayAndExcludesNextDay(t *testing.T) {
	db := setupAgentAuditServiceTestDB(t)
	service := NewAgentAuditService(db)
	end := time.Date(2026, 5, 15, 0, 0, 0, 0, time.UTC)
	inside := end.Add(-1)
	outside := end
	for _, record := range []models.AgentAuditRecord{
		{RecordID: "record-fractional-end", UserID: "owner-1", AppID: "app-1", AgentID: "agent-1", CardID: "card-1", FetchTime: inside},
		{RecordID: "record-next-day", UserID: "owner-1", AppID: "app-1", AgentID: "agent-1", CardID: "card-2", FetchTime: outside},
	} {
		createAgentAuditRecord(t, db, record)
	}
	start := end.Add(-24 * time.Hour)
	result, err := service.ListRecords("owner-1", AgentAuditFilters{StartDate: &start, EndDate: &end}, 1, 10)
	require.NoError(t, err)
	require.Equal(t, int64(1), result.Total)
	require.Equal(t, "record-fractional-end", result.Items[0].RecordID)
}

// auditCard builds a card for an audit record; state is one of the redeem code states.
func auditCard(id, state string, now time.Time, redeemer string) models.RedeemCode {
	card := models.RedeemCode{RedeemCodeID: id, PurchaseID: "purchase", AppID: "app", CodeHash: "hash-" + id, Kind: models.RedeemCodeKindPaid, CreatedAt: now.Add(-24 * time.Hour), ExpiresAt: now.Add(time.Hour)}
	switch state {
	case RedeemCodeStateRedeemed:
		redeemedAt := now.Add(-time.Hour)
		card.RedeemedAt, card.RedeemedByEndUserID = &redeemedAt, &redeemer
	case RedeemCodeStateExpired:
		card.ExpiresAt = now.Add(-time.Minute)
	}
	return card
}

func auditRecordFor(card models.RedeemCode, owner string) models.AgentAuditRecord {
	return models.AgentAuditRecord{RecordID: card.RedeemCodeID + "-record", UserID: owner, AppID: card.AppID, AgentID: "agent", CardID: card.RedeemCodeID, Status: models.AuditRecordStatusUnused}
}
