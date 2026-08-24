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
	"strings"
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
	require.NoError(t, db.AutoMigrate(&models.PaymentChannel{}, &models.Promotion{}, &models.App{}, &models.Order{}, &models.PaymentChannelReconciliationCase{}))
	return db
}

func TestAdminPaymentServiceResolvesPaymentChannelReconciliationCaseForOwner(t *testing.T) {
	db := setupAdminPaymentServiceTestDB(t)
	service := NewAdminPaymentService(db)
	require.NoError(t, db.Create(&models.App{AppID: "reconcile-app", UserID: "owner-1", Name: "Reconcile App"}).Error)
	require.NoError(t, db.Create(&models.PaymentChannel{ID: "reconcile-channel", UserID: "owner-1", Code: "alipay", Name: "Alipay", Type: "online", Status: models.PaymentChannelStatusActive}).Error)
	require.NoError(t, db.Create(&models.Order{OrderID: "reconcile-order", OrderNo: "RECONCILE-ORDER", AppID: "reconcile-app", PaymentMethod: "alipay", Status: models.OrderStatusPaid}).Error)
	require.NoError(t, db.Create(&models.PaymentChannelReconciliationCase{CaseID: "reconcile-case", OrderID: "reconcile-order", OrderNo: "RECONCILE-ORDER", AppID: "reconcile-app", PaymentMethod: "alipay", Reason: "ambiguous", Status: models.PaymentChannelReconciliationStatusPending}).Error)

	cases, err := service.ListPaymentChannelReconciliationCases("owner-1", "")
	require.NoError(t, err)
	require.Len(t, cases, 1)
	appID, err := service.ResolvePaymentChannelReconciliationCase("reconcile-order", "reconcile-channel", "owner-1")
	require.NoError(t, err)
	require.Equal(t, "reconcile-app", appID)

	var order models.Order
	require.NoError(t, db.First(&order, "order_id = ?", "reconcile-order").Error)
	require.NotNil(t, order.PaymentChannelID)
	require.Equal(t, "reconcile-channel", *order.PaymentChannelID)
	var reconciliationCase models.PaymentChannelReconciliationCase
	require.NoError(t, db.First(&reconciliationCase, "case_id = ?", "reconcile-case").Error)
	require.Equal(t, models.PaymentChannelReconciliationStatusResolved, reconciliationCase.Status)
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

func TestAdminPaymentServiceResolveReconciliationRequiresUnassignedOrder(t *testing.T) {
	db := setupAdminPaymentServiceTestDB(t)
	service := NewAdminPaymentService(db)
	require.NoError(t, db.Create(&models.App{AppID: "reconcile-assigned-app", UserID: "owner-assigned", Name: "Assigned"}).Error)
	channelID := "reconcile-assigned-channel"
	require.NoError(t, db.Create(&models.PaymentChannel{ID: channelID, UserID: "owner-assigned", Code: "alipay", Status: models.PaymentChannelStatusActive}).Error)
	assignedChannel := "already-assigned"
	require.NoError(t, db.Create(&models.Order{
		OrderID:          "reconcile-assigned-order",
		AppID:            "reconcile-assigned-app",
		PaymentChannelID: &assignedChannel,
		Status:           models.OrderStatusPaid,
	}).Error)
	require.NoError(t, db.Create(&models.PaymentChannelReconciliationCase{
		CaseID: "reconcile-assigned-case", OrderID: "reconcile-assigned-order",
		AppID: "reconcile-assigned-app", Status: models.PaymentChannelReconciliationStatusPending,
	}).Error)

	_, err := service.ResolvePaymentChannelReconciliationCase("reconcile-assigned-order", channelID, "owner-assigned")
	require.ErrorIs(t, err, ErrPaymentChannelReconciliationCaseNotFound)

	var reconciliationCase models.PaymentChannelReconciliationCase
	require.NoError(t, db.First(&reconciliationCase, "case_id = ?", "reconcile-assigned-case").Error)
	require.Equal(t, models.PaymentChannelReconciliationStatusPending, reconciliationCase.Status)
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

func TestAdminPaymentServiceListAndStatsPromotions(t *testing.T) {
	db := setupAdminPaymentServiceTestDB(t)
	service := NewAdminPaymentService(db)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	promotions := []models.Promotion{
		{ChannelID: "promo-active-new", UserID: "owner-1", AppID: "app-1", Name: "Active New", Type: models.PromotionTypeDiscount, Status: models.PromotionStatusActive, CreatedAt: now.Add(time.Hour)},
		{ChannelID: "promo-active-old", UserID: "owner-1", AppID: "app-1", Name: "Active Old", Type: models.PromotionTypeDiscount, Status: models.PromotionStatusActive, CreatedAt: now},
		{ChannelID: "promo-ended", UserID: "owner-1", AppID: "app-1", Name: "Ended", Type: models.PromotionTypeGift, Status: models.PromotionStatusEnded, CreatedAt: now.Add(2 * time.Hour)},
		{ChannelID: "promo-draft-global", UserID: "owner-1", AppID: "0", Name: "Draft Global", Type: models.PromotionTypeDiscount, Status: models.PromotionStatusDraft, CreatedAt: now.Add(3 * time.Hour)},
		{ChannelID: "promo-other-app", UserID: "owner-1", AppID: "app-2", Name: "Other App", Type: models.PromotionTypeDiscount, Status: models.PromotionStatusActive, CreatedAt: now.Add(4 * time.Hour)},
		{ChannelID: "promo-other-owner", UserID: "owner-2", AppID: "app-1", Name: "Other Owner", Type: models.PromotionTypeDiscount, Status: models.PromotionStatusActive, CreatedAt: now.Add(5 * time.Hour)},
	}
	for _, promotion := range promotions {
		require.NoError(t, db.Create(&promotion).Error)
	}

	result, err := service.ListPromotions("owner-1", AdminPromotionFilters{
		AppID:  "app-1",
		Status: models.PromotionStatusActive,
		Type:   models.PromotionTypeDiscount,
	}, 1, 1)
	require.NoError(t, err)
	require.Equal(t, int64(2), result.Total)
	require.Len(t, result.Items, 1)
	require.Equal(t, "promo-active-new", result.Items[0].ChannelID)

	keywordResult, err := service.ListPromotions("owner-1", AdminPromotionFilters{
		AppID:   "app-1",
		Keyword: "Active Old",
	}, 1, 10)
	require.NoError(t, err)
	require.Equal(t, int64(1), keywordResult.Total)
	require.Len(t, keywordResult.Items, 1)
	require.Equal(t, "promo-active-old", keywordResult.Items[0].ChannelID)

	shortKeywordResult, err := service.ListPromotions("owner-1", AdminPromotionFilters{
		AppID:   "app-1",
		Keyword: "%",
	}, 1, 10)
	require.NoError(t, err)
	require.Equal(t, int64(4), shortKeywordResult.Total)

	stats, err := service.GetPromotionStats("owner-1", "app-1")
	require.NoError(t, err)
	require.Equal(t, int64(4), stats.Total)
	require.Equal(t, int64(2), stats.Active)
	require.Equal(t, int64(1), stats.Ended)
	require.Equal(t, int64(1), stats.Draft)
}

func TestAdminPaymentServiceCreateUpdateDeleteAndStatusPromotion(t *testing.T) {
	db := setupAdminPaymentServiceTestDB(t)
	service := NewAdminPaymentService(db)

	promotion := &models.Promotion{
		ChannelID: "promo-created",
		UserID:    "owner-1",
		AppID:     "app-1",
		Name:      "Created",
		Type:      models.PromotionTypeDiscount,
		Status:    models.PromotionStatusDraft,
	}
	require.NoError(t, service.CreatePromotion(promotion))

	stored, err := service.GetPromotionForUser("promo-created", "owner-1")
	require.NoError(t, err)
	require.Equal(t, "Created", stored.Name)

	autoPromotion := &models.Promotion{
		UserID: "owner-1",
		AppID:  "app-1",
		Name:   "Auto ID",
		Type:   models.PromotionTypeGift,
		Status: models.PromotionStatusDraft,
	}
	require.NoError(t, service.CreatePromotion(autoPromotion))
	require.NotEmpty(t, autoPromotion.ChannelID)

	updated, err := service.UpdatePromotion(stored, map[string]interface{}{"name": "Updated", "discount_value": 12.5})
	require.NoError(t, err)
	require.Equal(t, "Updated", updated.Name)
	require.Equal(t, 12.5, updated.DiscountValue)

	require.NoError(t, service.UpdatePromotionStatus(updated, models.PromotionStatusActive))
	updated, err = service.GetPromotionForUser("promo-created", "owner-1")
	require.NoError(t, err)
	require.Equal(t, models.PromotionStatusActive, updated.Status)

	_, err = service.GetPromotionForUser("promo-created", "owner-2")
	require.Error(t, err)

	require.NoError(t, service.DeletePromotion(updated))
	_, err = service.GetPromotionForUser("promo-created", "owner-1")
	require.Error(t, err)

	var softDeleted models.Promotion
	require.NoError(t, db.Unscoped().Where("channel_id = ?", "promo-created").First(&softDeleted).Error)
	require.True(t, softDeleted.DeletedAt.Valid)

	listResult, err := service.ListPromotions("owner-1", AdminPromotionFilters{AppID: "app-1"}, 1, 20)
	require.NoError(t, err)
	require.Len(t, listResult.Items, 1)
	require.Equal(t, autoPromotion.ChannelID, listResult.Items[0].ChannelID)

	stats, err := service.GetPromotionStats("owner-1", "app-1")
	require.NoError(t, err)
	require.Equal(t, int64(1), stats.Total)
	require.Equal(t, int64(0), stats.Active)
	require.Equal(t, int64(0), stats.Ended)
	require.Equal(t, int64(1), stats.Draft)
}

func TestAdminPaymentServicePromotionStatusAndGlobalScope(t *testing.T) {
	db := setupAdminPaymentServiceTestDB(t)
	service := NewAdminPaymentService(db)
	require.NoError(t, service.CreatePromotion(&models.Promotion{
		ChannelID: "promo-global-empty", UserID: "owner-global", AppID: "",
		Name: "Global", Type: models.PromotionTypeDiscount, Status: models.PromotionStatusActive,
	}))

	result, err := service.ListPromotions("owner-global", AdminPromotionFilters{AppID: "app-global"}, 1, 20)
	require.NoError(t, err)
	require.Len(t, result.Items, 1)
	stats, err := service.GetPromotionStats("owner-global", "app-global")
	require.NoError(t, err)
	require.Equal(t, int64(1), stats.Total)
	require.Equal(t, int64(1), stats.Active)

	promotion, err := service.GetPromotionForUser("promo-global-empty", "owner-global")
	require.NoError(t, err)
	require.ErrorIs(t, service.UpdatePromotionStatus(promotion, "invalid"), ErrInvalidPromotionStatus)
}

func TestAdminPaymentServiceMapsPromotionCodeConstraintConflicts(t *testing.T) {
	db := setupAdminPaymentServiceTestDB(t)
	service := NewAdminPaymentService(db)
	require.NoError(t, db.Exec("CREATE UNIQUE INDEX idx_promotions_app_code ON promotions(app_id, code) WHERE code <> ''").Error)
	require.NoError(t, service.CreatePromotion(&models.Promotion{
		ChannelID: "promo-code-one", UserID: "owner-code", AppID: "app-code", Code: "SAVE10",
		Status: models.PromotionStatusDraft,
	}))
	err := service.CreatePromotion(&models.Promotion{
		ChannelID: "promo-code-two", UserID: "owner-code", AppID: "app-code", Code: "SAVE10",
		Status: models.PromotionStatusDraft,
	})
	require.ErrorIs(t, err, ErrShopPromotionCodeConflict)
}

func TestAdminPaymentServiceUpdatePromotionNormalizesAndRejectsDuplicateCodes(t *testing.T) {
	db := setupAdminPaymentServiceTestDB(t)
	service := NewAdminPaymentService(db)
	require.NoError(t, db.Exec("CREATE UNIQUE INDEX idx_promotions_app_code ON promotions(app_id, code) WHERE code <> ''").Error)
	require.NoError(t, db.Create(&models.Promotion{ChannelID: "promo-code-existing", UserID: "owner-code", AppID: "app-code", Code: "SAVE10", Status: models.PromotionStatusDraft}).Error)
	promotion := &models.Promotion{ChannelID: "promo-code-update", UserID: "owner-code", AppID: "app-code", Code: "WELCOME", Status: models.PromotionStatusDraft}
	require.NoError(t, db.Create(promotion).Error)

	_, err := service.UpdatePromotion(promotion, map[string]interface{}{"code": " save10 "})
	require.ErrorIs(t, err, ErrShopPromotionCodeConflict)
	var stored models.Promotion
	require.NoError(t, db.First(&stored, "channel_id = ?", "promo-code-update").Error)
	require.Equal(t, "WELCOME", stored.Code)

	updated, err := service.UpdatePromotion(promotion, map[string]interface{}{"code": " autumn "})
	require.NoError(t, err)
	require.Equal(t, "AUTUMN", updated.Code)
}

func TestPromotionWithUpdatesProjectsSupportedFields(t *testing.T) {
	base := &models.Promotion{ChannelID: "promo-projection", Status: models.PromotionStatusDraft}
	startAt := time.Date(2026, 8, 24, 10, 0, 0, 0, time.UTC)
	updated, err := promotionWithUpdates(base, map[string]interface{}{
		"name":              "Name",
		"description":       "Description",
		"banner":            "Banner",
		"code":              "CODE",
		"type":              models.PromotionTypeGift,
		"discount_type":     "fixed",
		"discount_value":    12.5,
		"gift_time":         30,
		"gift_points":       40,
		"min_purchase":      5.5,
		"max_usage_total":   50,
		"max_usage_user":    2,
		"apply_to_products": "all",
		"apply_to_users":    "vip",
		"status":            models.PromotionStatusActive,
		"start_at":          &startAt,
		"end_at":            nil,
	})
	require.NoError(t, err)
	require.Equal(t, "Name", updated.Name)
	require.Equal(t, "Description", updated.Description)
	require.Equal(t, "Banner", updated.Banner)
	require.Equal(t, "CODE", updated.Code)
	require.Equal(t, models.PromotionTypeGift, updated.Type)
	require.Equal(t, "fixed", updated.DiscountType)
	require.Equal(t, 12.5, updated.DiscountValue)
	require.Equal(t, 30, updated.GiftTime)
	require.Equal(t, 40, updated.GiftPoints)
	require.Equal(t, 5.5, updated.MinPurchase)
	require.Equal(t, 50, updated.MaxUsageTotal)
	require.Equal(t, 2, updated.MaxUsageUser)
	require.Equal(t, "all", updated.ApplyToProducts)
	require.Equal(t, "vip", updated.ApplyToUsers)
	require.Equal(t, models.PromotionStatusActive, updated.Status)
	require.Equal(t, &startAt, updated.StartAt)
	require.Nil(t, updated.EndAt)

	_, err = promotionWithUpdates(nil, nil)
	require.ErrorIs(t, err, ErrInvalidPromotion)
	_, err = promotionWithUpdates(base, map[string]interface{}{"gift_time": "30"})
	require.ErrorIs(t, err, ErrInvalidPromotion)
	_, err = promotionWithUpdates(base, map[string]interface{}{"end_at": startAt})
	require.ErrorIs(t, err, ErrInvalidPromotion)
}

func TestAdminPaymentServiceRejectsInvalidPromotionInvariants(t *testing.T) {
	db := setupAdminPaymentServiceTestDB(t)
	service := NewAdminPaymentService(db)
	base := models.Promotion{
		ChannelID: "promo-invalid-base", UserID: "owner-invalid", AppID: "app-invalid",
		Name: "Invalid Base", Type: models.PromotionTypeDiscount, DiscountType: "percent",
		DiscountValue: 20, MaxUsageTotal: 10, MaxUsageUser: 2, Status: models.PromotionStatusDraft,
	}
	for _, test := range []struct {
		name   string
		mutate func(*models.Promotion)
	}{
		{name: "unsupported type", mutate: func(p *models.Promotion) { p.Type = "unsupported" }},
		{name: "unsupported status", mutate: func(p *models.Promotion) { p.Status = "active-nowhere" }},
		{name: "unsupported discount type", mutate: func(p *models.Promotion) { p.DiscountType = "bogus" }},
		{name: "percent over one hundred", mutate: func(p *models.Promotion) { p.DiscountValue = 100.01 }},
		{name: "negative usage limit", mutate: func(p *models.Promotion) { p.MaxUsageUser = -1 }},
		{name: "invalid buyer scope", mutate: func(p *models.Promotion) { p.ApplyToUsers = "everyone" }},
		{name: "end before start", mutate: func(p *models.Promotion) {
			start := time.Date(2026, 8, 2, 0, 0, 0, 0, time.UTC)
			end := start.Add(-time.Hour)
			p.StartAt, p.EndAt = &start, &end
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			candidate := base
			candidate.ChannelID = "promo-invalid-" + strings.ReplaceAll(test.name, " ", "-")
			test.mutate(&candidate)
			require.ErrorIs(t, service.CreatePromotion(&candidate), ErrInvalidPromotion)
		})
	}

	require.NoError(t, service.CreatePromotion(&base))
	_, err := service.UpdatePromotion(&base, map[string]interface{}{"status": "active-nowhere"})
	require.ErrorIs(t, err, ErrInvalidPromotion)
}
