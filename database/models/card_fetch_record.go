package models

import "time"

// CardFetchRecord is one time an agent fetched the card numbers of a paid wholesale order. It
// keeps who fetched, from which order and how many cards, never the numbers themselves; the
// owner's wholesale page lists these rows on its card fetch tab.
type CardFetchRecord struct {
	FetchID   string    `gorm:"primaryKey;size:36;column:fetch_id" json:"id"`
	CreatedAt time.Time `gorm:"not null;index:idx_card_fetch_records_user_created,priority:2;column:created_at" json:"created_at"`
	// The owner of the line, so the owner's list needs no join.
	UserID    string `gorm:"size:36;not null;index:idx_card_fetch_records_user_created,priority:1;column:user_id" json:"-"`
	AppID     string `gorm:"size:36;not null;index:idx_card_fetch_records_app;column:app_id" json:"app_id"`
	AgentID   string `gorm:"size:36;not null;index:idx_card_fetch_records_agent;column:agent_id" json:"agent_id"`
	AgentName string `gorm:"size:64;not null;column:agent_name" json:"agent_name"`
	// SupplyOrderNo is shared with the wholesale order the cards hang off; PurchaseID is that order.
	SupplyOrderNo string `gorm:"size:36;not null;column:supply_order_no" json:"supply_order_no"`
	PurchaseID    string `gorm:"size:36;not null;column:purchase_id" json:"batch_id"`
	ProductName   string `gorm:"size:100;not null;column:product_name" json:"product_name"`
	CardCount     int    `gorm:"not null;column:card_count" json:"count"`
	IP            string `gorm:"size:45;not null;column:ip" json:"-"`
}

// TableName returns the table of card fetch records.
func (CardFetchRecord) TableName() string {
	return "card_fetch_records"
}
