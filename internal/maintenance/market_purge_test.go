/******************************************************************************
 *  File: internal/maintenance/market_purge_test.go
 *  Description: Unit tests for market_purge module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-29
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package maintenance

import (
	"testing"

	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupMarketPurgeTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.Product{}, &models.PaymentChannel{}, &models.Promotion{}, &models.PromotionUsage{}))
	return db
}

func TestPurgeSoftDeletedMarketRecordsKeepsPromotionsReferencedByUsageLedger(t *testing.T) {
	db := setupMarketPurgeTestDB(t)
	promotion := models.Promotion{ChannelID: "promo-referenced", UserID: "owner-1", AppID: "app-1", Name: "Referenced Promotion", Type: models.PromotionTypeDiscount, Status: models.PromotionStatusEnded}
	require.NoError(t, db.Create(&promotion).Error)
	require.NoError(t, db.Create(&models.PromotionUsage{
		UsageID: "usage-referenced", PromotionID: promotion.ChannelID, AppID: promotion.AppID,
		OrderID: "order-referenced", Status: models.PromotionUsageStatusConsumed,
	}).Error)
	require.NoError(t, db.Delete(&promotion).Error)

	summary, err := PurgeSoftDeletedMarketRecords(db)
	require.NoError(t, err)
	require.Zero(t, summary.Promotions)

	var stored models.Promotion
	require.NoError(t, db.Unscoped().Where("channel_id = ?", promotion.ChannelID).First(&stored).Error)
	require.True(t, stored.DeletedAt.Valid)
	var usage models.PromotionUsage
	require.NoError(t, db.Where("usage_id = ?", "usage-referenced").First(&usage).Error)
}

func TestPurgeSoftDeletedMarketRecordsRemovesOnlySoftDeletedRows(t *testing.T) {
	db := setupMarketPurgeTestDB(t)

	activeProduct := models.Product{ProductID: "product-active", AppID: "app-1", Name: "Active", Type: models.ProductTypeTime, Price: 10, Status: models.ProductStatusActive}
	deletedProduct := models.Product{ProductID: "product-deleted", AppID: "app-1", Name: "Deleted", Type: models.ProductTypeTime, Price: 10, Status: models.ProductStatusActive}
	activeChannel := models.PaymentChannel{ID: "channel-active", UserID: "owner-1", Name: "Active Channel", Code: "wechat", Type: "online", Status: models.PaymentChannelStatusActive}
	deletedChannel := models.PaymentChannel{ID: "channel-deleted", UserID: "owner-1", Name: "Deleted Channel", Code: "wechat", Type: "online", Status: models.PaymentChannelStatusActive}
	activePromotion := models.Promotion{ChannelID: "promo-active", UserID: "owner-1", AppID: "app-1", Name: "Active Promotion", Type: models.PromotionTypeDiscount, Status: models.PromotionStatusDraft}
	deletedPromotion := models.Promotion{ChannelID: "promo-deleted", UserID: "owner-1", AppID: "app-1", Name: "Deleted Promotion", Type: models.PromotionTypeDiscount, Status: models.PromotionStatusDraft}

	require.NoError(t, db.Create(&activeProduct).Error)
	require.NoError(t, db.Create(&deletedProduct).Error)
	require.NoError(t, db.Create(&activeChannel).Error)
	require.NoError(t, db.Create(&deletedChannel).Error)
	require.NoError(t, db.Create(&activePromotion).Error)
	require.NoError(t, db.Create(&deletedPromotion).Error)

	require.NoError(t, db.Delete(&deletedProduct).Error)
	require.NoError(t, db.Delete(&deletedChannel).Error)
	require.NoError(t, db.Delete(&deletedPromotion).Error)

	summary, err := PurgeSoftDeletedMarketRecords(db)
	require.NoError(t, err)
	require.Equal(t, int64(1), summary.Products)
	require.Equal(t, int64(1), summary.PaymentChannels)
	require.Equal(t, int64(1), summary.Promotions)

	var productCount int64
	require.NoError(t, db.Unscoped().Model(&models.Product{}).Where("product_id = ?", "product-deleted").Count(&productCount).Error)
	require.Equal(t, int64(0), productCount)
	require.NoError(t, db.Unscoped().Model(&models.Product{}).Where("product_id = ?", "product-active").Count(&productCount).Error)
	require.Equal(t, int64(1), productCount)

	var channelCount int64
	require.NoError(t, db.Unscoped().Model(&models.PaymentChannel{}).Where("id = ?", "channel-deleted").Count(&channelCount).Error)
	require.Equal(t, int64(0), channelCount)
	require.NoError(t, db.Unscoped().Model(&models.PaymentChannel{}).Where("id = ?", "channel-active").Count(&channelCount).Error)
	require.Equal(t, int64(1), channelCount)

	var promotionCount int64
	require.NoError(t, db.Unscoped().Model(&models.Promotion{}).Where("channel_id = ?", "promo-deleted").Count(&promotionCount).Error)
	require.Equal(t, int64(0), promotionCount)
	require.NoError(t, db.Unscoped().Model(&models.Promotion{}).Where("channel_id = ?", "promo-active").Count(&promotionCount).Error)
	require.Equal(t, int64(1), promotionCount)
}
