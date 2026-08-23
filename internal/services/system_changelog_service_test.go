/******************************************************************************
 *  File: internal/services/system_changelog_service_test.go
 *  Description: Unit tests for system_changelog_service module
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

func setupSystemChangelogServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.Changelog{}))
	return db
}

func TestSystemChangelogServiceLoadLegacyDBItemsOrdersLimitsAndParsesChanges(t *testing.T) {
	db := setupSystemChangelogServiceTestDB(t)
	service := NewSystemChangelogService(db)
	baseTime := time.Date(2026, 5, 14, 10, 0, 0, 0, time.UTC)

	for i := 0; i < 101; i++ {
		require.NoError(t, db.Create(&models.Changelog{
			ChangelogID: fmt.Sprintf("changelog-%03d", i),
			Version:     fmt.Sprintf("1.0.%d", i),
			Date:        "2026-05-14",
			Tag:         "latest",
			Changes:     `[{"type":"feature","desc":"新增能力"}]`,
			CreatedAt:   baseTime.Add(time.Duration(i) * time.Minute),
		}).Error)
	}

	items, err := service.LoadLegacyDBItems()
	require.NoError(t, err)
	require.Len(t, items, 100)
	require.Equal(t, "changelog-100", items[0].ID)
	require.Equal(t, "1.0.100", items[0].Version)
	require.Equal(t, "latest", items[0].Tag)
	require.Len(t, items[0].Changes, 1)
	require.Equal(t, "feature", items[0].Changes[0].Type)
	require.Equal(t, "新增能力", items[0].Changes[0].Desc)
	require.Equal(t, "changelog-001", items[99].ID)
}

func TestSystemChangelogServiceLoadLegacyDBItemsAllowsEmptyChanges(t *testing.T) {
	db := setupSystemChangelogServiceTestDB(t)
	service := NewSystemChangelogService(db)

	require.NoError(t, db.Create(&models.Changelog{
		ChangelogID: "changelog-empty",
		Version:     "1.0.0",
		Date:        "2026-05-14",
		Tag:         "stable",
	}).Error)

	items, err := service.LoadLegacyDBItems()
	require.NoError(t, err)
	require.Len(t, items, 1)
	require.Empty(t, items[0].Changes)
}

func TestSystemChangelogServiceLoadLegacyDBItemsRejectsInvalidChangesJSON(t *testing.T) {
	db := setupSystemChangelogServiceTestDB(t)
	service := NewSystemChangelogService(db)

	require.NoError(t, db.Create(&models.Changelog{
		ChangelogID: "changelog-invalid",
		Version:     "1.0.0",
		Date:        "2026-05-14",
		Changes:     `{"invalid"`,
	}).Error)

	items, err := service.LoadLegacyDBItems()
	require.NoError(t, err)
	require.Empty(t, items)
}

func TestSystemChangelogServiceLoadLegacyDBItemsSkipsMalformedRowsAndOrdersTies(t *testing.T) {
	db := setupSystemChangelogServiceTestDB(t)
	service := NewSystemChangelogService(db)
	createdAt := time.Date(2026, 5, 14, 10, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create([]models.Changelog{
		{ChangelogID: "changelog-a", Version: "1.0.1", Date: "2026-05-14", Changes: `[{"type":"fix","desc":"a"}]`, CreatedAt: createdAt},
		{ChangelogID: "changelog-b", Version: "1.0.2", Date: "2026-05-14", Changes: `{"invalid"`, CreatedAt: createdAt},
		{ChangelogID: "changelog-c", Version: "1.0.3", Date: "2026-05-14", Changes: `[{"type":"feature","desc":"c"}]`, CreatedAt: createdAt},
	}).Error)

	items, err := service.LoadLegacyDBItems()
	require.NoError(t, err)
	require.Equal(t, []string{"changelog-c", "changelog-a"}, []string{items[0].ID, items[1].ID})
}
