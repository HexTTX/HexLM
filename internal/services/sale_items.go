package services

import (
	"errors"
	"slices"
	"strings"

	"hexlm/database/models"

	"gorm.io/gorm"
)

// saleEditionsOf reads the sale editions of a line by ID. Rows of an edition that was deleted or
// turned into a beta are not sold anywhere.
func saleEditionsOf(db *gorm.DB, appID string) (map[string]models.Edition, error) {
	var rows []models.Edition
	if err := db.Where("app_id = ? AND kind = ?", appID, models.EditionKindSale).Find(&rows).Error; err != nil {
		return nil, err
	}
	editions := make(map[string]models.Edition, len(rows))
	for _, row := range rows {
		editions[row.EditionID] = row
	}
	return editions, nil
}

// editionFeatureCodes lists the features an edition opens: its own and those of every edition
// below it.
func editionFeatureCodes(db *gorm.DB, edition models.Edition) ([]string, error) {
	var editions []models.Edition
	if err := db.Where("app_id = ? AND edition_rank <= ?", edition.AppID, edition.Rank).Find(&editions).Error; err != nil {
		return nil, err
	}
	features := []string{}
	for _, below := range editions {
		features = append(features, splitFeatCodes(below.FeatCodes)...)
	}
	slices.Sort(features)
	return slices.Compact(features), nil
}

// saleItems lists what a line sells through one entry: rows open to it, of a type the line sells
// now, without an edition or of a sale edition. Features are what a
// TIME tier bundles, then what the edition opens.
func saleItems(db *gorm.DB, app *models.App, channel string) ([]StoreItem, error) {
	var rows []models.Pricing
	if err := db.Where("app_id = ?", app.AppID).Order("created_at, price_id").Find(&rows).Error; err != nil {
		return nil, err
	}
	editions, err := saleEditionsOf(db, app.AppID)
	if err != nil {
		return nil, err
	}
	types := PriceTypesFor(app.BillingMode, app.EnterpriseEnabled)
	items := []StoreItem{}
	for _, row := range rows {
		edition, sold := editions[row.EditionID]
		if !slices.Contains(types, row.ItemType) || !slices.Contains(strings.Split(row.Channels, ","), channel) || (row.EditionID != "" && !sold) {
			continue
		}
		item := StoreItem{ItemType: row.ItemType, ItemCode: row.ItemCode, AmountMinor: row.AmountMinor, Features: []string{}}
		if row.ItemType == models.ItemTypeTime {
			features, err := TierFeatureCodes(db, app.AppID, strings.SplitN(row.ItemCode, ":", 2)[0])
			if err != nil {
				return nil, err
			}
			item.Features = append(item.Features, features...)
		}
		if row.EditionID != "" {
			item.Edition, item.EditionName = edition.Code, edition.Name
			features, err := editionFeatureCodes(db, edition)
			if err != nil {
				return nil, err
			}
			for _, feature := range features {
				if !slices.Contains(item.Features, feature) {
					item.Features = append(item.Features, feature)
				}
			}
		}
		items = append(items, item)
	}
	return items, nil
}

// saleRow finds the row a buyer picked through one entry by its type, code and edition code; one
// not on sale there reports ErrStoreItemUnavailable.
func saleRow(db *gorm.DB, app *models.App, channel, itemType, itemCode, editionCode string) (*models.Pricing, error) {
	editionID := ""
	if editionCode != "" {
		var edition models.Edition
		err := db.Where("app_id = ? AND code = ? AND kind = ?", app.AppID, editionCode, models.EditionKindSale).Take(&edition).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrStoreItemUnavailable
		}
		if err != nil {
			return nil, err
		}
		editionID = edition.EditionID
	}
	var row models.Pricing
	err := db.Where("app_id = ? AND item_type = ? AND item_code = ? AND edition_id = ?", app.AppID, itemType, itemCode, editionID).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrStoreItemUnavailable
	}
	if err != nil {
		return nil, err
	}
	if !slices.Contains(PriceTypesFor(app.BillingMode, app.EnterpriseEnabled), row.ItemType) || !slices.Contains(strings.Split(row.Channels, ","), channel) {
		return nil, ErrStoreItemUnavailable
	}
	return &row, nil
}

// purchaseEditionName names the edition a purchase was for, empty for the main line or an edition
// that no longer exists.
func purchaseEditionName(db *gorm.DB, purchase *models.Purchase) (string, error) {
	if purchase.EditionID == nil || *purchase.EditionID == "" {
		return "", nil
	}
	var edition models.Edition
	err := db.Select("name").Where("app_id = ? AND edition_id = ?", purchase.AppID, *purchase.EditionID).Take(&edition).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", nil
	}
	return edition.Name, err
}

// PurchaseItemWords names what a purchase bought, its edition first: "专业版 · 月卡 · 30 天".
func PurchaseItemWords(db *gorm.DB, purchase *models.Purchase) (string, error) {
	name, err := purchaseEditionName(selectServiceDB(db), purchase)
	if err != nil {
		return "", err
	}
	words := StoreItemWords(purchase.ItemType, purchase.ItemCode)
	if purchase.ItemType == models.ItemTypeSeatPack {
		words = seatOrderWords(purchase.ItemCode, purchase.Quantity)
	}
	if name != "" {
		words = name + " · " + words
	}
	return words, nil
}
