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
		if err := purgeSoftDeletedModel(tx, &models.Promotion{}, &summary.Promotions); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return MarketPurgeSummary{}, err
	}

	return summary, nil
}

func purgeSoftDeletedModel(tx *gorm.DB, model interface{}, count *int64) error {
	result := tx.Unscoped().Where("deleted_at IS NOT NULL").Delete(model)
	if result.Error != nil {
		return result.Error
	}
	*count = result.RowsAffected
	return nil
}
