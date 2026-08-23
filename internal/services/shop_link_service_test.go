/******************************************************************************
 *  File: internal/services/shop_link_service_test.go
 *  Description: Unit tests for shop_link_service module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-06-29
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
	"strings"
	"testing"

	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupShopLinkServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.ShopLink{}))
	return db
}

func TestShopLinkServiceCreatesObfuscatedAdminLink(t *testing.T) {
	db := setupShopLinkServiceTestDB(t)
	service := NewShopLinkService(db)
	require.NoError(t, db.Create(&models.App{
		AppID:         "Hex-e678-4225",
		UserID:        "admin-owner",
		Name:          "Demo",
		Status:        "active",
		MarketEnabled: true,
	}).Error)

	link, err := service.EnsureDefaultAdminLink("Hex-e678-4225", "admin-owner")
	require.NoError(t, err)
	require.Equal(t, "Hex-e678-4225", link.AppID)
	require.Equal(t, models.ShopLinkOwnerAdmin, link.OwnerType)
	require.Equal(t, "admin-owner", link.OwnerID)
	require.Equal(t, 1, link.Sequence)
	require.Equal(t, "e678-4225-ad01", link.RawKey)
	require.Regexp(t, `^[a-z0-9]{4}-[a-z0-9]{4}$`, link.PublicCode)
	require.NotContains(t, link.PublicCode, "ad")
	require.NotContains(t, link.PublicCode, "ag")
	require.NotContains(t, link.PublicCode, "admin")
	require.NotContains(t, link.PublicCode, "agent")

	var app models.App
	require.NoError(t, db.Where("app_id = ?", "Hex-e678-4225").First(&app).Error)
	require.NotNil(t, app.ShopKey)
	require.Equal(t, link.PublicCode, *app.ShopKey)
}

func TestShopLinkServiceCreatesAgentLinksWithSeparateSequence(t *testing.T) {
	db := setupShopLinkServiceTestDB(t)
	service := NewShopLinkService(db)

	first, err := service.CreateLink("Hex-e678-4225", models.ShopLinkOwnerAgent, "agent-1", "")
	require.NoError(t, err)
	second, err := service.CreateLink("Hex-e678-4225", models.ShopLinkOwnerAgent, "agent-1", "")
	require.NoError(t, err)

	require.Equal(t, 1, first.Sequence)
	require.Equal(t, 2, second.Sequence)
	require.Equal(t, "e678-4225-ag01", first.RawKey)
	require.Equal(t, "e678-4225-ag02", second.RawKey)
	require.NotEqual(t, first.PublicCode, second.PublicCode)
	require.False(t, strings.Contains(first.PublicCode, "ag"))
	require.False(t, strings.Contains(second.PublicCode, "ag"))
}

func TestShopLinkServiceCreateLinkRetriesPublicCodeRace(t *testing.T) {
	db := setupShopLinkServiceTestDB(t)
	serviceDB := db.Session(&gorm.Session{SkipDefaultTransaction: true})
	service := NewShopLinkService(serviceDB)

	callbackName := "test:insert_conflicting_shop_public_code"
	injectedConflict := false
	require.NoError(t, serviceDB.Callback().Create().Before("gorm:create").Register(callbackName, func(tx *gorm.DB) {
		link, ok := tx.Statement.Dest.(*models.ShopLink)
		if !ok || injectedConflict || link.OwnerID != "race-agent" {
			return
		}
		injectedConflict = true
		require.NoError(t, tx.Exec(`
			INSERT INTO shop_links (id, app_id, owner_type, owner_id, sequence, raw_key, public_code, status, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
		`, "race-conflict-id", "Hex-conflict-0001", models.ShopLinkOwnerAgent, "other-agent", 1, "race-conflict-raw", link.PublicCode, models.ShopLinkStatusActive).Error)
	}))
	t.Cleanup(func() {
		require.NoError(t, serviceDB.Callback().Create().Remove(callbackName))
	})

	link, err := service.CreateLink("Hex-e678-4225", models.ShopLinkOwnerAgent, "race-agent", "")
	require.NoError(t, err)
	require.True(t, injectedConflict)
	require.NotEqual(t, "race-conflict-id", link.ID)

	var codes []string
	require.NoError(t, db.Model(&models.ShopLink{}).Order("public_code").Pluck("public_code", &codes).Error)
	require.Len(t, codes, 2)
	require.NotEqual(t, codes[0], codes[1])
}

func TestShopLinkServiceCreateLinkRetriesRawKeyRace(t *testing.T) {
	db := setupShopLinkServiceTestDB(t)
	serviceDB := db.Session(&gorm.Session{SkipDefaultTransaction: true})
	service := NewShopLinkService(serviceDB)

	callbackName := "test:insert_conflicting_shop_raw_key"
	injectedConflict := false
	require.NoError(t, serviceDB.Callback().Create().Before("gorm:create").Register(callbackName, func(tx *gorm.DB) {
		link, ok := tx.Statement.Dest.(*models.ShopLink)
		if !ok || injectedConflict || link.OwnerID != "raw-key-agent" {
			return
		}
		injectedConflict = true
		require.NoError(t, tx.Exec(`
			INSERT INTO shop_links (id, app_id, owner_type, owner_id, sequence, raw_key, public_code, status, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
		`, "raw-key-conflict-id", link.AppID, link.OwnerType, link.OwnerID, link.Sequence, link.RawKey, "mora-8567", models.ShopLinkStatusActive).Error)
	}))
	t.Cleanup(func() {
		require.NoError(t, serviceDB.Callback().Create().Remove(callbackName))
	})

	link, err := service.CreateLink("Hex-e678-4225", models.ShopLinkOwnerAgent, "raw-key-agent", "")
	require.NoError(t, err)
	require.True(t, injectedConflict)
	require.Equal(t, 2, link.Sequence)
	require.Equal(t, "e678-4225-ag02", link.RawKey)

	var links []models.ShopLink
	require.NoError(t, db.Where("app_id = ? AND owner_type = ? AND owner_id = ?", "Hex-e678-4225", models.ShopLinkOwnerAgent, "raw-key-agent").Order("sequence ASC").Find(&links).Error)
	require.Len(t, links, 2)
	require.Equal(t, "e678-4225-ag01", links[0].RawKey)
	require.Equal(t, "e678-4225-ag02", links[1].RawKey)
}

func TestShopLinkServiceCreateLinkReturnsTakenAfterPublicCodeRetryExhausted(t *testing.T) {
	db := setupShopLinkServiceTestDB(t)
	serviceDB := db.Session(&gorm.Session{SkipDefaultTransaction: true})
	service := NewShopLinkService(serviceDB)

	callbackName := "test:exhaust_conflicting_shop_public_code"
	injectedConflicts := 0
	require.NoError(t, serviceDB.Callback().Create().Before("gorm:create").Register(callbackName, func(tx *gorm.DB) {
		link, ok := tx.Statement.Dest.(*models.ShopLink)
		if !ok || link.OwnerID != "always-conflict-agent" {
			return
		}
		injectedConflicts++
		require.NoError(t, tx.Exec(`
			INSERT INTO shop_links (id, app_id, owner_type, owner_id, sequence, raw_key, public_code, status, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
		`, "exhaust-conflict-id-"+link.PublicCode, "Hex-conflict-0002", models.ShopLinkOwnerAgent, "other-agent", injectedConflicts, "exhaust-conflict-raw-"+link.PublicCode, link.PublicCode, models.ShopLinkStatusActive).Error)
	}))
	t.Cleanup(func() {
		require.NoError(t, serviceDB.Callback().Create().Remove(callbackName))
	})

	link, err := service.CreateLink("Hex-e678-4225", models.ShopLinkOwnerAgent, "always-conflict-agent", "")
	require.ErrorIs(t, err, ErrShopAliasTaken)
	require.Nil(t, link)
	require.Equal(t, createShopLinkMaxAttempts, injectedConflicts)

	var count int64
	require.NoError(t, db.Model(&models.ShopLink{}).Where("owner_id = ?", "always-conflict-agent").Count(&count).Error)
	require.Zero(t, count)
}

func TestShopLinkServiceResolveRejectsOldAppIDAfterReset(t *testing.T) {
	db := setupShopLinkServiceTestDB(t)
	service := NewShopLinkService(db)
	require.NoError(t, db.Create(&models.App{
		AppID:         "Hex-e678-4225",
		UserID:        "admin-owner",
		Name:          "Demo",
		Status:        "active",
		MarketEnabled: true,
	}).Error)
	link, err := service.EnsureDefaultAdminLink("Hex-e678-4225", "admin-owner")
	require.NoError(t, err)

	require.NoError(t, db.Model(&models.App{}).Where("app_id = ?", "Hex-e678-4225").Update("app_id", "Hex-9999-0001").Error)

	_, _, err = service.Resolve(link.PublicCode)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
}

func TestShopLinkServiceResolvesLegacyLongCode(t *testing.T) {
	db := setupShopLinkServiceTestDB(t)
	service := NewShopLinkService(db)
	require.NoError(t, db.Create(&models.App{
		AppID:         "Hex-e678-4225",
		UserID:        "admin-owner",
		Name:          "Demo",
		Status:        "active",
		MarketEnabled: true,
	}).Error)

	legacy := "6f0086bb9de84a19b3f343699cdc1eba"
	link, err := service.CreateLink("Hex-e678-4225", models.ShopLinkOwnerAdmin, "admin-owner", legacy)
	require.NoError(t, err)

	app, resolved, err := service.Resolve(legacy)
	require.NoError(t, err)
	require.Equal(t, "Hex-e678-4225", app.AppID)
	require.Equal(t, link.PublicCode, resolved.PublicCode)
	require.NotNil(t, resolved.LegacyCode)
	require.Equal(t, legacy, *resolved.LegacyCode)
}
