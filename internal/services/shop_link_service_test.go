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
