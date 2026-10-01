package models

import "time"

// PriceChannels lists the entries a price row can be sold through, in the order pages show them.
var PriceChannels = []string{PurchaseChannelStore, PurchaseChannelInApp, PurchaseChannelDirect, PurchaseChannelWholesale}

// Pricing is one sellable item of a line and what it costs now. Item type, item code and edition
// are its key and never change; the price and the entries it is sold through can. Purchases copy
// what they bought, so changing or deleting a row never touches an order already made.
type Pricing struct {
	PriceID  string `gorm:"primaryKey;size:36;column:price_id" json:"price_id"`
	AppID    string `gorm:"size:36;not null;uniqueIndex:idx_prices_key,priority:1;column:app_id" json:"app_id"`
	ItemType string `gorm:"size:16;not null;uniqueIndex:idx_prices_key,priority:2;column:item_type" json:"item_type"`
	ItemCode string `gorm:"size:64;not null;uniqueIndex:idx_prices_key,priority:3;column:item_code" json:"item_code"`
	// Empty sells the item without an edition; kept as a string so the key stays unique.
	EditionID string `gorm:"size:36;not null;default:'';uniqueIndex:idx_prices_key,priority:4;column:edition_id" json:"edition_id"`
	// Unit: the currency's minor unit (fen for CNY), never a float.
	AmountMinor int64  `gorm:"not null;column:amount_minor" json:"amount_minor"`
	Currency    string `gorm:"size:3;not null;column:currency" json:"currency"`
	// Comma-separated entries out of PriceChannels; empty means not on sale anywhere.
	Channels  string    `gorm:"size:64;not null;default:'';column:channels" json:"channels"`
	CreatedAt time.Time `gorm:"not null;column:created_at" json:"created_at"`
	UpdatedAt time.Time `gorm:"not null;column:updated_at" json:"updated_at"`
}

// TableName returns the table of price rows.
func (Pricing) TableName() string {
	return "prices"
}

// TierFeatureMap is what one TIME tier of a line unlocks while its time runs: the features come
// with the subscription and go with it. A tier without features has no row.
type TierFeatureMap struct {
	MapID string `gorm:"primaryKey;size:36;column:map_id" json:"map_id"`
	AppID string `gorm:"size:36;not null;uniqueIndex:idx_tier_feature_maps_tier,priority:1;column:app_id" json:"app_id"`
	Tier  string `gorm:"size:16;not null;uniqueIndex:idx_tier_feature_maps_tier,priority:2;column:tier" json:"tier"`
	// Comma-separated feature codes.
	FeatCodes string    `gorm:"size:700;not null;column:feat_codes" json:"feat_codes"`
	UpdatedAt time.Time `gorm:"not null;column:updated_at" json:"updated_at"`
}

// TableName returns the table of tier feature maps.
func (TierFeatureMap) TableName() string {
	return "tier_feature_maps"
}
