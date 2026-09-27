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
	"context"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"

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

func TestAdminCardServiceValidatesUnbindUsageWithoutRestrictingLegacyTypes(t *testing.T) {
	db := setupAdminCardServiceTestDB(t)
	service := NewAdminCardService(db)

	legacy := models.Card{CardID: "card-legacy-contract", AppID: "app-card-contract", Code: "LEGACY-MONTH", Type: "month", TimeValue: 43200, Status: models.CardStatusUnused}
	require.NoError(t, service.CreateCard(&legacy))
	require.Equal(t, models.CardUsageLogin, legacy.UsageType)

	unbind := models.Card{CardID: "card-unbind-contract", AppID: "app-card-contract", Code: "UNBIND-TWO", Type: models.ProductTypeUnbind, UsageType: models.CardUsageUnbind, UnbindQuota: 2, Status: models.CardStatusUnused}
	require.NoError(t, service.CreateCard(&unbind))

	invalid := models.Card{CardID: "card-invalid-unbind", AppID: "app-card-contract", Code: "UNBIND-ZERO", Type: models.ProductTypeUnbind, UsageType: models.CardUsageUnbind, Status: models.CardStatusUnused}
	require.ErrorIs(t, service.CreateCard(&invalid), ErrInvalidCardUsageContract)

	require.NoError(t, service.UpdateCard(&legacy, map[string]interface{}{
		"type":         models.ProductTypeUnbind,
		"usage_type":   models.CardUsageUnbind,
		"time_value":   0,
		"points_value": 0,
		"unbind_quota": 3,
	}))
	require.Equal(t, models.CardUsageUnbind, legacy.UsageType)
	require.Equal(t, 3, legacy.UnbindQuota)
	require.Zero(t, legacy.TimeValue)

	require.ErrorIs(t, service.UpdateCard(&unbind, map[string]interface{}{
		"unbind_quota": 0,
	}), ErrInvalidCardUsageContract)
	var stored models.Card
	require.NoError(t, db.Where("card_id = ?", unbind.CardID).First(&stored).Error)
	require.Equal(t, 2, stored.UnbindQuota)
}

func TestAdminCardServiceCreateExportAndDelete(t *testing.T) {
	db := setupAdminCardServiceTestDB(t)
	oldGlobalCache := kit.GlobalCache
	kit.GlobalCache = kit.NewCacheManager(kit.NewMemoryCache(), nil)
	t.Cleanup(func() {
		if kit.GlobalCache != nil {
			_ = kit.GlobalCache.Close()
		}
		kit.GlobalCache = oldGlobalCache
	})

	service := NewAdminCardService(db)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	cards := []models.Card{
		{CardID: "card-a", AppID: "app-1", Code: "CODE-A", Type: "month", Status: models.CardStatusUnused, BatchNo: "batch-1", CreatedAt: now.Add(time.Hour)},
		{CardID: "card-b", AppID: "app-1", Code: "CODE-B", Type: "month", Status: models.CardStatusUnused, BatchNo: "batch-1", CreatedAt: now},
		{CardID: "card-c", AppID: "app-1", Code: "CODE-C", Type: "week", Status: models.CardStatusDisabled, BatchNo: "batch-2"},
	}
	require.NoError(t, service.CreateCards(cards))

	exists, err := service.CardCodeExists("CODE-A")
	require.NoError(t, err)
	require.True(t, exists)
	exists, err = service.CardCodeExists("MISSING")
	require.NoError(t, err)
	require.False(t, exists)

	require.NoError(t, service.CreateCard(&models.Card{CardID: "card-manual", AppID: "app-1", Code: "MANUAL", Type: "trial", Status: models.CardStatusUnused}))
	require.NoError(t, service.CreateOperationLog(&models.OperationLog{LogID: "log-1", UserID: "owner", Module: "card", Action: "create"}))

	codes, err := service.ListExportCardCodes("app-1", "batch-1", models.CardStatusUnused, 100)
	require.NoError(t, err)
	require.Equal(t, []string{"CODE-A", "CODE-B"}, codes)

	card, err := service.GetCardByID("card-c")
	require.NoError(t, err)
	ownedCard, err := service.GetCardInApps("card-c", []string{"app-1"})
	require.NoError(t, err)
	require.Equal(t, "card-c", ownedCard.CardID)
	_, err = service.GetCardInApps("card-c", []string{"app-2"})
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	require.NoError(t, kit.GlobalCache.Set(context.Background(), "card:app-1:CODE-C", *card, time.Minute))
	require.NoError(t, service.DeleteCard(card))
	_, err = service.GetCardByID("card-c")
	require.Error(t, err)
	exists, err = kit.GlobalCache.Exists(context.Background(), "card:app-1:CODE-C")
	require.NoError(t, err)
	require.False(t, exists)

	count, err := service.CountOwnedCards([]string{"card-a", "card-b", "card-manual"}, []string{"app-1"})
	require.NoError(t, err)
	require.Equal(t, int64(3), count)

	require.NoError(t, service.DeleteCardsByIDs([]string{"card-a"}))
	deleted, err := service.DeleteCardsByBatch("app-1", "batch-1")
	require.NoError(t, err)
	require.Equal(t, int64(1), deleted)
}

func TestAdminCardServiceUpdateCardEditableFields(t *testing.T) {
	db := setupAdminCardServiceTestDB(t)
	oldGlobalCache := kit.GlobalCache
	kit.GlobalCache = kit.NewCacheManager(kit.NewMemoryCache(), nil)
	t.Cleanup(func() {
		if kit.GlobalCache != nil {
			_ = kit.GlobalCache.Close()
		}
		kit.GlobalCache = oldGlobalCache
	})

	service := NewAdminCardService(db)
	expiresAt := time.Date(2026, 7, 1, 23, 59, 59, 0, time.UTC)
	require.NoError(t, service.CreateCards([]models.Card{
		{CardID: "card-edit", AppID: "app-1", Code: "EDIT-OLD", Type: "month", UsageType: models.CardUsageLogin, TimeValue: 43200, PointsValue: 0, UnbindQuota: 1, Status: models.CardStatusUnused},
		{CardID: "card-disabled", AppID: "app-1", Code: "DISABLED-OLD", Type: "month", Status: models.CardStatusDisabled},
		{CardID: "card-used", AppID: "app-1", Code: "USED-OLD", Type: "month", Status: models.CardStatusBound},
	}))

	card, err := service.GetCardByID("card-edit")
	require.NoError(t, err)
	require.NoError(t, kit.GlobalCache.Set(context.Background(), "card:app-1:EDIT-OLD", *card, time.Minute))
	require.NoError(t, kit.GlobalCache.Set(context.Background(), "card:app-1:EDIT-NEW", *card, time.Minute))
	require.NoError(t, service.UpdateCard(card, map[string]interface{}{
		"code":         "EDIT-NEW",
		"type":         "points_100",
		"usage_type":   models.CardUsageRecharge,
		"time_value":   0,
		"points_value": 100,
		"unbind_quota": 3,
		"expires_at":   &expiresAt,
		"remark":       "updated remark",
	}))

	updated, err := service.GetCardByID("card-edit")
	require.NoError(t, err)
	require.Equal(t, "EDIT-NEW", updated.Code)
	require.Equal(t, "points_100", updated.Type)
	require.Equal(t, models.CardUsageRecharge, updated.UsageType)
	require.Equal(t, 0, updated.TimeValue)
	require.Equal(t, 100, updated.PointsValue)
	require.Equal(t, 3, updated.UnbindQuota)
	require.Equal(t, "updated remark", updated.Remark)
	require.NotNil(t, updated.ExpiresAt)
	require.True(t, updated.ExpiresAt.Equal(expiresAt))
	exists, err := kit.GlobalCache.Exists(context.Background(), "card:app-1:EDIT-OLD")
	require.NoError(t, err)
	require.False(t, exists)
	exists, err = kit.GlobalCache.Exists(context.Background(), "card:app-1:EDIT-NEW")
	require.NoError(t, err)
	require.False(t, exists)
}

func TestAdminCardServiceBatchStatusOperations(t *testing.T) {
	db := setupAdminCardServiceTestDB(t)
	oldGlobalCache := kit.GlobalCache
	kit.GlobalCache = kit.NewCacheManager(kit.NewMemoryCache(), nil)
	t.Cleanup(func() {
		if kit.GlobalCache != nil {
			_ = kit.GlobalCache.Close()
		}
		kit.GlobalCache = oldGlobalCache
	})

	service := NewAdminCardService(db)
	usedBy := "user-1"
	cards := []models.Card{
		{CardID: "card-unused", AppID: "app-1", Code: "UNUSED", Type: "month", Status: models.CardStatusUnused},
		{CardID: "card-used", AppID: "app-1", Code: "USED", Type: "month", Status: models.CardStatusBound, UsedBy: &usedBy},
		{CardID: "card-recharged", AppID: "app-1", Code: "RECHARGED", Type: "month", Status: models.CardStatusRecharged},
		{CardID: "card-expired", AppID: "app-1", Code: "EXPIRED", Type: "month", Status: models.CardStatusExpired},
		{CardID: "card-disabled", AppID: "app-1", Code: "DISABLED", Type: "month", Status: models.CardStatusDisabled},
	}
	require.NoError(t, service.CreateCards(cards))

	usedCount, err := service.CountUsedCards([]string{"card-unused", "card-used"})
	require.NoError(t, err)
	require.Equal(t, int64(1), usedCount)

	require.NoError(t, kit.GlobalCache.Set(context.Background(), "card:app-1:UNUSED", cards[0], time.Minute))
	require.NoError(t, service.ExpireCards([]string{"card-unused"}))
	card, err := service.GetCardByID("card-unused")
	require.NoError(t, err)
	require.Equal(t, models.CardStatusExpired, card.Status)
	exists, err := kit.GlobalCache.Exists(context.Background(), "card:app-1:UNUSED")
	require.NoError(t, err)
	require.False(t, exists)
	require.NoError(t, service.ExpireCards([]string{"card-used"}))
	card, err = service.GetCardByID("card-used")
	require.NoError(t, err)
	require.Equal(t, models.CardStatusBound, card.Status)

	require.NoError(t, service.DisableCards([]string{"card-used"}))
	card, err = service.GetCardByID("card-used")
	require.NoError(t, err)
	require.Equal(t, models.CardStatusDisabled, card.Status)

	invalidDisable, err := service.FindInvalidDisableCards([]string{"card-recharged", "card-unused"})
	require.NoError(t, err)
	require.Len(t, invalidDisable, 1)
	require.Equal(t, "card-recharged", invalidDisable[0].CardID)

	invalid, err := service.FindInvalidEnableCards([]string{"card-expired", "card-disabled"})
	require.NoError(t, err)
	require.Len(t, invalid, 1)
	require.Equal(t, "card-expired", invalid[0].CardID)

	disabled, err := service.ListDisabledCards([]string{"card-disabled"})
	require.NoError(t, err)
	require.Len(t, disabled, 1)
	require.NoError(t, service.EnableDisabledCards([]string{"card-disabled"}))
	card, err = service.GetCardByID("card-disabled")
	require.NoError(t, err)
	require.Equal(t, models.CardStatusUnused, card.Status)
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
