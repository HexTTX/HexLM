package services

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/kit/alert"

	"gorm.io/gorm"
)

const (
	orderPageSizeDefault = 15
	orderPageSizeMax     = 100
	// offlineRefMaxLen caps the offline payment reference typed when a console order is paid.
	offlineRefMaxLen = 64
	// orderAdvertiserMaxRunes and orderNoteMaxRunes cap what the console writes on an order.
	orderAdvertiserMaxRunes = 50
	orderNoteMaxRunes       = 150
	// consoleUnpaidAfter is how long a console order may wait for its money before it is flagged
	// and the owner reminded once.
	consoleUnpaidAfter = 24 * time.Hour
	// orderBuyersMax caps the identities one buyer search offers.
	orderBuyersMax = 10
	// orderUnpaidBatch caps how many reminders one pass sends.
	orderUnpaidBatch = 100
	// advertiserNotePrefix starts the note of an ad order: the advertiser is no party on the line,
	// so the name is kept with the order's note.
	advertiserNotePrefix = "广告主："
)

// Buyer kinds a console order is made for. Enterprise orders come with seat packs.
const (
	OrderBuyerUser = "user"
	OrderBuyerAd   = "ad"
	OrderBuyerOrg  = "org"
)

var (
	// ErrOrderFilterInvalid is returned for a status or source the order page does not know.
	ErrOrderFilterInvalid = errors.New("order filter invalid")
	// ErrOrderLineNotFound is returned for a line that does not exist or is not the owner's.
	ErrOrderLineNotFound = errors.New("order line not found")
	// ErrOrderBuyerInvalid is returned for a buyer that is no personal identity on the line.
	ErrOrderBuyerInvalid = errors.New("order buyer is no personal identity on the line")
	// ErrOrderAdvertiserInvalid is returned for an advertiser name missing, too long or on lines.
	ErrOrderAdvertiserInvalid = errors.New("advertiser name missing or too long")
	// ErrOrderItemNotForBuyer is returned for an item the buyer kind cannot be sold: ads go to
	// advertisers only, and advertisers buy nothing else.
	ErrOrderItemNotForBuyer = errors.New("item is not sold to this kind of buyer")
	// ErrOrderNoteInvalid is returned for a note longer than allowed.
	ErrOrderNoteInvalid = errors.New("order note too long")
	// ErrOrderNotConsole is returned for a step only console orders take.
	ErrOrderNotConsole = errors.New("order was not made in the console")
	// ErrOrderBuyerGone is returned for a personal console order whose identity was erased since:
	// there is nobody to grant to, so the order can only be voided.
	ErrOrderBuyerGone = errors.New("order buyer was erased")
	// ErrOfflineRefInvalid is returned for an offline payment reference missing or too long.
	ErrOfflineRefInvalid = errors.New("offline payment reference missing or too long")
	// ErrOfflineRefTaken is returned for an offline payment reference already booked on an order.
	ErrOfflineRefTaken = errors.New("offline payment reference already recorded")
)

// orderStatusGroups are the order page's status segments.
var orderStatusGroups = map[string]string{
	"created":   models.PurchaseStatusCreated,
	"paid":      models.PurchaseStatusPaid,
	"fulfilled": models.PurchaseStatusFulfilled,
	"closed":    models.PurchaseStatusClosed,
	"refunded":  models.PurchaseStatusRefunded,
}

// orderChannels are the entries the order page lists: the four that take money. Issued trial
// batches are zero-amount and stay on the card page.
var orderChannels = []string{
	models.PurchaseChannelStore, models.PurchaseChannelInApp, models.PurchaseChannelDirect, models.PurchaseChannelWholesale,
}

// consoleChannels are the entries whose orders are made in the console and paid offline.
var consoleChannels = []string{models.PurchaseChannelDirect, models.PurchaseChannelWholesale}

// directUserItemTypes are what a console order sells to a person; seat packs go to enterprises.
var directUserItemTypes = []string{
	models.ItemTypeTime, models.ItemTypeCoin, models.ItemTypeRebind, models.ItemTypeFreeze, models.ItemTypeFeatCode,
}

// OrderFilter narrows the order page: a status, an entry by its card-page source name, one line
// and a search over the order number, the merchant order number and the transaction number.
type OrderFilter struct {
	Status, Source, AppID, Query string
	Page, PageSize               int
}

// OrderView is one order as the order page shows it.
type OrderView struct {
	PurchaseID    string     `json:"purchase_id"`
	OrderCode     string     `json:"order_code"`
	AppID         string     `json:"app_id"`
	AppName       string     `json:"app_name"`
	Source        string     `json:"source"`
	ItemType      string     `json:"item_type"`
	ItemCode      string     `json:"item_code"`
	ItemWords     string     `json:"item_words"`
	AmountMinor   int64      `json:"amount_minor"`
	Currency      string     `json:"currency"`
	Status        string     `json:"status"`
	Overdue       bool       `json:"overdue"`
	PurchasedAt   time.Time  `json:"purchased_at"`
	PaidAt        *time.Time `json:"paid_at"`
	FulfilledAt   *time.Time `json:"fulfilled_at"`
	PayChannel    string     `json:"pay_channel"`
	Wallet        string     `json:"wallet"`
	OutTradeNo    string     `json:"out_trade_no"`
	PlatformTxnID string     `json:"platform_txn_id"`
	// Buyer is the identity of an in-app order or of a personal console order; a store order is
	// anonymous even after its cards are redeemed.
	Buyer      *IdentitySummary `json:"buyer"`
	Advertiser string           `json:"advertiser"`
	// BuyerAgent names the wholesaler of a wholesale order; Quantity is its packs.
	BuyerAgentID   string `json:"buyer_agent_id"`
	BuyerAgentName string `json:"buyer_agent_name"`
	// SoldByAgent names the agent a store or in-app order is recorded for.
	SoldByAgentID   string `json:"sold_by_agent_id"`
	SoldByAgentName string `json:"sold_by_agent_name"`
	// BuyerOrg names the organization of a seat order, named even after it was deleted; Quantity
	// is its seats.
	BuyerOrgID   string `json:"buyer_org_id"`
	BuyerOrgName string `json:"buyer_org_name"`
	// What a level perk, a coupon or a sale took off, and which: the perk's kind (Level or Upgrade),
	// the coupon's code or the sale's name, the last two empty once deleted.
	DiscountMinor int64  `json:"discount_minor"`
	PerkKind      string `json:"perk_kind"`
	CouponCode    string `json:"coupon_code"`
	SaleName      string `json:"sale_name"`
	Quantity      int64  `json:"quantity"`
	CreatedByName string `json:"created_by_name"`
	Note          string `json:"note"`
	CardTotal     int64  `json:"card_total"`
	CardRedeemed  int64  `json:"card_redeemed"`
	// The latest refund ask on the order, empty when there is none.
	RefundAskID  string `json:"refund_ask_id"`
	RefundStatus string `json:"refund_status"`
}

// OrderBuyer is an identity a personal console order can be made for.
type OrderBuyer = IdentitySummary

// OrderCreateInput is one console order: the line, who buys (an identity of the line or an
// advertiser by name), the price row picked by type, code and edition code, and a note.
type OrderCreateInput struct {
	OwnerID    string
	AppID      string
	Buyer      string
	EndUserID  string
	Advertiser string
	// A seat order names the organization, renews or adds, and the seats: for a renewal none keeps
	// the organization's.
	OrganizationID string
	SeatAction     string
	Seats          int64
	ItemType       string
	ItemCode       string
	Edition        string
	Note           string
}

// OrderService runs the order page (FD 二十九): every order that takes money, and the console's
// own orders from creation through the offline payment, a void or the reminder when one waits.
type OrderService struct {
	db *gorm.DB
}

// NewOrderService creates the service. A DB may be injected for tests.
func NewOrderService(db ...*gorm.DB) *OrderService {
	return &OrderService{db: selectServiceDB(db...)}
}

// List returns one page of the owner's orders across lines, newest first, with the total that
// match.
func (s *OrderService) List(ownerID string, filter OrderFilter, now time.Time) ([]OrderView, int64, error) {
	query := s.db.Model(&models.Purchase{}).Where("app_id IN (?) AND channel IN ?", ownerLines(s.db, ownerID), orderChannels)
	if filter.Status != "" {
		status, ok := orderStatusGroups[filter.Status]
		if !ok {
			return nil, 0, ErrOrderFilterInvalid
		}
		query = query.Where("status = ?", status)
	}
	if filter.Source != "" {
		channel, ok := cardBatchChannels[filter.Source]
		if !ok || !slices.Contains(orderChannels, channel) {
			return nil, 0, ErrOrderFilterInvalid
		}
		query = query.Where("channel = ?", channel)
	}
	if filter.AppID != "" {
		query = query.Where("app_id = ?", filter.AppID)
	}
	if keyword := kit.SanitizeSearchKeyword(strings.TrimSpace(filter.Query)); keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where("(display_code LIKE ? OR out_trade_no LIKE ? OR platform_txn_id LIKE ?)", like, like, like)
	}
	var total int64
	if err := query.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	size := filter.PageSize
	if size <= 0 {
		size = orderPageSizeDefault
	}
	size = min(size, orderPageSizeMax)
	page := max(filter.Page, 1)
	var purchases []models.Purchase
	if err := query.Order("purchased_at DESC, purchase_id DESC").Limit(size).Offset((page - 1) * size).Find(&purchases).Error; err != nil {
		return nil, 0, err
	}
	views, err := s.views(purchases, now)
	return views, total, err
}

// View returns one of the owner's orders.
func (s *OrderService) View(ownerID, purchaseID string, now time.Time) (*OrderView, error) {
	var purchase models.Purchase
	err := s.db.Where("purchase_id = ? AND app_id IN (?) AND channel IN ?", purchaseID, ownerLines(s.db, ownerID), orderChannels).
		Take(&purchase).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrPurchaseNotFound
	}
	if err != nil {
		return nil, err
	}
	views, err := s.views([]models.Purchase{purchase}, now)
	if err != nil {
		return nil, err
	}
	return &views[0], nil
}

// Items lists what a console order can sell on the owner's line: rows open to the console entry,
// for a person, an advertiser or an organization.
func (s *OrderService) Items(ownerID, appID string) ([]StoreItem, error) {
	app, err := s.ownedApp(ownerID, appID)
	if err != nil {
		return nil, err
	}
	items, err := saleItems(s.db, app, models.PurchaseChannelDirect)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(items, func(item StoreItem) bool {
		return !slices.Contains(directUserItemTypes, item.ItemType) && item.ItemType != models.ItemTypeBizAd && item.ItemType != models.ItemTypeSeatPack
	}), nil
}

// Buyers finds the personal identities on the owner's line whose user name contains the keyword,
// or whose email or phone number is the keyword. Enterprise identities are not offered: their time
// is their organization's.
func (s *OrderService) Buyers(ownerID, appID, keyword string) ([]OrderBuyer, error) {
	if _, err := s.ownedApp(ownerID, appID); err != nil {
		return nil, err
	}
	buyers := []OrderBuyer{}
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return buyers, nil
	}
	match, args := "credentials.user_name LIKE ?", []any{"%" + kit.SanitizeSearchKeyword(keyword) + "%"}
	if digest, err := kit.ContactDigest(kit.ContactEmail, keyword); err == nil {
		match, args = match+" OR credentials.email_digest = ?", append(args, digest)
	}
	if digest, err := kit.ContactDigest(kit.ContactPhone, keyword); err == nil {
		match, args = match+" OR credentials.phone_digest = ?", append(args, digest)
	}
	var ids []string
	if err := s.db.Model(&models.EndUser{}).Joins("JOIN credentials ON credentials.end_user_id = end_users.end_user_id").
		Where("end_users.app_id = ? AND credentials.organization_id IS NULL", appID).Where("("+match+")", args...).
		Order("end_users.created_at DESC, end_users.end_user_id").Limit(orderBuyersMax).
		Pluck("end_users.end_user_id", &ids).Error; err != nil {
		return nil, err
	}
	summaries, err := loadIdentitySummaries(s.db, ids)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		if summary, ok := summaries[id]; ok {
			buyers = append(buyers, *summary)
		}
	}
	return buyers, nil
}

// Create makes a console order at the current price and leaves it waiting for the money, which
// arrives offline. A personal order is tried on its identity first and refused when it would not
// apply once paid, the same as an in-app order.
func (s *OrderService) Create(input OrderCreateInput, now time.Time) (*models.Purchase, error) {
	app, err := s.ownedApp(input.OwnerID, input.AppID)
	if err != nil {
		return nil, err
	}
	note := strings.TrimSpace(input.Note)
	if utf8.RuneCountInString(note) > orderNoteMaxRunes {
		return nil, ErrOrderNoteInvalid
	}
	row, err := saleRow(s.db, app, models.PurchaseChannelDirect, input.ItemType, input.ItemCode, input.Edition)
	if err != nil {
		return nil, err
	}
	purchase := models.Purchase{
		AppID: app.AppID, Channel: models.PurchaseChannelDirect, ItemType: row.ItemType, ItemCode: row.ItemCode,
		AmountMinor: row.AmountMinor, Status: models.PurchaseStatusCreated, CreatedBy: input.OwnerID, Note: note,
	}
	if row.EditionID != "" {
		purchase.EditionID = &row.EditionID
	}
	switch input.Buyer {
	case OrderBuyerUser:
		if !slices.Contains(directUserItemTypes, row.ItemType) {
			return nil, ErrOrderItemNotForBuyer
		}
		if err := s.personalBuyer(app.AppID, input.EndUserID); err != nil {
			return nil, err
		}
		endUserID := input.EndUserID
		purchase.EndUserID = &endUserID
		if err := NewInAppService(s.db).checkFits(&purchase, now); err != nil {
			return nil, err
		}
	case OrderBuyerAd:
		if row.ItemType != models.ItemTypeBizAd {
			return nil, ErrOrderItemNotForBuyer
		}
		advertiser := strings.TrimSpace(input.Advertiser)
		if advertiser == "" || utf8.RuneCountInString(advertiser) > orderAdvertiserMaxRunes || strings.ContainsAny(advertiser, "\r\n") {
			return nil, ErrOrderAdvertiserInvalid
		}
		purchase.Note = advertiserNotePrefix + advertiser
		if note != "" {
			purchase.Note += "\n" + note
		}
	case OrderBuyerOrg:
		if row.ItemType != models.ItemTypeSeatPack {
			return nil, ErrOrderItemNotForBuyer
		}
		if err := s.priceSeatOrder(&purchase, row, input, now); err != nil {
			return nil, err
		}
	default:
		return nil, ErrOrderBuyerInvalid
	}
	PreparePurchase(&purchase, now)
	remind := purchase.PurchasedAt.Add(consoleUnpaidAfter)
	purchase.NextAttemptAt = &remind
	if err := s.db.Create(&purchase).Error; err != nil {
		return nil, err
	}
	return &purchase, nil
}

// priceSeatOrder makes a console order a seat order for an enabled organization of the line:
// a renewal for the seats given or the organization's, at the row's unit per seat; an
// add-on for the seats given up to the end date, priced by the days left (decisions SeatOpening,
// SeatGaps).
func (s *OrderService) priceSeatOrder(purchase *models.Purchase, row *models.Pricing, input OrderCreateInput, now time.Time) error {
	periodDays, err := ParseSeatDays(row.ItemCode)
	if err != nil {
		return err
	}
	var org models.Organization
	err = s.db.Where("organization_id = ? AND app_id = ?", input.OrganizationID, row.AppID).Take(&org).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrSeatOrganizationInvalid
	}
	if err != nil {
		return err
	}
	if org.Status != models.OrgStatusActive {
		return ErrSeatOrganizationInvalid
	}
	order := seatOrder{periodDays: periodDays}
	seats := input.Seats
	switch input.SeatAction {
	case SeatActionRenew:
		if seats == 0 {
			seats = int64(org.SeatCap)
		}
	case SeatActionAdd:
		if org.ExpiresAt == nil || !org.ExpiresAt.After(now) {
			return ErrSeatAddNeedsTerm
		}
		order.add, order.remainingDays = true, seatRemainingDays(*org.ExpiresAt, now)
	default:
		return ErrSeatOrderInvalid
	}
	if seats < 1 || seats > SeatOrderSeatsMax {
		return ErrSeatOrderInvalid
	}
	organizationID := org.OrganizationID
	purchase.OrganizationID, purchase.Quantity = &organizationID, seats
	purchase.ItemCode, purchase.AmountMinor = order.itemCode(), seatOrderAmount(row.AmountMinor, seats, order)
	return nil
}

// personalBuyer checks that an identity is on the line and is no enterprise identity.
func (s *OrderService) personalBuyer(appID, endUserID string) error {
	if endUserID == "" {
		return ErrOrderBuyerInvalid
	}
	var count int64
	if err := s.db.Model(&models.EndUser{}).Joins("JOIN credentials ON credentials.end_user_id = end_users.end_user_id").
		Where("end_users.end_user_id = ? AND end_users.app_id = ? AND credentials.organization_id IS NULL", endUserID, appID).
		Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		return ErrOrderBuyerInvalid
	}
	return nil
}

// MarkPaid books the offline payment of a console order and hands out what it sold in the same
// transaction: time and the like straight onto the identity, rebind codes minted as the store
// does, an ad order nothing at all. What would not go out leaves the order unpaid, with the
// reason. The order number typed stands in for the re-authentication.
func (s *OrderService) MarkPaid(ownerID, purchaseID, offlineRef, confirm string, now time.Time) error {
	offlineRef = strings.TrimSpace(offlineRef)
	if offlineRef == "" || len(offlineRef) > offlineRefMaxLen {
		return ErrOfflineRefInvalid
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		purchase, err := ownedPurchase(tx, ownerID, purchaseID)
		if err != nil {
			return err
		}
		if !slices.Contains(consoleChannels, purchase.Channel) {
			return ErrOrderNotConsole
		}
		if err := confirmed(purchase, confirm); err != nil {
			return err
		}
		if purchase.Status != models.PurchaseStatusCreated {
			return ErrPurchaseStateConflict
		}
		var taken int64
		if err := tx.Model(&models.Purchase{}).Where("platform_txn_id = ?", offlineRef).Count(&taken).Error; err != nil {
			return err
		}
		if taken > 0 {
			return ErrOfflineRefTaken
		}
		if err := advancePurchaseInTx(tx, purchase.PurchaseID, models.PurchaseStatusPaid, now); err != nil {
			return err
		}
		if err := tx.Model(&models.Purchase{}).Where("purchase_id = ?", purchase.PurchaseID).
			Updates(map[string]any{"platform_txn_id": offlineRef, "paid_at": now, "next_attempt_at": nil}).Error; err != nil {
			if isUniqueViolationOn(err, "purchases", "idx_purchases_platform_txn", "platform_txn_id") {
				return ErrOfflineRefTaken
			}
			return err
		}
		if err := handOutConsoleOrderInTx(tx, purchase, now); err != nil {
			return err
		}
		return advancePurchaseInTx(tx, purchase.PurchaseID, models.PurchaseStatusFulfilled, now)
	})
	if isUniqueViolationOn(err, "purchases", "idx_purchases_platform_txn", "platform_txn_id") {
		return ErrOfflineRefTaken
	}
	return err
}

// handOutConsoleOrderInTx gives out what a paid console order sold; a wholesale order mints its
// cards for the wholesaler.
func handOutConsoleOrderInTx(tx *gorm.DB, purchase *models.Purchase, now time.Time) error {
	if purchase.Channel == models.PurchaseChannelWholesale {
		return mintWholesaleInTx(tx, purchase, now)
	}
	if purchase.ItemType == models.ItemTypeBizAd {
		return nil
	}
	if purchase.ItemType == models.ItemTypeSeatPack {
		return applySeatOrderInTx(tx, purchase, now)
	}
	if purchase.EndUserID == nil || *purchase.EndUserID == "" {
		return ErrOrderBuyerGone
	}
	if purchase.ItemType == models.ItemTypeRebind {
		count, err := ParseRebindCount(purchase.ItemCode)
		if err != nil {
			return err
		}
		_, err = mintRedeemCodesInTx(tx, MintInput{
			AppID: purchase.AppID, PurchaseID: purchase.PurchaseID, Kind: models.RedeemCodeKindPaid, Count: int(count),
			ExpiresAt: RedeemDeadline(models.RedeemCodeKindPaid, now), Now: now,
		})
		return err
	}
	grant, err := PurchaseGrant(purchase)
	if err != nil {
		return err
	}
	_, err = applyGrantInTx(tx, purchase.AppID, *purchase.EndUserID, grant, now)
	return err
}

// Void closes a console order the money never came for; the owner pays nothing back since none
// was booked.
func (s *OrderService) Void(ownerID, purchaseID string, now time.Time) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		purchase, err := ownedPurchase(tx, ownerID, purchaseID)
		if err != nil {
			return err
		}
		if !slices.Contains(consoleChannels, purchase.Channel) {
			return ErrOrderNotConsole
		}
		if err := advancePurchaseInTx(tx, purchase.PurchaseID, models.PurchaseStatusClosed, now); err != nil {
			return err
		}
		return tx.Model(&models.Purchase{}).Where("purchase_id = ?", purchase.PurchaseID).Update("next_attempt_at", nil).Error
	})
}

// RemindUnpaid tells the owners about console orders a day old and still unpaid, once each: the
// reminder is claimed by clearing its time before it is sent.
func (s *OrderService) RemindUnpaid(now time.Time) (int, error) {
	var due []models.Purchase
	if err := s.db.Where("status = ? AND channel IN ? AND next_attempt_at IS NOT NULL AND next_attempt_at <= ?",
		models.PurchaseStatusCreated, consoleChannels, now).Order("next_attempt_at").Limit(orderUnpaidBatch).Find(&due).Error; err != nil {
		return 0, err
	}
	sent := 0
	for i := range due {
		purchase := &due[i]
		result := s.db.Model(&models.Purchase{}).Where("purchase_id = ? AND status = ? AND next_attempt_at IS NOT NULL",
			purchase.PurchaseID, models.PurchaseStatusCreated).Update("next_attempt_at", nil)
		if result.Error != nil {
			return sent, result.Error
		}
		if result.RowsAffected != 1 {
			continue
		}
		var app models.App
		if err := s.db.Unscoped().Select("name", "user_id").Where("app_id = ?", purchase.AppID).Take(&app).Error; err != nil {
			return sent, err
		}
		alert.SendEvent("order.unpaid", alert.LevelWarning, "order.unpaid:"+purchase.PurchaseID, "一张后台单还没收款",
			fmt.Sprintf("%s 订单 %s 开单满一天还没登记收款。请到交易订单页催收，或作废这一单。", app.Name, purchase.DisplayCode),
			alert.Field{Key: "user_id", Value: app.UserID}, alert.Field{Key: "app_id", Value: purchase.AppID},
			alert.Field{Key: "purchase_id", Value: purchase.PurchaseID})
		sent++
	}
	return sent, nil
}

// RunUnpaidPass sends one round of reminders; the scheduler calls it, and failures are logged
// rather than returned.
func (s *OrderService) RunUnpaidPass(now time.Time) {
	sent, err := s.RemindUnpaid(now)
	if kit.Logger == nil {
		return
	}
	if err != nil {
		kit.SugaredLogger.Warnf("unpaid order reminders failed: %v", err)
	} else if sent > 0 {
		kit.SugaredLogger.Infof("reminded owners of %d unpaid console orders", sent)
	}
}

func (s *OrderService) ownedApp(ownerID, appID string) (*models.App, error) {
	var app models.App
	err := s.db.Where("app_id = ? AND user_id = ?", appID, ownerID).Take(&app).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrOrderLineNotFound
	}
	if err != nil {
		return nil, err
	}
	return &app, nil
}

// splitAdvertiser takes the advertiser out of an ad order's note.
func splitAdvertiser(purchase *models.Purchase) (advertiser, note string) {
	if purchase.ItemType != models.ItemTypeBizAd {
		return "", purchase.Note
	}
	first, rest, _ := strings.Cut(purchase.Note, "\n")
	if name, ok := strings.CutPrefix(first, advertiserNotePrefix); ok {
		return name, rest
	}
	return "", purchase.Note
}

// views joins orders with their lines, configs, buyers, cards, refund asks and the accounts that
// made them.
func (s *OrderService) views(purchases []models.Purchase, now time.Time) ([]OrderView, error) {
	views := make([]OrderView, 0, len(purchases))
	if len(purchases) == 0 {
		return views, nil
	}
	purchaseIDs, appIDs, merchantIDs, buyerIDs, userIDs, agentIDs, orgIDs := []string{}, []string{}, []string{}, []string{}, []string{}, []string{}, []string{}
	couponIDs, saleIDs := []string{}, []string{}
	for i := range purchases {
		purchase := &purchases[i]
		purchaseIDs, appIDs = append(purchaseIDs, purchase.PurchaseID), append(appIDs, purchase.AppID)
		if purchase.MerchantConfigID != nil {
			merchantIDs = append(merchantIDs, *purchase.MerchantConfigID)
		}
		if purchase.EndUserID != nil {
			buyerIDs = append(buyerIDs, *purchase.EndUserID)
		}
		if purchase.BuyerAgentID != nil {
			agentIDs = append(agentIDs, *purchase.BuyerAgentID)
		}
		if purchase.SoldByAgentID != nil {
			agentIDs = append(agentIDs, *purchase.SoldByAgentID)
		}
		if purchase.OrganizationID != nil {
			orgIDs = append(orgIDs, *purchase.OrganizationID)
		}
		if purchase.CreatedBy != "" {
			userIDs = append(userIDs, purchase.CreatedBy)
		}
		if purchase.CouponID != nil {
			couponIDs = append(couponIDs, *purchase.CouponID)
		}
		if purchase.SaleID != nil {
			saleIDs = append(saleIDs, *purchase.SaleID)
		}
	}
	promotions, err := promotionNames(s.db, couponIDs, saleIDs)
	if err != nil {
		return nil, err
	}
	apps := map[string]string{}
	var foundApps []models.App
	if err := s.db.Unscoped().Select("app_id", "name").Where("app_id IN ?", appIDs).Find(&foundApps).Error; err != nil {
		return nil, err
	}
	for _, app := range foundApps {
		apps[app.AppID] = app.Name
	}
	merchants := map[string]models.MerchantConfig{}
	if len(merchantIDs) > 0 {
		var found []models.MerchantConfig
		if err := s.db.Select("merchant_config_id", "pay_channel", "wallet").Where("merchant_config_id IN ?", merchantIDs).Find(&found).Error; err != nil {
			return nil, err
		}
		for _, merchant := range found {
			merchants[merchant.MerchantConfigID] = merchant
		}
	}
	buyers, err := loadIdentitySummaries(s.db, buyerIDs)
	if err != nil {
		return nil, err
	}
	users := map[string]string{}
	if len(userIDs) > 0 {
		var foundUsers []models.User
		if err := s.db.Unscoped().Select("user_id", "username", "display_name").Where("user_id IN ?", userIDs).Find(&foundUsers).Error; err != nil {
			return nil, err
		}
		for _, user := range foundUsers {
			users[user.UserID] = cmp.Or(strings.TrimSpace(user.DisplayName), user.Username)
		}
	}
	// A deleted agent is still named on the orders he bought or was credited with.
	agents := map[string]string{}
	if len(agentIDs) > 0 {
		var foundAgents []models.Agent
		if err := s.db.Unscoped().Select("agent_id", "name").Where("agent_id IN ?", agentIDs).Find(&foundAgents).Error; err != nil {
			return nil, err
		}
		for _, agent := range foundAgents {
			agents[agent.AgentID] = agent.Name
		}
	}
	// A deleted organization leaves its seat orders without a name.
	orgs := map[string]string{}
	if len(orgIDs) > 0 {
		var foundOrgs []models.Organization
		if err := s.db.Select("organization_id", "name").Where("organization_id IN ?", orgIDs).Find(&foundOrgs).Error; err != nil {
			return nil, err
		}
		for _, org := range foundOrgs {
			orgs[org.OrganizationID] = org.Name
		}
	}
	var cardRows []cardBatchCountRow
	if err := s.db.Model(&models.RedeemCode{}).
		Select("purchase_id, COUNT(*) AS total, SUM(CASE WHEN redeemed_at IS NOT NULL THEN 1 ELSE 0 END) AS redeemed").
		Where("purchase_id IN ?", purchaseIDs).Group("purchase_id").Scan(&cardRows).Error; err != nil {
		return nil, err
	}
	cards := map[string]cardBatchCountRow{}
	for _, row := range cardRows {
		cards[row.PurchaseID] = row
	}
	var asks []models.RefundAsk
	if err := s.db.Select("ask_id", "purchase_id", "status", "submitted_at").Where("purchase_id IN ?", purchaseIDs).
		Order("submitted_at DESC, ask_id DESC").Find(&asks).Error; err != nil {
		return nil, err
	}
	latestAsks := map[string]models.RefundAsk{}
	for _, ask := range asks {
		if _, seen := latestAsks[ask.PurchaseID]; !seen {
			latestAsks[ask.PurchaseID] = ask
		}
	}
	for i := range purchases {
		purchase := &purchases[i]
		words, err := PurchaseItemWords(s.db, purchase)
		if err != nil {
			return nil, err
		}
		view := OrderView{
			PurchaseID: purchase.PurchaseID, OrderCode: purchase.DisplayCode, AppID: purchase.AppID, AppName: apps[purchase.AppID],
			Source: CardBatchSourceOf(purchase.Channel), ItemType: purchase.ItemType, ItemCode: purchase.ItemCode, ItemWords: words,
			AmountMinor: purchase.AmountMinor, Currency: purchase.Currency, Status: purchase.Status, PurchasedAt: purchase.PurchasedAt,
			PaidAt: purchase.PaidAt, FulfilledAt: purchase.FulfilledAt, PayChannel: purchase.PayChannel,
			CreatedByName: users[purchase.CreatedBy], CardTotal: cards[purchase.PurchaseID].Total,
			CardRedeemed: cards[purchase.PurchaseID].Redeemed,
		}
		view.Overdue = purchase.Status == models.PurchaseStatusCreated && slices.Contains(consoleChannels, purchase.Channel) &&
			!now.Before(purchase.PurchasedAt.Add(consoleUnpaidAfter))
		view.Advertiser, view.Note = splitAdvertiser(purchase)
		if purchase.MerchantConfigID != nil {
			merchant := merchants[*purchase.MerchantConfigID]
			view.PayChannel, view.Wallet = merchant.PayChannel, merchant.Wallet
		}
		if purchase.OutTradeNo != nil {
			view.OutTradeNo = *purchase.OutTradeNo
		}
		if purchase.PlatformTxnID != nil {
			view.PlatformTxnID = *purchase.PlatformTxnID
		}
		if purchase.EndUserID != nil && purchase.Channel != models.PurchaseChannelStore {
			view.Buyer = buyers[*purchase.EndUserID]
		}
		if purchase.BuyerAgentID != nil {
			view.BuyerAgentID, view.BuyerAgentName = *purchase.BuyerAgentID, agents[*purchase.BuyerAgentID]
		}
		if purchase.SoldByAgentID != nil {
			view.SoldByAgentID, view.SoldByAgentName = *purchase.SoldByAgentID, agents[*purchase.SoldByAgentID]
		}
		if purchase.OrganizationID != nil {
			view.BuyerOrgID, view.BuyerOrgName = *purchase.OrganizationID, orgs[*purchase.OrganizationID]
		}
		view.Quantity = purchase.Quantity
		view.DiscountMinor = purchase.DiscountMinor
		if purchase.PerkKind != nil {
			view.PerkKind = *purchase.PerkKind
		}
		if purchase.CouponID != nil {
			view.CouponCode = promotions[*purchase.CouponID]
		}
		if purchase.SaleID != nil {
			view.SaleName = promotions[*purchase.SaleID]
		}
		if ask, ok := latestAsks[purchase.PurchaseID]; ok {
			view.RefundAskID, view.RefundStatus = ask.AskID, ask.Status
		}
		views = append(views, view)
	}
	return views, nil
}
