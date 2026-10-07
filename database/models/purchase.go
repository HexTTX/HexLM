package models

import "time"

// Item types a purchase or a price row sells. Where an item can be sold, whether it mints cards
// and how a refund takes it back all follow the type, never the item code.
const (
	ItemTypeTime      = "TIME"
	ItemTypeCoin      = "COIN"
	ItemTypeRebind    = "ReBind"
	ItemTypeSeatPack  = "SeatPack"
	ItemTypeFeatCode  = "FeatCode"
	ItemTypeFreeze    = "Freeze"
	ItemTypeBizAd     = "BizAd"
	ItemTypePhysGoods = "PhysGoods"
)

// Entries a purchase is made through. The first four are also the sale entries a price row
// lists; Issue and Invite mark the zero-amount purchases that batch issued trial cards and invite
// reward cards.
const (
	PurchaseChannelStore     = "Store"
	PurchaseChannelInApp     = "InApp"
	PurchaseChannelDirect    = "Direct"
	PurchaseChannelWholesale = "Wholesale"
	PurchaseChannelIssue     = "Issue"
	PurchaseChannelInvite    = "Invite"
)

// Purchase states. Paid and Fulfilled are separate steps: money arriving and the grant going out
// are two operations, and the second can fail. Refunds in flight live on the refund request, not
// here.
const (
	PurchaseStatusCreated   = "Created"
	PurchaseStatusPaid      = "Paid"
	PurchaseStatusFulfilled = "Fulfilled"
	PurchaseStatusClosed    = "Closed"
	PurchaseStatusRefunded  = "Refunded"
)

// CurrencyCNY is the only currency taken for now.
const CurrencyCNY = "CNY"

// PurchaseIDPrefix starts every purchase identifier.
const PurchaseIDPrefix = "pu"

// OutTradeNoPrefix starts the order number a purchase is known by at the payment channel.
const OutTradeNoPrefix = "pt"

// Level perks an in-app purchase can take: the level discount or the upgrade discount.
const (
	PurchasePerkLevel   = "Level"
	PurchasePerkUpgrade = "Upgrade"
)

// Where a purchase's hold on the daily payment cap stands.
const (
	CapStateHeld     = "Held"
	CapStateSettled  = "Settled"
	CapStateReleased = "Released"
)

// Purchase is one order on a line: what was sold through which entry, for how much, and how far
// it has gone. The cards a purchase mints hang off it, so it is also their batch. The item code
// and the amount are fixed when the purchase is made; later price changes never touch it.
type Purchase struct {
	// "pu" and sixteen Base58 characters; the order page address carries it, so it is unguessable.
	PurchaseID string `gorm:"primaryKey;size:18;column:purchase_id" json:"purchase_id"`
	// Derived from PurchaseID for people to read out; may collide, so it is looked up per line.
	DisplayCode    string  `gorm:"size:8;not null;index:idx_purchases_app_display,priority:2;column:display_code" json:"display_code"`
	AppID          string  `gorm:"size:36;not null;index:idx_purchases_app_display,priority:1;index:idx_purchases_app_purchased,priority:1;column:app_id" json:"app_id"`
	EndUserID      *string `gorm:"size:36;index:idx_purchases_end_user;column:end_user_id" json:"end_user_id,omitempty"`
	OrganizationID *string `gorm:"size:36;index:idx_purchases_organization;column:organization_id" json:"organization_id,omitempty"`
	Channel        string  `gorm:"size:16;not null;column:channel" json:"channel"`
	ItemType       string  `gorm:"size:16;not null;column:item_type" json:"item_type"`
	ItemCode       string  `gorm:"size:64;not null;column:item_code" json:"item_code"`
	EditionID      *string `gorm:"size:36;column:edition_id" json:"edition_id,omitempty"`
	// Seats of a seat order, cards of a wholesale order or of an issued batch; 0 elsewhere.
	Quantity int64 `gorm:"not null;default:0;column:quantity" json:"quantity"`
	// Unit: the currency's minor unit (fen for CNY), never a float.
	AmountMinor int64 `gorm:"not null;column:amount_minor" json:"amount_minor"`
	// What a coupon, a sale or a level perk took off; AmountMinor is what was left to pay (decisions
	// CouponShape, LevelPerkGaps). An in-app purchase's PerkKind is never set with SaleID.
	DiscountMinor    int64   `gorm:"not null;default:0;column:discount_minor" json:"discount_minor"`
	CouponID         *string `gorm:"size:36;index:idx_purchases_coupon;column:coupon_id" json:"coupon_id,omitempty"`
	SaleID           *string `gorm:"size:36;column:sale_id" json:"sale_id,omitempty"`
	PerkKind         *string `gorm:"size:16;column:perk_kind" json:"perk_kind,omitempty"`
	Currency         string  `gorm:"size:3;not null;column:currency" json:"currency"`
	PayChannel       string  `gorm:"size:16;not null;default:'';column:pay_channel" json:"pay_channel"`
	MerchantConfigID *string `gorm:"size:36;column:merchant_config_id" json:"merchant_config_id,omitempty"`
	// The order number sent to the channel, made when the buyer picks a way to pay. PurchaseID is
	// the order page's bearer credential and must not show up in channel bills, so this is its shadow.
	OutTradeNo *string `gorm:"size:24;uniqueIndex:idx_purchases_out_trade_no;column:out_trade_no" json:"out_trade_no,omitempty"`
	// The payment platform's transaction number; unique, so a replayed callback cannot land twice.
	PlatformTxnID *string `gorm:"size:64;uniqueIndex:idx_purchases_platform_txn;column:platform_txn_id" json:"platform_txn_id,omitempty"`
	ShipRef       string  `gorm:"size:64;not null;default:'';column:ship_ref" json:"ship_ref"`
	// The console's own note, such as what an issued batch is for; buyers never see it.
	Note          string  `gorm:"size:255;not null;default:'';column:note" json:"note"`
	SoldByAgentID *string `gorm:"size:36;index:idx_purchases_sold_by_agent;column:sold_by_agent_id" json:"sold_by_agent_id,omitempty"`
	BuyerAgentID  *string `gorm:"size:36;index:idx_purchases_buyer_agent;column:buyer_agent_id" json:"buyer_agent_id,omitempty"`
	// The console account that made the purchase; empty for store and in-app purchases.
	CreatedBy string `gorm:"size:36;not null;default:'';column:created_by" json:"created_by"`
	// A store buyer's email, sealed to this purchase. It waits for the order mail and is cleared
	// once the mail goes out, or at the cards' redeem deadline if it never does.
	BuyerEmail string `gorm:"size:512;not null;default:'';column:buyer_email" json:"-"`
	// What the channel handed over to pay with, as JSON: a QR payload or a page to open, its kind
	// and when the channel order lapses. Cleared once the purchase is paid or closed.
	PayEntry *string `gorm:"type:text;column:pay_entry" json:"-"`
	// Hash of the ticket a mobile payment comes back with; honoured only inside the payment window.
	ReturnTicket *string `gorm:"size:64;uniqueIndex:idx_purchases_return_ticket;column:return_ticket" json:"-"`
	// Retries after the money arrived: of the grant while Paid, of the order mail once Fulfilled.
	Attempts      int        `gorm:"not null;default:0;column:attempts" json:"-"`
	NextAttemptAt *time.Time `gorm:"index:idx_purchases_next_attempt;column:next_attempt_at" json:"-"`
	// How far the purchase's hold on the daily payment cap has gone: Held, Settled or Released;
	// empty when it never counted.
	CapState string `gorm:"size:16;not null;default:'';column:cap_state" json:"cap_state"`
	// When the buyer picked a way to pay; the active query and the payment window count from here.
	PayStartedAt *time.Time `gorm:"column:pay_started_at" json:"pay_started_at,omitempty"`
	// When the purchase moved to Paid; reconciliation books it on this day.
	PaidAt      *time.Time `gorm:"column:paid_at" json:"paid_at,omitempty"`
	FulfilledAt *time.Time `gorm:"column:fulfilled_at" json:"fulfilled_at,omitempty"`
	PurchasedAt time.Time  `gorm:"not null;index:idx_purchases_app_purchased,priority:2;index:idx_purchases_status_purchased,priority:2;column:purchased_at" json:"purchased_at"`
	Status      string     `gorm:"size:16;not null;index:idx_purchases_status_purchased,priority:1;column:status" json:"status"`
}

// TableName returns the table of purchases.
func (Purchase) TableName() string {
	return "purchases"
}
