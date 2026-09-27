/******************************************************************************
 *  File: api/update_field_boundary_test.go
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

package api

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupAPI003UpdateBoundaryTest(t *testing.T) *gorm.DB {
	t.Helper()
	gin.SetMode(gin.TestMode)
	oldDB := core.DB
	oldConfig := config.ConfigData
	config.ConfigData = config.DefaultConfig()
	require.NoError(t, kit.InitLogger("", "error", false))
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&models.CloudConfig{}, &models.CloudFunction{}, &models.Announcement{},
		&models.PaymentChannel{}, &models.Promotion{}, &models.OperationLog{},
	))
	core.DB = db
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
		core.DB = oldDB
		config.ConfigData = oldConfig
	})
	return db
}

func withAPI003Owner(id string) func(*gin.Context, *http.Request) {
	return func(c *gin.Context, _ *http.Request) {
		c.Set("user_id", "owner")
		c.Params = gin.Params{{Key: "id", Value: id}}
	}
}

func TestAPI003ProtectedFieldsReturnBadRequest(t *testing.T) {
	db := setupAPI003UpdateBoundaryTest(t)
	require.NoError(t, db.Create(&models.CloudConfig{ID: "config", AppID: "app-owner", UserID: "owner", Key: "flag", Status: "active", Version: 1}).Error)
	require.NoError(t, db.Create(&models.CloudFunction{ID: "function", AppID: "app-owner", UserID: "owner", Name: "function", Code: "function handler() {}", Status: "active"}).Error)
	require.NoError(t, db.Create(&models.Announcement{AnnouncementID: "announcement", AppID: "app-owner", UserID: "owner", Title: "announcement", Status: models.AnnouncementStatusPublished}).Error)
	require.NoError(t, db.Create(&models.PaymentChannel{ID: "channel", UserID: "owner", Name: "channel", Code: "manual", Type: "offline", Status: models.PaymentChannelStatusActive}).Error)
	require.NoError(t, db.Create(&models.Promotion{ChannelID: "promotion", AppID: "app-owner", UserID: "owner", Name: "promotion", Type: models.PromotionTypeDiscount, Status: models.PromotionStatusActive}).Error)

	tests := []struct {
		name    string
		handler gin.HandlerFunc
		id      string
		body    map[string]any
	}{
		{name: "cloud config", handler: UpdateCloudConfig, id: "config", body: map[string]any{"app_id": "app-victim"}},
		{name: "cloud function", handler: UpdateCloudFunction, id: "function", body: map[string]any{"user_id": "other-owner"}},
		{name: "announcement", handler: UpdateAnnouncement, id: "announcement", body: map[string]any{"view_count": 999}},
		{name: "payment channel", handler: UpdatePaymentChannel, id: "channel", body: map[string]any{"total_amount": 999}},
		{name: "promotion", handler: UpdatePromotion, id: "promotion", body: map[string]any{"usage_count": 999}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := invokeJSONHandler(t, test.handler, http.MethodPut, "/", test.body, withAPI003Owner(test.id))
			require.Equal(t, http.StatusBadRequest, response.Code)
			assertNoSuccessfulAPI003UpdateAudits(t, db)
		})
	}
}

func TestAPI003UnknownFieldsReturnBadRequestWithoutAudit(t *testing.T) {
	db := setupAPI003UpdateBoundaryTest(t)
	require.NoError(t, db.Create(&models.CloudConfig{ID: "config", AppID: "app-owner", UserID: "owner", Key: "flag", Status: "active", Version: 1}).Error)
	require.NoError(t, db.Create(&models.CloudFunction{ID: "function", AppID: "app-owner", UserID: "owner", Name: "function", Code: "function handler() {}", Status: "active"}).Error)
	require.NoError(t, db.Create(&models.Announcement{AnnouncementID: "announcement", AppID: "app-owner", UserID: "owner", Title: "announcement", Status: models.AnnouncementStatusPublished}).Error)
	require.NoError(t, db.Create(&models.PaymentChannel{ID: "channel", UserID: "owner", Name: "channel", Code: "manual", Type: "offline", Status: models.PaymentChannelStatusActive}).Error)
	require.NoError(t, db.Create(&models.Promotion{ChannelID: "promotion", AppID: "app-owner", UserID: "owner", Name: "promotion", Type: models.PromotionTypeDiscount, Status: models.PromotionStatusActive}).Error)

	tests := []struct {
		name    string
		handler gin.HandlerFunc
		id      string
	}{
		{name: "cloud config", handler: UpdateCloudConfig, id: "config"},
		{name: "cloud function", handler: UpdateCloudFunction, id: "function"},
		{name: "announcement", handler: UpdateAnnouncement, id: "announcement"},
		{name: "payment channel", handler: UpdatePaymentChannel, id: "channel"},
		{name: "promotion", handler: UpdatePromotion, id: "promotion"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := invokeJSONHandler(t, test.handler, http.MethodPut, "/", map[string]any{"not_a_field": true}, withAPI003Owner(test.id))
			require.Equal(t, http.StatusBadRequest, response.Code)
			assertNoSuccessfulAPI003UpdateAudits(t, db)
		})
	}
}

func TestAPI003EmptyPartialUpdatesReturnBadRequestWithoutAudit(t *testing.T) {
	db := setupAPI003UpdateBoundaryTest(t)
	require.NoError(t, db.Create(&models.CloudConfig{ID: "config", AppID: "app-owner", UserID: "owner", Key: "flag", Status: "active", Version: 1}).Error)
	require.NoError(t, db.Create(&models.CloudFunction{ID: "function", AppID: "app-owner", UserID: "owner", Name: "function", Code: "function handler() {}", Status: "active"}).Error)
	require.NoError(t, db.Create(&models.Announcement{AnnouncementID: "announcement", AppID: "app-owner", UserID: "owner", Title: "announcement", Status: models.AnnouncementStatusPublished}).Error)
	require.NoError(t, db.Create(&models.PaymentChannel{ID: "channel", UserID: "owner", Name: "channel", Code: "manual", Type: "offline", Status: models.PaymentChannelStatusActive}).Error)
	require.NoError(t, db.Create(&models.Promotion{ChannelID: "promotion", AppID: "app-owner", UserID: "owner", Name: "promotion", Type: models.PromotionTypeDiscount, Status: models.PromotionStatusActive}).Error)

	tests := []struct {
		name    string
		handler gin.HandlerFunc
		id      string
	}{
		{name: "cloud config", handler: UpdateCloudConfig, id: "config"},
		{name: "cloud function", handler: UpdateCloudFunction, id: "function"},
		{name: "announcement", handler: UpdateAnnouncement, id: "announcement"},
		{name: "payment channel", handler: UpdatePaymentChannel, id: "channel"},
		{name: "promotion", handler: UpdatePromotion, id: "promotion"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := invokeJSONHandler(t, test.handler, http.MethodPut, "/", map[string]any{}, withAPI003Owner(test.id))
			require.Equal(t, http.StatusBadRequest, response.Code)
			assertNoSuccessfulAPI003UpdateAudits(t, db)
		})
	}
}

func TestAPI003CloudConfigCannotMoveIntoAnotherApp(t *testing.T) {
	db := setupAPI003UpdateBoundaryTest(t)
	configItem := models.CloudConfig{ID: "config", AppID: "app-owner", UserID: "owner", Key: "flag", Value: "owner", Status: "active", Version: 1}
	require.NoError(t, db.Create(&configItem).Error)

	response := invokeJSONHandler(t, UpdateCloudConfig, http.MethodPut, "/", map[string]any{"app_id": "app-victim"}, withAPI003Owner(configItem.ID))
	require.Equal(t, http.StatusBadRequest, response.Code)

	var stored models.CloudConfig
	require.NoError(t, db.First(&stored, "id = ?", configItem.ID).Error)
	require.Equal(t, "app-owner", stored.AppID)
	var moved int64
	require.NoError(t, db.Model(&models.CloudConfig{}).Where("app_id = ?", "app-victim").Count(&moved).Error)
	require.Zero(t, moved)
	assertNoSuccessfulAPI003UpdateAudits(t, db)
}

func TestAPI003AnnouncementCannotMoveIntoAnotherApp(t *testing.T) {
	db := setupAPI003UpdateBoundaryTest(t)
	announcement := models.Announcement{
		AnnouncementID: "announcement",
		AppID:          "app-owner",
		UserID:         "owner",
		Title:          "owner announcement",
		Status:         models.AnnouncementStatusPublished,
	}
	require.NoError(t, db.Create(&announcement).Error)

	response := invokeJSONHandler(t, UpdateAnnouncement, http.MethodPut, "/", map[string]any{"app_id": "app-victim"}, withAPI003Owner(announcement.AnnouncementID))
	require.Equal(t, http.StatusBadRequest, response.Code)

	var stored models.Announcement
	require.NoError(t, db.First(&stored, "announcement_id = ?", announcement.AnnouncementID).Error)
	require.Equal(t, "app-owner", stored.AppID)
	var moved int64
	require.NoError(t, db.Model(&models.Announcement{}).Where("app_id = ?", "app-victim").Count(&moved).Error)
	require.Zero(t, moved)
	assertNoSuccessfulAPI003UpdateAudits(t, db)
}

func TestAPI003InvalidDatesAndTypesReturnBadRequestWithoutAudit(t *testing.T) {
	db := setupAPI003UpdateBoundaryTest(t)
	require.NoError(t, db.Create(&models.CloudFunction{ID: "function", AppID: "app-owner", UserID: "owner", Name: "function", Code: "function handler() {}", Status: "active"}).Error)
	require.NoError(t, db.Create(&models.Announcement{AnnouncementID: "announcement", AppID: "app-owner", UserID: "owner", Title: "announcement", Status: models.AnnouncementStatusDraft}).Error)
	require.NoError(t, db.Create(&models.Promotion{ChannelID: "promotion", AppID: "app-owner", UserID: "owner", Name: "promotion", Type: models.PromotionTypeDiscount, Status: models.PromotionStatusDraft}).Error)

	tests := []struct {
		name    string
		handler gin.HandlerFunc
		id      string
		body    map[string]any
	}{
		{name: "cloud function timeout type", handler: UpdateCloudFunction, id: "function", body: map[string]any{"timeout": "thirty"}},
		{name: "announcement expires at", handler: UpdateAnnouncement, id: "announcement", body: map[string]any{"expires_at": "not-a-date"}},
		{name: "promotion start at", handler: UpdatePromotion, id: "promotion", body: map[string]any{"start_at": "not-a-date"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := invokeJSONHandler(t, test.handler, http.MethodPut, "/", test.body, withAPI003Owner(test.id))
			require.Equal(t, http.StatusBadRequest, response.Code)
			assertNoSuccessfulAPI003UpdateAudits(t, db)
		})
	}
}

func TestAPI003ExplicitNullBusinessFieldsReturnBadRequestWithoutAudit(t *testing.T) {
	db := setupAPI003UpdateBoundaryTest(t)
	require.NoError(t, db.Create(&models.CloudConfig{ID: "config", AppID: "app-owner", UserID: "owner", Key: "flag", Value: "old", Status: "active", Version: 1}).Error)
	require.NoError(t, db.Create(&models.CloudFunction{ID: "function", AppID: "app-owner", UserID: "owner", Name: "function", Code: "function handler() {}", Timeout: 5, Status: "active"}).Error)
	require.NoError(t, db.Create(&models.Announcement{AnnouncementID: "announcement", AppID: "app-owner", UserID: "owner", Title: "announcement", Status: models.AnnouncementStatusDraft}).Error)
	require.NoError(t, db.Create(&models.PaymentChannel{ID: "channel", UserID: "owner", Name: "channel", Code: "manual", Type: "offline", Status: models.PaymentChannelStatusActive}).Error)
	require.NoError(t, db.Create(&models.Promotion{ChannelID: "promotion", AppID: "app-owner", UserID: "owner", Name: "promotion", Type: models.PromotionTypeDiscount, Status: models.PromotionStatusDraft}).Error)

	tests := []struct {
		name    string
		handler gin.HandlerFunc
		id      string
		body    map[string]any
	}{
		{name: "cloud config", handler: UpdateCloudConfig, id: "config", body: map[string]any{"value": nil}},
		{name: "cloud config case variant", handler: UpdateCloudConfig, id: "config", body: map[string]any{"Value": nil}},
		{name: "cloud function", handler: UpdateCloudFunction, id: "function", body: map[string]any{"timeout": nil}},
		{name: "announcement", handler: UpdateAnnouncement, id: "announcement", body: map[string]any{"title": nil}},
		{name: "payment channel", handler: UpdatePaymentChannel, id: "channel", body: map[string]any{"name": nil}},
		{name: "promotion", handler: UpdatePromotion, id: "promotion", body: map[string]any{"name": nil}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := invokeJSONHandler(t, test.handler, http.MethodPut, "/", test.body, withAPI003Owner(test.id))
			require.Equal(t, http.StatusBadRequest, response.Code)
			assertNoSuccessfulAPI003UpdateAudits(t, db)
		})
	}
}

func TestAPI003TopLevelNullReturnsBadRequestWithoutAudit(t *testing.T) {
	db := setupAPI003UpdateBoundaryTest(t)
	require.NoError(t, db.Create(&models.CloudConfig{ID: "config", AppID: "app-owner", UserID: "owner", Key: "flag", Value: "old", Status: "active", Version: 1}).Error)
	require.NoError(t, db.Create(&models.CloudFunction{ID: "function", AppID: "app-owner", UserID: "owner", Name: "function", Code: "function handler() {}", Timeout: 5, Status: "active"}).Error)
	require.NoError(t, db.Create(&models.Announcement{AnnouncementID: "announcement", AppID: "app-owner", UserID: "owner", Title: "announcement", Status: models.AnnouncementStatusDraft}).Error)
	require.NoError(t, db.Create(&models.PaymentChannel{ID: "channel", UserID: "owner", Name: "channel", Code: "manual", Type: "offline", Status: models.PaymentChannelStatusActive}).Error)
	require.NoError(t, db.Create(&models.Promotion{ChannelID: "promotion", AppID: "app-owner", UserID: "owner", Name: "promotion", Type: models.PromotionTypeDiscount, Status: models.PromotionStatusDraft}).Error)

	tests := []struct {
		name    string
		handler gin.HandlerFunc
		id      string
	}{
		{name: "cloud config", handler: UpdateCloudConfig, id: "config"},
		{name: "cloud function", handler: UpdateCloudFunction, id: "function"},
		{name: "announcement", handler: UpdateAnnouncement, id: "announcement"},
		{name: "payment channel", handler: UpdatePaymentChannel, id: "channel"},
		{name: "promotion", handler: UpdatePromotion, id: "promotion"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := invokeJSONHandler(t, test.handler, http.MethodPut, "/", json.RawMessage("null"), withAPI003Owner(test.id))
			require.Equal(t, http.StatusBadRequest, response.Code)
			assertNoSuccessfulAPI003UpdateAudits(t, db)
		})
	}
}

func TestAPI003NullableDateFieldsCanBeCleared(t *testing.T) {
	db := setupAPI003UpdateBoundaryTest(t)
	now := time.Now()
	require.NoError(t, db.Create(&models.Announcement{AnnouncementID: "announcement", AppID: "app-owner", UserID: "owner", Title: "announcement", Status: models.AnnouncementStatusDraft, ExpiresAt: &now}).Error)
	require.NoError(t, db.Create(&models.Promotion{ChannelID: "promotion", AppID: "app-owner", UserID: "owner", Name: "promotion", Type: models.PromotionTypeDiscount, Status: models.PromotionStatusDraft, StartAt: &now, EndAt: &now}).Error)

	announcementResponse := invokeJSONHandler(t, UpdateAnnouncement, http.MethodPut, "/", map[string]any{"expires_at": nil}, withAPI003Owner("announcement"))
	require.Equal(t, http.StatusOK, announcementResponse.Code)
	promotionResponse := invokeJSONHandler(t, UpdatePromotion, http.MethodPut, "/", map[string]any{"start_at": nil, "end_at": nil}, withAPI003Owner("promotion"))
	require.Equal(t, http.StatusOK, promotionResponse.Code)

	var announcement models.Announcement
	require.NoError(t, db.First(&announcement, "announcement_id = ?", "announcement").Error)
	require.Nil(t, announcement.ExpiresAt)
	var promotion models.Promotion
	require.NoError(t, db.First(&promotion, "channel_id = ?", "promotion").Error)
	require.Nil(t, promotion.StartAt)
	require.Nil(t, promotion.EndAt)
}

func TestAPI003AllowedBusinessFieldsCanUpdate(t *testing.T) {
	db := setupAPI003UpdateBoundaryTest(t)
	require.NoError(t, db.Create(&models.CloudConfig{ID: "config", AppID: "app-owner", UserID: "owner", Key: "flag", Value: "old", Status: "active", Version: 1}).Error)
	require.NoError(t, db.Create(&models.CloudFunction{ID: "function", AppID: "app-owner", UserID: "owner", Name: "function", Code: "function handler() {}", Timeout: 5, Status: "active"}).Error)
	require.NoError(t, db.Create(&models.Announcement{AnnouncementID: "announcement", AppID: "app-owner", UserID: "owner", Title: "old title", Status: models.AnnouncementStatusDraft}).Error)
	require.NoError(t, db.Create(&models.PaymentChannel{ID: "channel", UserID: "owner", Name: "old name", Code: "manual", Type: "offline", Status: models.PaymentChannelStatusActive}).Error)
	require.NoError(t, db.Create(&models.Promotion{ChannelID: "promotion", AppID: "app-owner", UserID: "owner", Name: "old promotion", Type: models.PromotionTypeDiscount, Status: models.PromotionStatusDraft}).Error)

	tests := []struct {
		name    string
		handler gin.HandlerFunc
		id      string
		body    map[string]any
		verify  func(*testing.T)
	}{
		{
			name: "cloud config", handler: UpdateCloudConfig, id: "config", body: map[string]any{"value": "updated"},
			verify: func(t *testing.T) {
				var stored models.CloudConfig
				require.NoError(t, db.First(&stored, "id = ?", "config").Error)
				require.Equal(t, "updated", stored.Value)
				require.Equal(t, 2, stored.Version)
			},
		},
		{
			name: "cloud function", handler: UpdateCloudFunction, id: "function", body: map[string]any{"code": "function updated() {}", "timeout": 10},
			verify: func(t *testing.T) {
				var stored models.CloudFunction
				require.NoError(t, db.First(&stored, "id = ?", "function").Error)
				require.Equal(t, "function updated() {}", stored.Code)
				require.Equal(t, 10, stored.Timeout)
			},
		},
		{
			name: "announcement", handler: UpdateAnnouncement, id: "announcement", body: map[string]any{"title": "updated title"},
			verify: func(t *testing.T) {
				var stored models.Announcement
				require.NoError(t, db.First(&stored, "announcement_id = ?", "announcement").Error)
				require.Equal(t, "updated title", stored.Title)
			},
		},
		{
			name: "payment channel", handler: UpdatePaymentChannel, id: "channel", body: map[string]any{"name": "updated name"},
			verify: func(t *testing.T) {
				var stored models.PaymentChannel
				require.NoError(t, db.First(&stored, "id = ?", "channel").Error)
				require.Equal(t, "updated name", stored.Name)
			},
		},
		{
			name: "promotion", handler: UpdatePromotion, id: "promotion", body: map[string]any{"name": "updated promotion", "start_at": "2026-07-20T10:00:00Z"},
			verify: func(t *testing.T) {
				var stored models.Promotion
				require.NoError(t, db.First(&stored, "channel_id = ?", "promotion").Error)
				require.Equal(t, "updated promotion", stored.Name)
				require.NotNil(t, stored.StartAt)
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := invokeJSONHandler(t, test.handler, http.MethodPut, "/", test.body, withAPI003Owner(test.id))
			require.Equal(t, http.StatusOK, response.Code)
			test.verify(t)
		})
	}
}

func assertNoSuccessfulAPI003UpdateAudits(t *testing.T, db *gorm.DB) {
	t.Helper()
	var count int64
	require.NoError(t, db.Model(&models.OperationLog{}).Where("success = ?", true).Count(&count).Error)
	require.Zero(t, count)
}
