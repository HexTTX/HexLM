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
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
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

func TestAgentAuditServiceGetStats(t *testing.T) {
	db := setupAgentAuditServiceTestDB(t)
	service := NewAgentAuditService(db)
	records := []models.AgentAuditRecord{
		{RecordID: "record-unused", UserID: "owner-1", AppID: "app-1", AgentID: "agent-1", CardID: "card-unused", CardCode: "CARD-1", Status: models.AuditRecordStatusUnused},
		{RecordID: "record-used", UserID: "owner-1", AppID: "app-1", AgentID: "agent-1", CardID: "card-used", CardCode: "CARD-2", Status: models.AuditRecordStatusUsed},
		{RecordID: "record-expired", UserID: "owner-1", AppID: "app-1", AgentID: "agent-1", CardID: "card-expired", CardCode: "CARD-3", Status: models.AuditRecordStatusExpired},
		{RecordID: "record-other-agent", UserID: "owner-1", AppID: "app-1", AgentID: "agent-2", CardID: "card-other", CardCode: "CARD-4", Status: models.AuditRecordStatusUnused},
	}
	for _, record := range records {
		createAgentAuditRecord(t, db, record)
	}

	stats, err := service.GetStats("owner-1", AgentAuditExportFilters{AppID: "app-1", AgentID: "agent-1"})
	require.NoError(t, err)
	require.Equal(t, int64(3), stats.Total)
	require.Equal(t, int64(1), stats.Unused)
	require.Equal(t, int64(1), stats.Used)
	require.Equal(t, int64(1), stats.Expired)
}

func TestAgentAuditServiceGetRecord(t *testing.T) {
	db := setupAgentAuditServiceTestDB(t)
	service := NewAgentAuditService(db)
	createAgentAuditRecord(t, db, models.AgentAuditRecord{RecordID: "record-1", UserID: "owner-1", AppID: "app-1", AgentID: "agent-1", CardID: "card-1", CardCode: "CARD-1"})

	record, err := service.GetRecord("owner-1", "record-1")
	require.NoError(t, err)
	require.Equal(t, "record-1", record.RecordID)

	_, err = service.GetRecord("owner-2", "record-1")
	require.ErrorIs(t, err, ErrAgentAuditRecordNotFound)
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

func TestAgentAuditServiceSyncStatuses(t *testing.T) {
	db := setupAgentAuditServiceTestDB(t)
	service := NewAgentAuditService(db)
	now := time.Date(2026, 5, 14, 10, 0, 0, 0, time.UTC)
	alice := "alice"
	require.NoError(t, db.Create(&models.Credential{CredentialID: "credential-alice", AppID: "app", EndUserID: "user-alice", UserName: &alice, CreatedAt: now, UpdatedAt: now}).Error)
	cards := []models.RedeemCode{
		auditCard("card-redeemed", RedeemCodeStateRedeemed, now, "user-alice"),
		auditCard("card-redeemed-by-card-user", RedeemCodeStateRedeemed, now, "user-onecard"),
		auditCard("card-expired", RedeemCodeStateExpired, now, ""),
		auditCard("card-active", RedeemCodeStateUnused, now, ""),
	}
	require.NoError(t, db.Create(&cards).Error)
	for _, card := range cards {
		createAgentAuditRecord(t, db, auditRecordFor(card, "owner-1"))
	}

	updated, err := service.SyncStatuses("owner-1", now)
	require.NoError(t, err)
	require.Equal(t, 3, updated)

	load := func(recordID string) models.AgentAuditRecord {
		var record models.AgentAuditRecord
		require.NoError(t, db.Where("record_id = ?", recordID).First(&record).Error)
		return record
	}
	redeemed := load("card-redeemed-record")
	require.Equal(t, models.AuditRecordStatusUsed, redeemed.Status)
	require.Equal(t, "alice", redeemed.UseUser)
	require.NotNil(t, redeemed.UseTime)
	require.Equal(t, "user-onecard", load("card-redeemed-by-card-user-record").UseUser, "an identity without a user name shows its ID")
	require.Equal(t, models.AuditRecordStatusExpired, load("card-expired-record").Status)
	require.Equal(t, models.AuditRecordStatusUnused, load("card-active-record").Status)
}

func TestAgentAuditServiceSyncStatusesSkipsUnchangedCards(t *testing.T) {
	db := setupAgentAuditServiceTestDB(t)
	service := NewAgentAuditService(db)
	now := time.Date(2026, 5, 14, 10, 0, 0, 0, time.UTC)
	cards := make([]models.RedeemCode, 50)
	records := make([]models.AgentAuditRecord, 50)
	for i := range cards {
		cards[i] = auditCard(fmt.Sprintf("card-batch-%d", i), RedeemCodeStateUnused, now, "")
		records[i] = auditRecordFor(cards[i], "owner")
	}
	require.NoError(t, db.Create(&cards).Error)
	require.NoError(t, db.Create(&records).Error)
	var plan []struct{ Detail string }
	require.NoError(t, db.Raw("EXPLAIN QUERY PLAN SELECT * FROM agent_audit_records WHERE user_id = ? AND status = ?", "owner", models.AuditRecordStatusUnused).Scan(&plan).Error)
	details := make([]string, 0, len(plan))
	for _, row := range plan {
		details = append(details, row.Detail)
	}
	require.Contains(t, strings.Join(details, " "), "idx_agent_audit_records_user_status")

	var queryCount atomic.Int32
	require.NoError(t, db.Callback().Query().Before("gorm:query").Register("count_agent_audit_sync_queries", func(*gorm.DB) { queryCount.Add(1) }))
	updated, err := service.SyncStatuses("owner", now)
	require.NoError(t, err)
	require.Equal(t, 0, updated)
	require.Equal(t, int32(1), queryCount.Load())
}

func TestAgentAuditServiceSyncStatusesReachesChangedRecordAfterUnchangedBatch(t *testing.T) {
	db := setupAgentAuditServiceTestDB(t)
	service := NewAgentAuditService(db)
	now := time.Date(2026, 5, 14, 10, 0, 0, 0, time.UTC)

	cards := make([]models.RedeemCode, agentAuditStatusSyncBatchSize+1)
	records := make([]models.AgentAuditRecord, agentAuditStatusSyncBatchSize+1)
	for i := 0; i < agentAuditStatusSyncBatchSize; i++ {
		cards[i] = auditCard(fmt.Sprintf("card-unchanged-%03d", i), RedeemCodeStateUnused, now, "")
		records[i] = auditRecordFor(cards[i], "owner")
	}
	cards[agentAuditStatusSyncBatchSize] = auditCard("card-expired", RedeemCodeStateExpired, now, "")
	records[agentAuditStatusSyncBatchSize] = auditRecordFor(cards[agentAuditStatusSyncBatchSize], "owner")
	require.NoError(t, db.CreateInBatches(&cards, 100).Error)
	require.NoError(t, db.CreateInBatches(&records, 100).Error)

	updated, err := service.SyncStatuses("owner", now)

	require.NoError(t, err)
	require.Equal(t, 1, updated)
	var record models.AgentAuditRecord
	require.NoError(t, db.Where("record_id = ?", "card-expired-record").First(&record).Error)
	require.Equal(t, models.AuditRecordStatusExpired, record.Status)
}

func TestAgentAuditServiceSyncStatusesDrainsEligibleBatches(t *testing.T) {
	db := setupAgentAuditServiceTestDB(t)
	service := NewAgentAuditService(db)
	now := time.Date(2026, 5, 14, 10, 0, 0, 0, time.UTC)
	const count = agentAuditStatusSyncBatchSize + 1

	cards := make([]models.RedeemCode, count)
	records := make([]models.AgentAuditRecord, count)
	for i := range cards {
		cards[i] = auditCard(fmt.Sprintf("card-drain-%03d", i), RedeemCodeStateExpired, now, "")
		records[i] = auditRecordFor(cards[i], "owner")
	}
	require.NoError(t, db.CreateInBatches(&cards, 100).Error)
	require.NoError(t, db.CreateInBatches(&records, 100).Error)

	updated, err := service.SyncStatuses("owner", now)

	require.NoError(t, err)
	require.Equal(t, count, updated)
	var remaining int64
	require.NoError(t, db.Model(&models.AgentAuditRecord{}).
		Where("user_id = ? AND status = ?", "owner", models.AuditRecordStatusUnused).
		Count(&remaining).Error)
	require.Zero(t, remaining)
}

func TestAgentAuditServiceSyncStatusesReturnsQueryError(t *testing.T) {
	db := setupAgentAuditServiceTestDB(t)
	service := NewAgentAuditService(db)
	forcedErr := errors.New("forced audit status sync query failure")
	require.NoError(t, db.Callback().Query().Before("gorm:query").Register("fail_agent_audit_status_sync_query", func(tx *gorm.DB) {
		_ = tx.AddError(forcedErr)
	}))

	updated, err := service.SyncStatuses("owner-1", time.Now())

	require.Zero(t, updated)
	require.ErrorIs(t, err, forcedErr)
}

func TestAgentAuditServiceExportRecordsAndLog(t *testing.T) {
	db := setupAgentAuditServiceTestDB(t)
	service := NewAgentAuditService(db)
	now := time.Date(2026, 5, 14, 10, 0, 0, 0, time.UTC)
	createAgentAuditRecord(t, db, models.AgentAuditRecord{RecordID: "record-old", UserID: "owner-1", AppID: "app-1", AgentID: "agent-1", CardID: "card-old", CardCode: "CARD-OLD", Status: models.AuditRecordStatusUnused, FetchTime: now.Add(-time.Hour)})
	createAgentAuditRecord(t, db, models.AgentAuditRecord{RecordID: "record-new", UserID: "owner-1", AppID: "app-1", AgentID: "agent-1", CardID: "card-new", CardCode: "CARD-NEW", Status: models.AuditRecordStatusUnused, FetchTime: now})
	createAgentAuditRecord(t, db, models.AgentAuditRecord{RecordID: "record-used", UserID: "owner-1", AppID: "app-1", AgentID: "agent-1", CardID: "card-used", CardCode: "CARD-USED", Status: models.AuditRecordStatusUsed, FetchTime: now.Add(time.Hour)})

	result, err := service.ExportRecords("owner-1", AgentAuditExportFilters{
		AppID:   "app-1",
		AgentID: "agent-1",
		Status:  models.AuditRecordStatusUnused,
	})
	require.NoError(t, err)
	require.Len(t, result.Records, 2)
	require.False(t, result.Truncated)
	require.Equal(t, "record-new", result.Records[0].RecordID)

	err = service.CreateExportLog(AgentAuditExportLogInput{
		AppID:     "app-1",
		UserID:    "owner-1",
		Detail:    "导出代理审计记录 2 条",
		IP:        "127.0.0.1",
		UserAgent: "test-agent",
	})
	require.NoError(t, err)

	var log models.OperationLog
	require.NoError(t, db.Where("module = ? AND action = ?", "agent_audit", "export").First(&log).Error)
	require.NotEmpty(t, log.LogID)
	require.Equal(t, "owner-1", log.UserID)
	require.True(t, log.Success)
}

func TestAPI007AgentAuditServiceExportBoundsAndFilters(t *testing.T) {
	db := setupAgentAuditServiceTestDB(t)
	service := NewAgentAuditService(db)
	now := time.Date(2026, 7, 22, 10, 0, 0, 0, time.UTC)

	matching := make([]models.AgentAuditRecord, AgentAuditExportLimit+1)
	for i := range matching {
		matching[i] = models.AgentAuditRecord{
			RecordID:  fmt.Sprintf("record-%05d", i),
			UserID:    "owner-1",
			AppID:     "app-1",
			AgentID:   "agent-1",
			CardID:    fmt.Sprintf("card-%05d", i),
			CardCode:  fmt.Sprintf("CARD-CODE-%05d", i),
			Status:    models.AuditRecordStatusUnused,
			FetchTime: now.Add(time.Duration(i) * time.Second),
		}
	}
	require.NoError(t, db.CreateInBatches(&matching, 100).Error)
	require.NoError(t, db.Create(&models.AgentAuditRecord{
		RecordID:  "foreign-owner",
		UserID:    "owner-2",
		AppID:     "app-1",
		AgentID:   "agent-1",
		CardID:    "foreign-card",
		CardCode:  "FOREIGN-CARD",
		Status:    models.AuditRecordStatusUnused,
		FetchTime: now.Add(2 * time.Hour),
	}).Error)
	require.NoError(t, db.Create(&models.AgentAuditRecord{
		RecordID:  "different-status",
		UserID:    "owner-1",
		AppID:     "app-1",
		AgentID:   "agent-1",
		CardID:    "used-card",
		CardCode:  "USED-CARD",
		Status:    models.AuditRecordStatusUsed,
		FetchTime: now.Add(2 * time.Hour),
	}).Error)

	result, err := service.ExportRecords("owner-1", AgentAuditExportFilters{
		AppID:   "app-1",
		AgentID: "agent-1",
		Status:  models.AuditRecordStatusUnused,
	})
	require.NoError(t, err)
	require.Len(t, result.Records, AgentAuditExportLimit)
	require.True(t, result.Truncated)
	require.Equal(t, "record-10000", result.Records[0].RecordID)
	require.Equal(t, "record-00001", result.Records[AgentAuditExportLimit-1].RecordID)

	exact := make([]models.AgentAuditRecord, AgentAuditExportLimit)
	for i := range exact {
		exact[i] = models.AgentAuditRecord{
			RecordID:  fmt.Sprintf("exact-%05d", i),
			UserID:    "owner-1",
			AppID:     "app-1",
			AgentID:   "agent-exact",
			CardID:    fmt.Sprintf("exact-card-%05d", i),
			CardCode:  fmt.Sprintf("EXACT-CARD-%05d", i),
			Status:    models.AuditRecordStatusUnused,
			FetchTime: now.Add(time.Duration(i) * time.Second),
		}
	}
	require.NoError(t, db.CreateInBatches(&exact, 100).Error)

	exactResult, err := service.ExportRecords("owner-1", AgentAuditExportFilters{
		AppID:   "app-1",
		AgentID: "agent-exact",
		Status:  models.AuditRecordStatusUnused,
	})
	require.NoError(t, err)
	require.Len(t, exactResult.Records, AgentAuditExportLimit)
	require.False(t, exactResult.Truncated)
	require.Equal(t, "exact-09999", exactResult.Records[0].RecordID)
}
