/******************************************************************************
 *  File: internal/services/admin_card_service_test.go
 *  Description: Unit tests for admin_card_service module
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

func setupAdminCardServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&models.App{},
		&models.Card{},
		&models.LicenseUser{},
		&models.OperationLog{},
		&models.AgentAuditRecord{},
	))
	return db
}

func TestAdminCardServiceListCardsStatsAndUsernames(t *testing.T) {
	db := setupAdminCardServiceTestDB(t)
	service := NewAdminCardService(db)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	usedBy := "user-1"
	require.NoError(t, db.Create(&models.App{AppID: "app-1", UserID: "owner-1", Name: "App 1"}).Error)
	require.NoError(t, db.Create(&models.App{AppID: "app-2", UserID: "owner-1", Name: "App 2"}).Error)
	require.NoError(t, db.Create(&models.App{AppID: "app-other", UserID: "owner-2", Name: "Other"}).Error)
	require.NoError(t, db.Create(&models.LicenseUser{UserID: usedBy, AppID: "app-1", Username: "alice"}).Error)

	cards := []models.Card{
		{CardID: "card-new", AppID: "app-1", Code: "ALPHA-NEW", Type: "month", Status: models.CardStatusUnused, CreatedAt: now.Add(time.Hour)},
		{CardID: "card-used", AppID: "app-1", Code: "ALPHA-USED", Type: "month", Status: models.CardStatusBound, UsedBy: &usedBy, CreatedAt: now},
		{CardID: "card-expired", AppID: "app-1", Code: "BETA-EXPIRED", Type: "week", Status: models.CardStatusExpired},
		{CardID: "card-app-2", AppID: "app-2", Code: "ALPHA-APP2", Type: "month", Status: models.CardStatusRecharged},
		{CardID: "card-other", AppID: "app-other", Code: "ALPHA-OTHER", Type: "month", Status: models.CardStatusUnused},
	}
	for _, card := range cards {
		require.NoError(t, db.Create(&card).Error)
	}

	appIDs, err := service.ListOwnerAppIDs("owner-1")
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"app-1", "app-2"}, appIDs)

	result, err := service.ListCards(AdminCardFilters{AppIDs: []string{"app-1"}, Status: "all", Type: "month", Keyword: "ALPHA"}, 1, 10)
	require.NoError(t, err)
	require.Equal(t, int64(2), result.Total)
	require.Equal(t, "card-new", result.Items[0].CardID)
	require.Equal(t, "card-used", result.Items[1].CardID)

	usernames, err := service.GetCardUsernames(result.Items)
	require.NoError(t, err)
	require.Equal(t, "alice", usernames[usedBy])

	stats, err := service.GetCardStats([]string{"app-1", "app-2"})
	require.NoError(t, err)
	require.Equal(t, int64(4), stats.Total)
	require.Equal(t, int64(1), stats.Unused)
	require.Equal(t, int64(2), stats.Used)
	require.Equal(t, int64(1), stats.Expired)
}

func TestAdminCardServiceAgentCardsAndStats(t *testing.T) {
	db := setupAdminCardServiceTestDB(t)
	service := NewAdminCardService(db)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	usedBy := "user-1"
	require.NoError(t, db.Create(&models.LicenseUser{UserID: usedBy, AppID: "app-1", Username: "bob"}).Error)
	cards := []models.Card{
		{CardID: "card-agent-new", AppID: "app-1", Code: "AGENT-NEW", Type: "month", Status: models.CardStatusUnused, BatchNo: "SO-1", UsedBy: &usedBy, CreatedAt: now.Add(time.Hour)},
		{CardID: "card-agent-old", AppID: "app-1", Code: "AGENT-OLD", Type: "week", Status: models.CardStatusBound, BatchNo: "SO-2", CreatedAt: now},
		{CardID: "card-agent-other-app", AppID: "app-2", Code: "AGENT-APP2", Type: "month", Status: models.CardStatusRecharged, BatchNo: "SO-3"},
		{CardID: "card-other-agent", AppID: "app-1", Code: "OTHER", Type: "month", Status: models.CardStatusUnused},
	}
	require.NoError(t, service.CreateCards(cards))
	records := []models.AgentAuditRecord{
		{RecordID: "record-new", UserID: "owner", AgentID: "agent-1", AppID: "app-1", CardID: "card-agent-new", CardCode: "AGENT-NEW"},
		{RecordID: "record-old", UserID: "owner", AgentID: "agent-1", AppID: "app-1", CardID: "card-agent-old", CardCode: "AGENT-OLD"},
		{RecordID: "record-app2", UserID: "owner", AgentID: "agent-1", AppID: "app-2", CardID: "card-agent-other-app", CardCode: "AGENT-APP2"},
		{RecordID: "record-other", UserID: "owner", AgentID: "agent-2", AppID: "app-1", CardID: "card-other-agent", CardCode: "OTHER"},
	}
	for _, record := range records {
		require.NoError(t, db.Create(&record).Error)
	}
	require.NoError(t, db.Create(&models.AgentAuditRecord{RecordID: "record-new-duplicate", UserID: "owner", AgentID: "agent-1", AppID: "app-1", CardID: "card-agent-new", CardCode: "AGENT-NEW"}).Error)

	result, err := service.ListAgentCards("agent-1", AgentCardFilters{AppID: "app-1", Status: "all", Keyword: "AGENT", SupplyOrder: ""}, 1, 10)
	require.NoError(t, err)
	require.Equal(t, int64(2), result.Total)
	require.Equal(t, "card-agent-new", result.Items[0].CardID)

	usernames, err := service.GetCardUsernames(result.Items)
	require.NoError(t, err)
	require.Equal(t, "bob", usernames[usedBy])

	stats, err := service.GetAgentCardStats("agent-1", "")
	require.NoError(t, err)
	require.Equal(t, int64(3), stats.Total)
	require.Equal(t, int64(1), stats.Unused)
	require.Equal(t, int64(1), stats.Bound)
	require.Equal(t, int64(1), stats.Recharged)
	require.ElementsMatch(t, []AgentCardAppCount{{AppID: "app-1", Count: 2}, {AppID: "app-2", Count: 1}}, stats.ByApp)

	scopedStats, err := service.GetAgentCardStatsForApps("agent-1", []string{"app-1"})
	require.NoError(t, err)
	require.Equal(t, int64(2), scopedStats.Total)
	require.Equal(t, int64(1), scopedStats.Unused)
	require.Equal(t, int64(1), scopedStats.Bound)
	require.ElementsMatch(t, []AgentCardAppCount{{AppID: "app-1", Count: 2}}, scopedStats.ByApp)
}
