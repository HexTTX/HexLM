/******************************************************************************
 *  File: internal/services/client_storage_service_test.go
 *  Description: Unit tests for client_storage_service module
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
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupClientStorageServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared&_pragma=busy_timeout%3D5000"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.UserStorage{}))
	return db
}

func TestClientStorageKeyScopeDoesNotUseDialectSpecificQuoting(t *testing.T) {
	require.NotContains(t, clientStorageScopeCondition, "`")
}

func TestClientStorageServiceSetCreatesAndUpdatesValue(t *testing.T) {
	db := setupClientStorageServiceTestDB(t)
	service := NewClientStorageService(db)
	now := time.Date(2026, 5, 14, 10, 0, 0, 0, time.UTC)

	created, err := service.Set(ClientStorageSetInput{
		AppID:         "app-storage-set",
		LicenseUserID: "user-storage-set",
		Key:           "settings",
		Value:         "first",
		Now:           now,
	})
	require.NoError(t, err)
	require.Equal(t, "settings", created.Key)
	require.Equal(t, int64(5), created.Size)
	require.Equal(t, now, created.UpdatedAt)

	updated, err := service.Set(ClientStorageSetInput{
		AppID:         "app-storage-set",
		LicenseUserID: "user-storage-set",
		Key:           "settings",
		Value:         "second-value",
		Now:           now.Add(time.Minute),
	})
	require.NoError(t, err)
	require.Equal(t, int64(len("second-value")), updated.Size)

	var count int64
	require.NoError(t, db.Model(&models.UserStorage{}).
		Where("app_id = ? AND license_user_id = ? AND `key` = ?", "app-storage-set", "user-storage-set", "settings").
		Count(&count).Error)
	require.Equal(t, int64(1), count)

	got, err := service.Get("app-storage-set", "user-storage-set", "settings")
	require.NoError(t, err)
	require.Equal(t, "second-value", got.Value)
	require.Equal(t, int64(len("second-value")), got.Size)
	require.Equal(t, now.Add(time.Minute), got.UpdatedAt)
}

func TestClientStorageServiceSetRejectsValueTooLarge(t *testing.T) {
	db := setupClientStorageServiceTestDB(t)
	service := NewClientStorageService(db)

	_, err := service.Set(ClientStorageSetInput{
		AppID:         "app-storage-large",
		LicenseUserID: "user-storage-large",
		Key:           "large",
		Value:         string(make([]byte, ClientStorageMaxValueSize+1)),
	})
	require.True(t, errors.Is(err, ErrClientStorageValueTooLarge))
}

func TestReviewCLD022ClientStorageBoundsKeyCardinalityAndList(t *testing.T) {
	db := setupClientStorageServiceTestDB(t)
	service := NewClientStorageService(db)
	appID := "app-storage-cardinality"
	userID := "user-storage-cardinality"

	for index := 0; index < ClientStorageMaxKeys; index++ {
		_, err := service.Set(ClientStorageSetInput{
			AppID:         appID,
			LicenseUserID: userID,
			Key:           "key-" + strconv.Itoa(index),
			Value:         "x",
		})
		require.NoError(t, err, index)
	}

	_, err := service.Set(ClientStorageSetInput{
		AppID:         appID,
		LicenseUserID: userID,
		Key:           "key-overflow",
		Value:         "x",
	})
	require.ErrorIs(t, err, ErrClientStorageKeyLimitExceeded)

	result, err := service.List(appID, userID)
	require.NoError(t, err)
	require.Len(t, result.Items, ClientStorageMaxKeys)
	require.Equal(t, ClientStorageMaxKeys, result.MaxKeys)

	legacy := models.UserStorage{AppID: appID, LicenseUserID: userID, Key: "legacy-overflow", Value: "x", Size: 1}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&legacy).Error)
	_, err = service.List(appID, userID)
	require.ErrorIs(t, err, ErrClientStorageKeyLimitExceeded)
}

func TestClientStorageServiceSetRejectsQuotaExceededButExcludesCurrentKey(t *testing.T) {
	db := setupClientStorageServiceTestDB(t)
	service := NewClientStorageService(db)
	appID := "app-storage-quota"
	userID := "user-storage-quota"

	require.NoError(t, db.Create(&models.UserStorage{
		AppID:         appID,
		LicenseUserID: userID,
		Key:           "existing",
		Value:         "existing",
		Size:          ClientStorageMaxTotalSize - 10,
	}).Error)
	require.NoError(t, db.Create(&models.UserStorage{
		AppID:         appID,
		LicenseUserID: userID,
		Key:           "current",
		Value:         "old",
		Size:          20,
	}).Error)

	updated, err := service.Set(ClientStorageSetInput{
		AppID:         appID,
		LicenseUserID: userID,
		Key:           "current",
		Value:         "1234567890",
	})
	require.NoError(t, err)
	require.Equal(t, int64(10), updated.Size)

	_, err = service.Set(ClientStorageSetInput{
		AppID:         appID,
		LicenseUserID: userID,
		Key:           "new",
		Value:         "1",
	})
	require.True(t, errors.Is(err, ErrClientStorageQuotaExceeded))
}

func TestClientStorageServiceConcurrentSetDoesNotExceedQuota(t *testing.T) {
	db := setupClientStorageServiceTestDB(t)
	service := NewClientStorageService(db)
	appID := "app-storage-concurrent-quota"
	userID := "user-storage-concurrent-quota"
	value := strings.Repeat("x", int(ClientStorageMaxValueSize))
	require.NoError(t, db.Create(&models.UserStorage{
		AppID:         appID,
		LicenseUserID: userID,
		Key:           "existing",
		Size:          ClientStorageMaxTotalSize - 2*ClientStorageMaxValueSize + 1,
	}).Error)

	callbackName := "test:client-storage-quota-read-barrier"
	arrived := make(chan struct{}, 2)
	release := make(chan struct{})
	var barrier sync.Mutex
	blockedReads := 0
	require.NoError(t, db.Callback().Row().After("gorm:row").Register(callbackName, func(tx *gorm.DB) {
		if tx.Statement.Table != "user_storage" || len(tx.Statement.Selects) != 1 || tx.Statement.Selects[0] != "COALESCE(SUM(size), 0)" {
			return
		}

		barrier.Lock()
		if blockedReads >= 2 {
			barrier.Unlock()
			return
		}
		blockedReads++
		arrived <- struct{}{}
		barrier.Unlock()
		<-release
	}))
	t.Cleanup(func() {
		require.NoError(t, db.Callback().Row().Remove(callbackName))
	})

	start := make(chan struct{})
	errs := make(chan error, 2)
	for _, key := range []string{"first", "second"} {
		go func(key string) {
			<-start
			_, err := service.Set(ClientStorageSetInput{
				AppID:         appID,
				LicenseUserID: userID,
				Key:           key,
				Value:         value,
			})
			errs <- err
		}(key)
	}
	close(start)

	<-arrived
	select {
	case <-arrived:
	case <-time.After(100 * time.Millisecond):
	}
	close(release)

	successes := 0
	for range 2 {
		if err := <-errs; err == nil {
			successes++
		} else {
			require.ErrorIs(t, err, ErrClientStorageQuotaExceeded)
		}
	}
	require.Equal(t, 1, successes)

	stored, err := service.List(appID, userID)
	require.NoError(t, err)
	require.LessOrEqual(t, stored.TotalSize, ClientStorageMaxTotalSize)
}

func TestClientStorageServiceGetAndDeleteReturnNotFound(t *testing.T) {
	db := setupClientStorageServiceTestDB(t)
	service := NewClientStorageService(db)

	_, err := service.Get("app-storage-missing", "user-storage-missing", "missing")
	require.True(t, errors.Is(err, ErrClientStorageNotFound))

	err = service.Delete("app-storage-missing", "user-storage-missing", "missing")
	require.True(t, errors.Is(err, ErrClientStorageNotFound))
}

func TestClientStorageServiceDeleteRemovesValue(t *testing.T) {
	db := setupClientStorageServiceTestDB(t)
	service := NewClientStorageService(db)
	appID := "app-storage-delete"
	userID := "user-storage-delete"

	require.NoError(t, db.Create(&models.UserStorage{
		AppID:         appID,
		LicenseUserID: userID,
		Key:           "token",
		Value:         "value",
		Size:          5,
	}).Error)

	require.NoError(t, service.Delete(appID, userID, "token"))
	_, err := service.Get(appID, userID, "token")
	require.True(t, errors.Is(err, ErrClientStorageNotFound))
}

func TestClientStorageServiceDeleteAllowsRecreatingKey(t *testing.T) {
	db := setupClientStorageServiceTestDB(t)
	service := NewClientStorageService(db)
	appID := "app-storage-recreate"
	userID := "user-storage-recreate"

	require.NoError(t, db.Create(&models.UserStorage{
		AppID:         appID,
		LicenseUserID: userID,
		Key:           "token",
		Value:         "old",
		Size:          3,
	}).Error)
	require.NoError(t, service.Delete(appID, userID, "token"))

	created, err := service.Set(ClientStorageSetInput{
		AppID:         appID,
		LicenseUserID: userID,
		Key:           "token",
		Value:         "new",
	})
	require.NoError(t, err)
	require.Equal(t, "token", created.Key)

	var count int64
	require.NoError(t, db.Unscoped().Model(&models.UserStorage{}).
		Where("app_id = ? AND license_user_id = ? AND `key` = ?", appID, userID, "token").
		Count(&count).Error)
	require.EqualValues(t, 1, count)
	got, err := service.Get(appID, userID, "token")
	require.NoError(t, err)
	require.Equal(t, "new", got.Value)
}

func TestClientStorageServiceListReturnsItemsAndTotalSize(t *testing.T) {
	db := setupClientStorageServiceTestDB(t)
	service := NewClientStorageService(db)
	appID := "app-storage-list"
	userID := "user-storage-list"
	now := time.Now()

	require.NoError(t, db.Create(&models.UserStorage{
		AppID:         appID,
		LicenseUserID: userID,
		Key:           "older",
		Value:         "aaa",
		Size:          3,
		UpdatedAt:     now.Add(-time.Hour),
	}).Error)
	require.NoError(t, db.Create(&models.UserStorage{
		AppID:         appID,
		LicenseUserID: userID,
		Key:           "newer",
		Value:         "bbbb",
		Size:          4,
		UpdatedAt:     now,
	}).Error)
	require.NoError(t, db.Create(&models.UserStorage{
		AppID:         "other-app",
		LicenseUserID: userID,
		Key:           "ignored",
		Value:         "ignored",
		Size:          100,
	}).Error)

	result, err := service.List(appID, userID)
	require.NoError(t, err)
	require.Len(t, result.Items, 2)
	require.Equal(t, "newer", result.Items[0].Key)
	require.Equal(t, "older", result.Items[1].Key)
	require.Equal(t, int64(7), result.TotalSize)
	require.Equal(t, ClientStorageMaxTotalSize, result.MaxSize)
}
