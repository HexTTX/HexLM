package services

import (
	"testing"

	"hexmlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupAppOwnershipServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}))
	return db
}

func TestAppOwnershipServiceOwnsAppReturnsTrueForOwner(t *testing.T) {
	db := setupAppOwnershipServiceTestDB(t)
	service := NewAppOwnershipService(db)

	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID:  "app-owned",
		UserID: "owner-1",
		Name:   "Owned App",
	}).Error)

	require.True(t, service.OwnsApp("owner-1", "app-owned"))
}

func TestAppOwnershipServiceOwnsAppReturnsFalseForMissingApp(t *testing.T) {
	db := setupAppOwnershipServiceTestDB(t)
	service := NewAppOwnershipService(db)

	require.False(t, service.OwnsApp("owner-1", "missing-app"))
}

func TestAppOwnershipServiceOwnsAppReturnsFalseForOtherOwner(t *testing.T) {
	db := setupAppOwnershipServiceTestDB(t)
	service := NewAppOwnershipService(db)

	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&models.App{
		AppID:  "app-owned-by-other",
		UserID: "owner-2",
		Name:   "Other App",
	}).Error)

	require.False(t, service.OwnsApp("owner-1", "app-owned-by-other"))
}

func TestAppOwnershipServiceOwnsAppReturnsFalseForEmptyInputs(t *testing.T) {
	db := setupAppOwnershipServiceTestDB(t)
	service := NewAppOwnershipService(db)

	require.False(t, service.OwnsApp("", "app-owned"))
	require.False(t, service.OwnsApp("owner-1", ""))
}
