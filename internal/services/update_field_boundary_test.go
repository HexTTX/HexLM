/******************************************************************************
 *  File: internal/services/update_field_boundary_test.go
 *  Description: Unit tests for update_field_boundary module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-20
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

	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupUpdateFieldBoundaryTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.CloudConfig{}, &models.CloudFunction{}, &models.Announcement{}, &models.PaymentChannel{}, &models.Promotion{}))
	return db
}

func TestAPI003ServiceUpdatesRejectProtectedFields(t *testing.T) {
	db := setupUpdateFieldBoundaryTestDB(t)
	cloudConfig := &models.CloudConfig{ID: "config", AppID: "app-owner", UserID: "owner", Key: "flag", Status: "active", Version: 1}
	cloudFunction := &models.CloudFunction{ID: "function", AppID: "app-owner", UserID: "owner", Name: "fn", Status: "active"}
	announcement := &models.Announcement{AnnouncementID: "announcement", AppID: "app-owner", UserID: "owner", Title: "title", Status: models.AnnouncementStatusPublished}
	paymentChannel := &models.PaymentChannel{ID: "channel", UserID: "owner", Name: "channel", Code: "manual", Type: "offline", Status: models.PaymentChannelStatusActive}
	promotion := &models.Promotion{ChannelID: "promotion", AppID: "app-owner", UserID: "owner", Name: "promotion", Type: models.PromotionTypeDiscount, Status: models.PromotionStatusActive}
	require.NoError(t, db.Create(cloudConfig).Error)
	require.NoError(t, db.Create(cloudFunction).Error)
	require.NoError(t, db.Create(announcement).Error)
	require.NoError(t, db.Create(paymentChannel).Error)
	require.NoError(t, db.Create(promotion).Error)

	cloudService := NewCloudManagementService(db)
	announcementService := NewAnnouncementService(db)
	paymentService := NewAdminPaymentService(db)

	_, err := cloudService.UpdateCloudConfig(cloudConfig, map[string]interface{}{"app_id": "app-victim"})
	require.Error(t, err)
	_, err = cloudService.UpdateCloudFunction(cloudFunction, map[string]interface{}{"user_id": "other-owner"})
	require.Error(t, err)
	_, err = announcementService.UpdateAnnouncement(announcement, map[string]interface{}{"view_count": 999})
	require.Error(t, err)
	_, err = paymentService.UpdatePaymentChannel(paymentChannel, map[string]interface{}{"total_amount": 999})
	require.Error(t, err)
	_, err = paymentService.UpdatePromotion(promotion, map[string]interface{}{"usage_count": 999})
	require.Error(t, err)

	var storedConfig models.CloudConfig
	require.NoError(t, db.First(&storedConfig, "id = ?", cloudConfig.ID).Error)
	require.Equal(t, "app-owner", storedConfig.AppID)
}
