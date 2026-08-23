/******************************************************************************
 *  File: internal/services/error_code_mapping_service_test.go
 *  Description: Unit tests for error_code_mapping_service module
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
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupErrorCodeMappingServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.ErrorCodeMapping{}))
	return db
}

func createErrorCodeApp(t *testing.T, db *gorm.DB, app models.App) {
	t.Helper()
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)
}

func createErrorCodeMapping(t *testing.T, db *gorm.DB, mapping models.ErrorCodeMapping) {
	t.Helper()
	require.NoError(t, db.Create(&mapping).Error)
}

func TestErrorCodeMappingServiceListMappingsForOwnerChecksOwnership(t *testing.T) {
	db := setupErrorCodeMappingServiceTestDB(t)
	service := NewErrorCodeMappingService(db)
	createErrorCodeApp(t, db, models.App{AppID: "app-1", UserID: "owner-1", Name: "App 1", Status: "active"})
	createErrorCodeMapping(t, db, models.ErrorCodeMapping{AppID: "app-1", OriginalCode: 100, MappedCode: 9100})

	mappings, err := service.ListMappingsForOwner("owner-1", "app-1")
	require.NoError(t, err)
	require.Equal(t, 9100, mappings[100])

	_, err = service.ListMappingsForOwner("owner-2", "app-1")
	require.ErrorIs(t, err, ErrErrorCodeAppNotFound)
}

func TestErrorCodeMappingServiceListActiveAppMappingsRequiresActiveApp(t *testing.T) {
	db := setupErrorCodeMappingServiceTestDB(t)
	service := NewErrorCodeMappingService(db)
	createErrorCodeApp(t, db, models.App{AppID: "active-app", UserID: "owner-1", Name: "Active", Status: "active"})
	createErrorCodeApp(t, db, models.App{AppID: "inactive-app", UserID: "owner-1", Name: "Inactive", Status: "inactive"})
	createErrorCodeMapping(t, db, models.ErrorCodeMapping{AppID: "active-app", OriginalCode: 100, MappedCode: 9100})

	mappings, err := service.ListActiveAppMappings("active-app")
	require.NoError(t, err)
	require.Equal(t, 9100, mappings[100])

	_, err = service.ListActiveAppMappings("inactive-app")
	require.ErrorIs(t, err, ErrErrorCodeActiveAppNotFound)
}

func TestErrorCodeMappingServiceListActiveAppMappingsPreservesDatabaseErrors(t *testing.T) {
	db := setupErrorCodeMappingServiceTestDB(t)
	service := NewErrorCodeMappingService(db)
	createErrorCodeApp(t, db, models.App{AppID: "active-app", UserID: "owner-1", Name: "Active", Status: "active"})

	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	_, err = service.ListActiveAppMappings("active-app")
	require.Error(t, err)
	require.NotErrorIs(t, err, ErrErrorCodeActiveAppNotFound)
}

func TestErrorCodeMappingServiceListRuntimeMappingsReturnsMappings(t *testing.T) {
	db := setupErrorCodeMappingServiceTestDB(t)
	service := NewErrorCodeMappingService(db)
	createErrorCodeMapping(t, db, models.ErrorCodeMapping{ID: 101, AppID: "runtime-app", OriginalCode: 100, MappedCode: 9100})
	createErrorCodeMapping(t, db, models.ErrorCodeMapping{ID: 102, AppID: "runtime-app", OriginalCode: 101, MappedCode: 9101})
	createErrorCodeMapping(t, db, models.ErrorCodeMapping{ID: 103, AppID: "other-app", OriginalCode: 100, MappedCode: 9900})

	mappings, err := service.ListRuntimeMappings("runtime-app")
	require.NoError(t, err)
	require.Equal(t, map[int]int{100: 9100, 101: 9101}, mappings)
}

func TestErrorCodeMappingServiceListRuntimeMappingsReturnsEmptyMap(t *testing.T) {
	db := setupErrorCodeMappingServiceTestDB(t)
	service := NewErrorCodeMappingService(db)

	mappings, err := service.ListRuntimeMappings("missing-app")
	require.NoError(t, err)
	require.Empty(t, mappings)
}

func TestErrorCodeMappingServiceSaveMappingCreatesUpdatesAndRejectsConflict(t *testing.T) {
	db := setupErrorCodeMappingServiceTestDB(t)
	service := NewErrorCodeMappingService(db)
	createErrorCodeApp(t, db, models.App{AppID: "app-1", UserID: "owner-1", Name: "App 1", Status: "active"})

	mapping, err := service.SaveMapping("owner-1", SaveErrorCodeMappingInput{
		AppID:        "app-1",
		OriginalCode: 100,
		MappedCode:   9100,
	})
	require.NoError(t, err)
	require.Equal(t, 9100, mapping.MappedCode)

	mapping, err = service.SaveMapping("owner-1", SaveErrorCodeMappingInput{
		AppID:        "app-1",
		OriginalCode: 100,
		MappedCode:   9200,
	})
	require.NoError(t, err)
	require.Equal(t, 9200, mapping.MappedCode)

	_, err = service.SaveMapping("owner-1", SaveErrorCodeMappingInput{
		AppID:        "app-1",
		OriginalCode: 101,
		MappedCode:   9200,
	})
	var conflict *ErrorCodeMappedConflictError
	require.True(t, errors.As(err, &conflict))
	require.Equal(t, 9200, conflict.MappedCode)
}

func TestErrorCodeMappingServiceBatchSaveMappingsValidatesAndUpserts(t *testing.T) {
	db := setupErrorCodeMappingServiceTestDB(t)
	service := NewErrorCodeMappingService(db)
	now := time.Date(2026, 5, 14, 10, 0, 0, 0, time.UTC)
	createErrorCodeApp(t, db, models.App{AppID: "app-1", UserID: "owner-1", Name: "App 1", Status: "active"})
	createErrorCodeMapping(t, db, models.ErrorCodeMapping{AppID: "app-1", OriginalCode: 100, MappedCode: 9100})

	err := service.BatchSaveMappings("owner-1", "app-1", map[string]int{
		"100": 9200,
		"101": 9300,
	}, now)
	require.NoError(t, err)

	mappings, err := service.ListMappingsForOwner("owner-1", "app-1")
	require.NoError(t, err)
	require.Equal(t, 9200, mappings[100])
	require.Equal(t, 9300, mappings[101])

	err = service.BatchSaveMappings("owner-1", "app-1", map[string]int{
		"102": 9400,
		"103": 9400,
	}, now)
	require.ErrorIs(t, err, ErrErrorCodeMappedDuplicate)
}

func TestErrorCodeMappingServiceBatchSaveMappingsUsesDatabaseAssignedIDs(t *testing.T) {
	db := setupErrorCodeMappingServiceTestDB(t)
	service := NewErrorCodeMappingService(db)
	createErrorCodeApp(t, db, models.App{AppID: "app-1", UserID: "owner-1", Name: "App 1", Status: "active"})
	createErrorCodeMapping(t, db, models.ErrorCodeMapping{ID: 100, AppID: "app-1", OriginalCode: 100, MappedCode: 9100})

	require.NoError(t, service.BatchSaveMappings("owner-1", "app-1", map[string]int{
		"101": 9200,
	}, time.Date(2026, 5, 14, 10, 0, 0, 0, time.UTC)))

	var mapping models.ErrorCodeMapping
	require.NoError(t, db.Where("app_id = ? AND original_code = ?", "app-1", 101).First(&mapping).Error)
	require.Equal(t, uint(101), mapping.ID)
}

func TestErrorCodeMappingServiceBatchSaveMappingsRejectsInvalidOriginalCode(t *testing.T) {
	db := setupErrorCodeMappingServiceTestDB(t)
	service := NewErrorCodeMappingService(db)
	createErrorCodeApp(t, db, models.App{AppID: "app-1", UserID: "owner-1", Name: "App 1", Status: "active"})

	err := service.BatchSaveMappings("owner-1", "app-1", map[string]int{
		"invalid": 9100,
	}, time.Date(2026, 5, 14, 10, 0, 0, 0, time.UTC))
	require.ErrorIs(t, err, ErrErrorCodeInvalidOriginalCode)

	var count int64
	require.NoError(t, db.Model(&models.ErrorCodeMapping{}).Where("app_id = ?", "app-1").Count(&count).Error)
	require.Zero(t, count)
}

func TestErrorCodeMappingServiceBatchSaveMappingsRollsBackOnWriteFailure(t *testing.T) {
	db := setupErrorCodeMappingServiceTestDB(t)
	service := NewErrorCodeMappingService(db)
	createErrorCodeApp(t, db, models.App{AppID: "app-1", UserID: "owner-1", Name: "App 1", Status: "active"})

	callbackName := "test:error-code-mapping-second-create-failure"
	createCount := 0
	require.NoError(t, db.Callback().Create().Before("gorm:create").Register(callbackName, func(tx *gorm.DB) {
		if _, ok := tx.Statement.Dest.(*models.ErrorCodeMapping); !ok {
			return
		}
		createCount++
		if createCount == 2 {
			_ = tx.AddError(errors.New("forced error-code mapping create failure"))
		}
	}))
	t.Cleanup(func() {
		require.NoError(t, db.Callback().Create().Remove(callbackName))
	})

	err := service.BatchSaveMappings("owner-1", "app-1", map[string]int{
		"100": 9100,
		"101": 9101,
	}, time.Date(2026, 5, 14, 10, 0, 0, 0, time.UTC))
	require.Error(t, err)

	var count int64
	require.NoError(t, db.Model(&models.ErrorCodeMapping{}).Where("app_id = ?", "app-1").Count(&count).Error)
	require.Zero(t, count)
}

func TestErrorCodeMappingServiceGenerateRandomMappingsReusesExistingAndCreatesDefaults(t *testing.T) {
	db := setupErrorCodeMappingServiceTestDB(t)
	service := NewErrorCodeMappingService(db)
	now := time.Date(2026, 5, 14, 10, 0, 0, 0, time.UTC)
	createErrorCodeApp(t, db, models.App{AppID: "app-1", UserID: "owner-1", Name: "App 1", Status: "active"})
	createErrorCodeMapping(t, db, models.ErrorCodeMapping{AppID: "app-1", OriginalCode: 100, MappedCode: 9100})

	mappings, err := service.GenerateRandomMappings("owner-1", "app-1", now)
	require.NoError(t, err)
	require.Equal(t, 9100, mappings[100])
	require.Len(t, mappings, len(models.GetDefaultMappings()))

	var count int64
	require.NoError(t, db.Model(&models.ErrorCodeMapping{}).Where("app_id = ?", "app-1").Count(&count).Error)
	require.Equal(t, int64(len(models.GetDefaultMappings())), count)
}

func TestErrorCodeMappingServiceGenerateRandomMappingsUsesDatabaseAssignedIDs(t *testing.T) {
	db := setupErrorCodeMappingServiceTestDB(t)
	service := NewErrorCodeMappingService(db)
	createErrorCodeApp(t, db, models.App{AppID: "app-1", UserID: "owner-1", Name: "App 1", Status: "active"})
	createErrorCodeMapping(t, db, models.ErrorCodeMapping{ID: 200, AppID: "app-1", OriginalCode: 100, MappedCode: 9100})

	_, err := service.GenerateRandomMappings("owner-1", "app-1", time.Date(2026, 5, 14, 10, 0, 0, 0, time.UTC))
	require.NoError(t, err)

	var mappings []models.ErrorCodeMapping
	require.NoError(t, db.Where("app_id = ?", "app-1").Order("id ASC").Find(&mappings).Error)
	require.Equal(t, uint(200), mappings[0].ID)
	for index, mapping := range mappings[1:] {
		require.Equal(t, uint(201+index), mapping.ID)
	}
}

func TestErrorCodeMappingServiceDeleteMapping(t *testing.T) {
	db := setupErrorCodeMappingServiceTestDB(t)
	service := NewErrorCodeMappingService(db)
	createErrorCodeApp(t, db, models.App{AppID: "app-1", UserID: "owner-1", Name: "App 1", Status: "active"})
	createErrorCodeMapping(t, db, models.ErrorCodeMapping{AppID: "app-1", OriginalCode: 100, MappedCode: 9100})

	err := service.DeleteMapping("owner-1", "app-1", 100)
	require.NoError(t, err)

	mappings, err := service.ListMappingsForOwner("owner-1", "app-1")
	require.NoError(t, err)
	require.NotContains(t, mappings, 100)
}
