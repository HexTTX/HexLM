/******************************************************************************
 *  File: internal/maintenance/market_purge.go
 *  Description: Maintenance task for market purge, providing MarketPurgeSummary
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
	"hexlm/database/models"

	"gorm.io/gorm"
)

// MarketPurgeSummary reports how many soft-deleted market rows were physically removed.
type MarketPurgeSummary struct {
	Products        int64
	PaymentChannels int64
	Promotions      int64
}

// PurgeSoftDeletedMarketRecords permanently removes soft-deleted market records.
func PurgeSoftDeletedMarketRecords(db *gorm.DB) (MarketPurgeSummary, error) {
	var summary MarketPurgeSummary

	err := db.Transaction(func(tx *gorm.DB) error {
		if err := purgeSoftDeletedModel(tx, &models.Product{}, &summary.Products); err != nil {
			return err
		}
		if err := purgeSoftDeletedModel(tx, &models.PaymentChannel{}, &summary.PaymentChannels); err != nil {
			return err
		}
		if err := purgeSoftDeletedPromotions(tx, &summary.Promotions); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return MarketPurgeSummary{}, err
	}

	return summary, nil
}

// Promotions with usage records remain tombstones so the durable usage ledger
// never points at a physically removed promotion.
func purgeSoftDeletedPromotions(tx *gorm.DB, count *int64) error {
	query := tx.Unscoped().Where("promotions.deleted_at IS NOT NULL")
	if tx.Migrator().HasTable(&models.PromotionUsage{}) {
		query = query.Where("NOT EXISTS (SELECT 1 FROM promotion_usages WHERE promotion_usages.promotion_id = promotions.channel_id)")
	}
	result := query.Delete(&models.Promotion{})
	if result.Error != nil {
		return result.Error
	}
	*count = result.RowsAffected
	return nil
}

func purgeSoftDeletedModel(tx *gorm.DB, model interface{}, count *int64) error {
	result := tx.Unscoped().Where("deleted_at IS NOT NULL").Delete(model)
	if result.Error != nil {
		return result.Error
	}
	*count = result.RowsAffected
	return nil
}
