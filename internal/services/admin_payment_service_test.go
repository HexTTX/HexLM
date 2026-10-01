/******************************************************************************
 *  File: internal/services/admin_payment_service_test.go
 *  Description: Unit tests for admin_payment_service module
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

func setupAdminPaymentServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.PaymentChannel{}))
	return db
}

func TestAdminPaymentServiceListCreateAndGetPaymentChannels(t *testing.T) {
	db := setupAdminPaymentServiceTestDB(t)
	service := NewAdminPaymentService(db)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	channels := []models.PaymentChannel{
		{ID: "channel-later", UserID: "owner-1", Name: "Later", Code: "alipay", Type: "online", Status: models.PaymentChannelStatusActive, SortOrder: 2, CreatedAt: now.Add(time.Hour)},
		{ID: "channel-first-new", UserID: "owner-1", Name: "First New", Code: "wechat", Type: "online", Status: models.PaymentChannelStatusActive, SortOrder: 1, CreatedAt: now.Add(2 * time.Hour)},
		{ID: "channel-first-old", UserID: "owner-1", Name: "First Old", Code: "card", Type: "card", Status: models.PaymentChannelStatusActive, SortOrder: 1, CreatedAt: now},
		{ID: "channel-inactive", UserID: "owner-1", Name: "Inactive", Code: "manual", Type: "offline", Status: models.PaymentChannelStatusInactive, SortOrder: 0},
		{ID: "channel-other-owner", UserID: "owner-2", Name: "Other", Code: "alipay", Type: "online", Status: models.PaymentChannelStatusActive, SortOrder: 0},
	}
	for _, channel := range channels {
		require.NoError(t, db.Create(&channel).Error)
	}

	result, err := service.ListPaymentChannels("owner-1", AdminPaymentChannelFilters{
		Status: models.PaymentChannelStatusActive,
		Type:   "online",
	}, 1, 2)
	require.NoError(t, err)
	require.Equal(t, int64(2), result.Total)
	require.Len(t, result.Items, 2)
	require.Equal(t, "channel-first-new", result.Items[0].ID)
	require.Equal(t, "channel-later", result.Items[1].ID)

	created := &models.PaymentChannel{ID: "channel-created", UserID: "owner-1", Name: "Created", Code: "stripe", Type: "online", Status: models.PaymentChannelStatusTesting}
	require.NoError(t, service.CreatePaymentChannel(created))

	stored, err := service.GetPaymentChannelForUser("channel-created", "owner-1")
	require.NoError(t, err)
	require.Equal(t, "stripe", stored.Code)

	autoCreated := &models.PaymentChannel{UserID: "owner-1", Name: "Auto Created", Code: "manual", Type: "offline", Status: models.PaymentChannelStatusActive}
	require.NoError(t, service.CreatePaymentChannel(autoCreated))
	require.NotEmpty(t, autoCreated.ID)

	autoStored, err := service.GetPaymentChannelForUser(autoCreated.ID, "owner-1")
	require.NoError(t, err)
	require.Equal(t, "manual", autoStored.Code)

	_, err = service.GetPaymentChannelForUser("channel-other-owner", "owner-1")
	require.Error(t, err)
}

func TestAdminPaymentServiceUpdateDeleteSortAndHealthChannels(t *testing.T) {
	db := setupAdminPaymentServiceTestDB(t)
	service := NewAdminPaymentService(db)
	require.NoError(t, db.Create(&models.PaymentChannel{ID: "channel-1", UserID: "owner-1", Name: "One", Code: "alipay", Type: "online", Status: models.PaymentChannelStatusActive, SortOrder: 2}).Error)
	require.NoError(t, db.Create(&models.PaymentChannel{ID: "channel-2", UserID: "owner-1", Name: "Two", Code: "wechat", Type: "online", Status: models.PaymentChannelStatusActive, SortOrder: 1}).Error)
	require.NoError(t, db.Create(&models.PaymentChannel{ID: "channel-other", UserID: "owner-2", Name: "Other", Code: "card", Type: "card", Status: models.PaymentChannelStatusActive, SortOrder: 0}).Error)

	channel, err := service.GetPaymentChannelForUser("channel-1", "owner-1")
	require.NoError(t, err)
	updated, err := service.UpdatePaymentChannel(channel, map[string]interface{}{"name": "Updated", "status": models.PaymentChannelStatusInactive})
	require.NoError(t, err)
	require.Equal(t, "Updated", updated.Name)
	require.Equal(t, models.PaymentChannelStatusInactive, updated.Status)

	require.NoError(t, service.SortPaymentChannels("owner-1", []AdminPaymentChannelSortOrder{
		{ID: "channel-1", SortOrder: 5},
		{ID: "channel-2", SortOrder: 3},
		{ID: "channel-other", SortOrder: 9},
	}))

	channels, err := service.ListPaymentChannelsForHealth("owner-1")
	require.NoError(t, err)
	require.Len(t, channels, 2)
	require.Equal(t, "channel-2", channels[0].ID)
	require.Equal(t, 3, channels[0].SortOrder)
	require.Equal(t, "channel-1", channels[1].ID)
	require.Equal(t, 5, channels[1].SortOrder)

	other, err := service.GetPaymentChannelForUser("channel-other", "owner-2")
	require.NoError(t, err)
	require.Equal(t, 0, other.SortOrder)

	require.NoError(t, service.DeletePaymentChannel(updated))
	_, err = service.GetPaymentChannelForUser("channel-1", "owner-1")
	require.Error(t, err)

	var softDeleted models.PaymentChannel
	require.NoError(t, db.Unscoped().Where("id = ?", "channel-1").First(&softDeleted).Error)
	require.True(t, softDeleted.DeletedAt.Valid)

	listResult, err := service.ListPaymentChannels("owner-1", AdminPaymentChannelFilters{}, 1, 20)
	require.NoError(t, err)
	require.Len(t, listResult.Items, 1)
	require.Equal(t, "channel-2", listResult.Items[0].ID)
}

func TestAdminPaymentServiceSortPaymentChannelsRollsBackOnFailure(t *testing.T) {
	db := setupAdminPaymentServiceTestDB(t)
	service := NewAdminPaymentService(db)
	require.NoError(t, db.Create(&models.PaymentChannel{ID: "sort-first", UserID: "owner-sort", Name: "First", Code: "a", SortOrder: 1}).Error)
	require.NoError(t, db.Create(&models.PaymentChannel{ID: "sort-fail", UserID: "owner-sort", Name: "Fail", Code: "b", SortOrder: 2}).Error)
	require.NoError(t, db.Exec(`
		CREATE TRIGGER fail_payment_channel_sort
		BEFORE UPDATE OF sort_order ON payment_channels
		WHEN NEW.id = 'sort-fail'
		BEGIN
			SELECT RAISE(ABORT, 'sort failure');
		END
	`).Error)

	err := service.SortPaymentChannels("owner-sort", []AdminPaymentChannelSortOrder{
		{ID: "sort-first", SortOrder: 9},
		{ID: "sort-fail", SortOrder: 8},
	})
	require.Error(t, err)

	var first, failed models.PaymentChannel
	require.NoError(t, db.First(&first, "id = ?", "sort-first").Error)
	require.NoError(t, db.First(&failed, "id = ?", "sort-fail").Error)
	require.Equal(t, 1, first.SortOrder)
	require.Equal(t, 2, failed.SortOrder)
}

func TestAdminPaymentServiceUpdatePaymentChannelPreservesMaskedConfigSecrets(t *testing.T) {
	db := setupAdminPaymentServiceTestDB(t)
	service := NewAdminPaymentService(db)
	require.NoError(t, db.Create(&models.PaymentChannel{
		ID:     "channel-secret-merge",
		UserID: "owner-1",
		Name:   "Secret Merge",
		Code:   "stripe",
		Type:   "online",
		Status: models.PaymentChannelStatusActive,
		Config: `{"api_key":"api-key-original","private_key":"private-key-original","callback_token":"token-original","credentials":{"api_key":"api-key-nested-original","access_token":"token-nested-original"},"credential_sets":[{"api_key":"api-key-array-original","access_token":"token-array-original"}],"legacy_setting":"remove-me","merchant_id":"merchant-original"}`,
	}).Error)

	channel, err := service.GetPaymentChannelForUser("channel-secret-merge", "owner-1")
	require.NoError(t, err)
	updated, err := service.UpdatePaymentChannel(channel, map[string]interface{}{
		"config": `{"api_key":"ap****al","private_key":"pr****al","callback_token":"to****al","credentials":{"api_key":"ap****al","access_token":"to****al"},"credential_sets":[{"api_key":"ap****al","access_token":"to****al"}],"merchant_id":"merchant-updated"}`,
	})
	require.NoError(t, err)
	require.Contains(t, updated.Config, "api-key-original")
	require.Contains(t, updated.Config, "private-key-original")
	require.Contains(t, updated.Config, "token-original")
	require.Contains(t, updated.Config, "api-key-nested-original")
	require.Contains(t, updated.Config, "token-nested-original")
	require.Contains(t, updated.Config, "api-key-array-original")
	require.Contains(t, updated.Config, "token-array-original")
	require.Contains(t, updated.Config, "remove-me")
	require.Contains(t, updated.Config, "merchant-updated")

	updated, err = service.UpdatePaymentChannel(updated, map[string]interface{}{
		"config": `{"api_key":"new****secret","private_key":"pr****al","callback_token":"to****al","credentials":{"api_key":"api-key-nested-rotated","access_token":"to****al"},"credential_sets":[{"api_key":"ap****al","access_token":"to****al"}],"merchant_id":"merchant-rotated"}`,
	})
	require.NoError(t, err)
	require.Contains(t, updated.Config, "new****secret")
	require.Contains(t, updated.Config, "private-key-original")
	require.Contains(t, updated.Config, "token-original")
	require.Contains(t, updated.Config, "api-key-nested-rotated")
	require.Contains(t, updated.Config, "token-nested-original")
	require.Contains(t, updated.Config, "api-key-array-original")
	require.Contains(t, updated.Config, "token-array-original")
	require.Contains(t, updated.Config, "merchant-rotated")

	var stored models.PaymentChannel
	require.NoError(t, db.Where("id = ?", "channel-secret-merge").First(&stored).Error)
	require.Contains(t, stored.Config, "new****secret")
	require.Contains(t, stored.Config, "private-key-original")
	require.Contains(t, stored.Config, "token-original")
	require.Contains(t, stored.Config, "api-key-nested-rotated")
	require.Contains(t, stored.Config, "token-nested-original")
	require.Contains(t, stored.Config, "api-key-array-original")
	require.Contains(t, stored.Config, "token-array-original")

	updated, err = service.UpdatePaymentChannel(updated, map[string]interface{}{"config": `{}`})
	require.NoError(t, err)
	require.Contains(t, updated.Config, "new****secret")
	_, err = service.UpdatePaymentChannel(updated, map[string]interface{}{"config": `{malformed`})
	require.ErrorIs(t, err, ErrInvalidPaymentChannelConfig)
}
