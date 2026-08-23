/******************************************************************************
 *  File: internal/services/client_cloud_push_service_test.go
 *  Description: Unit tests for client_cloud_push_service module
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

func setupClientCloudPushServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.CloudPush{}, &models.CloudPushReceipt{}))
	return db
}

func TestClientCloudPushServiceListFiltersTargetsTypeAndPagination(t *testing.T) {
	db := setupClientCloudPushServiceTestDB(t)
	service := NewClientCloudPushService(db)
	now := time.Date(2026, 5, 14, 10, 0, 0, 0, time.UTC)
	appID := "app-cloud-push-list"
	userID := "user-cloud-push-list"
	deviceID := "device-cloud-push-list"

	pushes := []models.CloudPush{
		{ID: "push-all-old", AppID: appID, UserID: "admin", Title: "all old", Type: "message", TargetType: "all", Status: models.CloudPushStatusSent, SentAt: timePtr(now.Add(-3 * time.Hour))},
		{ID: "push-user", AppID: appID, UserID: "admin", Title: "user", Type: "message", TargetType: "user", TargetValue: "other," + userID, Status: models.CloudPushStatusSent, SentAt: timePtr(now.Add(-2 * time.Hour))},
		{ID: "push-device", AppID: appID, UserID: "admin", Title: "device", Type: "message", TargetType: "device", TargetValue: deviceID, Status: models.CloudPushStatusSent, SentAt: timePtr(now.Add(-time.Hour))},
		{ID: "push-command", AppID: appID, UserID: "admin", Title: "command", Type: "command", TargetType: "all", Status: models.CloudPushStatusSent, SentAt: timePtr(now)},
		{ID: "push-wrong-user", AppID: appID, UserID: "admin", Title: "wrong user", Type: "message", TargetType: "user", TargetValue: "other-user", Status: models.CloudPushStatusSent, SentAt: timePtr(now)},
		{ID: "push-pending", AppID: appID, UserID: "admin", Title: "pending", Type: "message", TargetType: "all", Status: models.CloudPushStatusPending, SentAt: timePtr(now)},
		{ID: "push-other-app", AppID: "other-app", UserID: "admin", Title: "other app", Type: "message", TargetType: "all", Status: models.CloudPushStatusSent, SentAt: timePtr(now)},
	}
	require.NoError(t, db.Create(&pushes).Error)

	result, err := service.List(ClientCloudPushListInput{
		AppID:    appID,
		UserID:   userID,
		DeviceID: deviceID,
		Page:     1,
		PageSize: 2,
		Type:     "message",
	})
	require.NoError(t, err)
	require.Equal(t, int64(3), result.Total)
	require.Len(t, result.Items, 2)
	require.Equal(t, "push-device", result.Items[0].ID)
	require.Equal(t, "push-user", result.Items[1].ID)

	result, err = service.List(ClientCloudPushListInput{
		AppID:    appID,
		UserID:   userID,
		DeviceID: deviceID,
		Page:     2,
		PageSize: 2,
		Type:     "message",
	})
	require.NoError(t, err)
	require.Equal(t, int64(3), result.Total)
	require.Len(t, result.Items, 1)
	require.Equal(t, "push-all-old", result.Items[0].ID)
}

func TestClientCloudPushServiceListRejectsInvalidPagination(t *testing.T) {
	service := NewClientCloudPushService(setupClientCloudPushServiceTestDB(t))
	for _, input := range []ClientCloudPushListInput{
		{Page: 0, PageSize: 1},
		{Page: 1, PageSize: 0},
		{Page: 1, PageSize: clientCloudPushMaxPageSize + 1},
		{Page: clientCloudPushMaxPage + 1, PageSize: 1},
	} {
		result, err := service.List(input)
		require.ErrorIs(t, err, ErrClientCloudPushInvalidPagination)
		require.Nil(t, result)
	}
}

func TestClientCloudPushServiceUsesOneTargetNormalizationForListAndRead(t *testing.T) {
	db := setupClientCloudPushServiceTestDB(t)
	service := NewClientCloudPushService(db)
	now := time.Date(2026, 5, 14, 10, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&models.CloudPush{
		ID: "push-spaced-target", AppID: "app-spaced-target", UserID: "admin", TargetType: "user", TargetValue: "other,u ser",
		Status: models.CloudPushStatusSent, SentAt: &now,
	}).Error)

	result, err := service.List(ClientCloudPushListInput{AppID: "app-spaced-target", UserID: "user", Page: 1, PageSize: 10})
	require.NoError(t, err)
	require.Equal(t, int64(1), result.Total)

	_, err = service.MarkRead(ClientCloudPushReadInput{AppID: "app-spaced-target", UserID: "u ser", PushID: "push-spaced-target", Now: now})
	require.NoError(t, err)
}

func TestClientCloudPushServiceListTreatsDeviceIDPatternCharactersLiterally(t *testing.T) {
	db := setupClientCloudPushServiceTestDB(t)
	service := NewClientCloudPushService(db)

	pushes := []models.CloudPush{
		{
			ID:          "push-multi-device-target",
			AppID:       "app-device-pattern",
			UserID:      "admin",
			Title:       "multi-device target",
			Type:        "message",
			TargetType:  "device",
			TargetValue: "device-a,device-b",
			Status:      models.CloudPushStatusSent,
		},
		{
			ID:          "push-single-character-target",
			AppID:       "app-device-pattern",
			UserID:      "admin",
			Title:       "single-character target",
			Type:        "message",
			TargetType:  "device",
			TargetValue: "a,b",
			Status:      models.CloudPushStatusSent,
		},
	}
	require.NoError(t, db.Create(&pushes).Error)

	for _, deviceID := range []string{"%", "_"} {
		t.Run(deviceID, func(t *testing.T) {
			result, err := service.List(ClientCloudPushListInput{
				AppID:    "app-device-pattern",
				UserID:   "user-device-pattern",
				DeviceID: deviceID,
				Page:     1,
				PageSize: 20,
			})
			require.NoError(t, err)
			require.Zero(t, result.Total)
			require.Empty(t, result.Items)
		})
	}
}

func TestClientCloudPushServiceListUnreadOnlyAndReadState(t *testing.T) {
	db := setupClientCloudPushServiceTestDB(t)
	service := NewClientCloudPushService(db)
	now := time.Date(2026, 5, 14, 10, 0, 0, 0, time.UTC)
	appID := "app-cloud-push-unread"
	userID := "user-cloud-push-unread"
	readAt := now.Add(time.Minute)

	require.NoError(t, db.Create(&[]models.CloudPush{
		{ID: "push-read", AppID: appID, UserID: "admin", Title: "read", Type: "message", TargetType: "all", Status: models.CloudPushStatusSent, SentAt: timePtr(now)},
		{ID: "push-unread", AppID: appID, UserID: "admin", Title: "unread", Type: "message", TargetType: "all", Status: models.CloudPushStatusSent, SentAt: timePtr(now.Add(time.Minute))},
	}).Error)
	require.NoError(t, db.Create(&models.CloudPushReceipt{
		AppID:         appID,
		PushID:        "push-read",
		LicenseUserID: userID,
		ReadAt:        &readAt,
	}).Error)

	allResult, err := service.List(ClientCloudPushListInput{AppID: appID, UserID: userID, Page: 1, PageSize: 20})
	require.NoError(t, err)
	require.Equal(t, int64(2), allResult.Total)
	require.Len(t, allResult.Items, 2)
	require.Equal(t, "push-unread", allResult.Items[0].ID)
	require.False(t, allResult.Items[0].Read)
	require.Equal(t, "push-read", allResult.Items[1].ID)
	require.True(t, allResult.Items[1].Read)
	require.Equal(t, readAt, *allResult.Items[1].ReadAt)

	unreadResult, err := service.List(ClientCloudPushListInput{AppID: appID, UserID: userID, Page: 1, PageSize: 20, UnreadOnly: true})
	require.NoError(t, err)
	require.Equal(t, int64(1), unreadResult.Total)
	require.Len(t, unreadResult.Items, 1)
	require.Equal(t, "push-unread", unreadResult.Items[0].ID)
}

func TestClientCloudPushServiceListIgnoresSoftDeletedReceipt(t *testing.T) {
	db := setupClientCloudPushServiceTestDB(t)
	service := NewClientCloudPushService(db)
	now := time.Date(2026, 5, 14, 10, 0, 0, 0, time.UTC)
	appID, userID := "app-cloud-push-deleted-receipt", "user-cloud-push-deleted-receipt"
	require.NoError(t, db.Create(&models.CloudPush{ID: "push-deleted-receipt", AppID: appID, UserID: "admin", Title: "deleted receipt", TargetType: "all", Status: models.CloudPushStatusSent, SentAt: &now}).Error)
	readAt := now.Add(-time.Minute)
	receipt := &models.CloudPushReceipt{AppID: appID, PushID: "push-deleted-receipt", LicenseUserID: userID, ReadAt: &readAt}
	require.NoError(t, db.Create(receipt).Error)
	require.NoError(t, db.Delete(receipt).Error)

	result, err := service.List(ClientCloudPushListInput{AppID: appID, UserID: userID, Page: 1, PageSize: 20})
	require.NoError(t, err)
	require.Len(t, result.Items, 1)
	require.False(t, result.Items[0].Read)
	require.Nil(t, result.Items[0].ReadAt)
}

func TestClientCloudPushServiceListReturnsReceiptLookupFailures(t *testing.T) {
	db := setupClientCloudPushServiceTestDB(t)
	service := NewClientCloudPushService(db)
	require.NoError(t, db.Create(&models.CloudPush{
		ID:         "push-receipt-query-failure",
		AppID:      "app-receipt-query-failure",
		UserID:     "admin",
		Title:      "receipt query failure",
		Type:       "message",
		TargetType: "all",
		Status:     models.CloudPushStatusSent,
	}).Error)

	injectedErr := errors.New("receipt query failed")
	callbackName := "test:client-cloud-push-receipt-query-failure"
	require.NoError(t, db.Callback().Query().Before("gorm:query").Register(callbackName, func(tx *gorm.DB) {
		if tx.Statement.Table == (&models.CloudPushReceipt{}).TableName() {
			_ = tx.AddError(injectedErr)
		}
	}))

	result, err := service.List(ClientCloudPushListInput{
		AppID:    "app-receipt-query-failure",
		UserID:   "user-receipt-query-failure",
		Page:     1,
		PageSize: 20,
	})

	require.NoError(t, db.Callback().Query().Remove(callbackName))
	require.ErrorIs(t, err, injectedErr)
	require.Nil(t, result)
}

func TestClientCloudPushServiceMarkReadCreatesReceiptAndIncrementsOnce(t *testing.T) {
	db := setupClientCloudPushServiceTestDB(t)
	service := NewClientCloudPushService(db)
	now := time.Date(2026, 5, 14, 10, 0, 0, 0, time.UTC)
	appID := "app-cloud-push-read"
	userID := "user-cloud-push-read"
	deviceID := "device-cloud-push-read"

	require.NoError(t, db.Create(&models.CloudPush{
		ID:          "push-read-target",
		AppID:       appID,
		UserID:      "admin",
		Title:       "target",
		Type:        "message",
		TargetType:  "device",
		TargetValue: "other," + deviceID,
		Status:      models.CloudPushStatusSent,
		ReadCount:   0,
	}).Error)

	result, err := service.MarkRead(ClientCloudPushReadInput{
		AppID:     appID,
		UserID:    userID,
		DeviceID:  deviceID,
		SessionID: "session-1",
		PushID:    "push-read-target",
		Now:       now,
	})
	require.NoError(t, err)
	require.Equal(t, "push-read-target", result.ID)
	require.Equal(t, now, result.ReadAt)

	var receipt models.CloudPushReceipt
	require.NoError(t, db.Where("push_id = ? AND license_user_id = ?", "push-read-target", userID).First(&receipt).Error)
	require.NotNil(t, receipt.ReadAt)
	require.Equal(t, now, *receipt.ReadAt)
	require.Equal(t, "session-1", receipt.SessionID)

	var push models.CloudPush
	require.NoError(t, db.First(&push, "id = ?", "push-read-target").Error)
	require.Equal(t, 1, push.ReadCount)

	secondResult, err := service.MarkRead(ClientCloudPushReadInput{
		AppID:     appID,
		UserID:    userID,
		DeviceID:  deviceID,
		SessionID: "session-2",
		PushID:    "push-read-target",
		Now:       now.Add(time.Minute),
	})
	require.NoError(t, err)
	require.Equal(t, now, secondResult.ReadAt)
	require.NoError(t, db.First(&push, "id = ?", "push-read-target").Error)
	require.Equal(t, 1, push.ReadCount)
	require.NoError(t, db.Where("push_id = ? AND license_user_id = ?", "push-read-target", userID).First(&receipt).Error)
	require.Equal(t, "session-1", receipt.SessionID)
}

func TestClientCloudPushServiceMarkReadUpdatesExistingUnreadReceipt(t *testing.T) {
	db := setupClientCloudPushServiceTestDB(t)
	service := NewClientCloudPushService(db)
	now := time.Date(2026, 5, 14, 10, 0, 0, 0, time.UTC)
	appID := "app-cloud-push-existing-unread"
	userID := "user-cloud-push-existing-unread"

	require.NoError(t, db.Create(&models.CloudPush{
		ID:         "push-existing-unread",
		AppID:      appID,
		UserID:     "admin",
		Title:      "existing unread",
		Type:       "message",
		TargetType: "all",
		Status:     models.CloudPushStatusSent,
		ReadCount:  3,
	}).Error)
	require.NoError(t, db.Create(&models.CloudPushReceipt{
		AppID:         appID,
		PushID:        "push-existing-unread",
		LicenseUserID: userID,
		SessionID:     "old-session",
	}).Error)

	_, err := service.MarkRead(ClientCloudPushReadInput{
		AppID:     appID,
		UserID:    userID,
		SessionID: "new-session",
		PushID:    "push-existing-unread",
		Now:       now,
	})
	require.NoError(t, err)

	var receipt models.CloudPushReceipt
	require.NoError(t, db.Where("push_id = ? AND license_user_id = ?", "push-existing-unread", userID).First(&receipt).Error)
	require.NotNil(t, receipt.ReadAt)
	require.Equal(t, now, *receipt.ReadAt)
	require.Equal(t, "new-session", receipt.SessionID)

	var push models.CloudPush
	require.NoError(t, db.First(&push, "id = ?", "push-existing-unread").Error)
	require.Equal(t, 4, push.ReadCount)
}

func TestClientCloudPushServiceMarkReadRestoresSoftDeletedReceipt(t *testing.T) {
	db := setupClientCloudPushServiceTestDB(t)
	service := NewClientCloudPushService(db)
	now := time.Date(2026, 5, 14, 10, 0, 0, 0, time.UTC)
	appID, userID := "app-cloud-push-restore-receipt", "user-cloud-push-restore-receipt"
	require.NoError(t, db.Create(&models.CloudPush{ID: "push-restore-receipt", AppID: appID, UserID: "admin", Title: "restore", TargetType: "all", Status: models.CloudPushStatusSent}).Error)
	receipt := &models.CloudPushReceipt{AppID: appID, PushID: "push-restore-receipt", LicenseUserID: userID}
	require.NoError(t, db.Create(receipt).Error)
	require.NoError(t, db.Delete(receipt).Error)

	_, err := service.MarkRead(ClientCloudPushReadInput{AppID: appID, UserID: userID, PushID: "push-restore-receipt", Now: now})
	require.NoError(t, err)
	var restored models.CloudPushReceipt
	require.NoError(t, db.Where("push_id = ? AND license_user_id = ?", "push-restore-receipt", userID).First(&restored).Error)
	require.False(t, restored.DeletedAt.Valid)
	require.NotNil(t, restored.ReadAt)
	var push models.CloudPush
	require.NoError(t, db.First(&push, "id = ?", "push-restore-receipt").Error)
	require.Equal(t, 1, push.ReadCount)
}

func TestClientCloudPushServiceMarkReadRejectsMissingAndNonTargetPush(t *testing.T) {
	db := setupClientCloudPushServiceTestDB(t)
	service := NewClientCloudPushService(db)
	appID := "app-cloud-push-not-found"

	_, err := service.MarkRead(ClientCloudPushReadInput{
		AppID:  appID,
		UserID: "user-missing",
		PushID: "missing",
	})
	require.True(t, errors.Is(err, ErrClientCloudPushNotFound))

	require.NoError(t, db.Create(&models.CloudPush{
		ID:          "push-other-user",
		AppID:       appID,
		UserID:      "admin",
		Title:       "other user",
		Type:        "message",
		TargetType:  "user",
		TargetValue: "other-user",
		Status:      models.CloudPushStatusSent,
	}).Error)

	_, err = service.MarkRead(ClientCloudPushReadInput{
		AppID:  appID,
		UserID: "current-user",
		PushID: "push-other-user",
	})
	require.True(t, errors.Is(err, ErrClientCloudPushNotFound))
}

func timePtr(t time.Time) *time.Time {
	return &t
}
