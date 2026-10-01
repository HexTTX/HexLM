package maintenance

import (
	"hexlm/database/models"

	"gorm.io/gorm"
)

// MarketPurgeSummary reports how many soft-deleted market rows were physically removed.
type MarketPurgeSummary struct {
	PaymentChannels int64
}

// PurgeSoftDeletedMarketRecords permanently removes soft-deleted market records. Payment channels
// are the only market rows still deleted softly.
func PurgeSoftDeletedMarketRecords(db *gorm.DB) (MarketPurgeSummary, error) {
	var summary MarketPurgeSummary
	result := db.Unscoped().Where("deleted_at IS NOT NULL").Delete(&models.PaymentChannel{})
	if result.Error != nil {
		return MarketPurgeSummary{}, result.Error
	}
	summary.PaymentChannels = result.RowsAffected
	return summary, nil
}
