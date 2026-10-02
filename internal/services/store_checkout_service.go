package services

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/payment"

	"gorm.io/gorm"
)

var (
	// ErrStoreClosed is returned while a store sells nothing: its store switch is off, its line is
	// disabled, or the buyer came through an agent's link while the line's agent switch is off.
	ErrStoreClosed = errors.New("store is closed")
	// ErrStoreItemUnavailable is returned for an item the store does not sell.
	ErrStoreItemUnavailable = errors.New("item is not sold in the store")
	// ErrStoreRequestInvalid is returned for a malformed buyer request, such as an unknown wallet or
	// an unknown pay mode.
	ErrStoreRequestInvalid = errors.New("store request is invalid")
	// ErrStoreEmailInvalid is returned for a buyer email that is not an address.
	ErrStoreEmailInvalid = errors.New("buyer email is invalid")
	// ErrReturnTicketInvalid is returned for a return ticket that is unknown or past its window.
	ErrReturnTicketInvalid = errors.New("return ticket is unknown or lapsed")
)

// Ways a buyer pays in the store: by scanning a QR code, or on a phone through the wallet's mobile
// page.
const (
	StorePayModeScan   = "scan"
	StorePayModeMobile = "mobile"
)

// Kinds of pay entry: a QR payload to draw, or a page to open.
const (
	StorePayEntryQR  = "qr"
	StorePayEntryURL = "url"
)

// storeWallets are the wallets a store offers, in the order its pages list them.
var storeWallets = []string{models.WalletWeChat, models.WalletAlipay}

// StoreItem is one thing a store sells. Features are what a TIME tier bundles.
type StoreItem struct {
	ItemType    string   `json:"item_type"`
	ItemCode    string   `json:"item_code"`
	AmountMinor int64    `json:"amount_minor"`
	Features    []string `json:"features"`
}

// StoreView is what a store page shows. StoreID is the link the view was read through, after
// following a retired one; a closed store lists nothing.
type StoreView struct {
	StoreID      string      `json:"store_id"`
	LineName     string      `json:"line_name"`
	LineIcon     string      `json:"line_icon"`
	Open         bool        `json:"open"`
	Items        []StoreItem `json:"items"`
	Wallets      []string    `json:"wallets"`
	EmailEnabled bool        `json:"email_enabled"`
}

// StorePayEntry is what a buyer pays through, kept on the purchase until it is paid or closed.
type StorePayEntry struct {
	Wallet    string    `json:"wallet"`
	Kind      string    `json:"kind"`
	Content   string    `json:"content"`
	ExpiresAt time.Time `json:"expires_at"`
}

// StoreOrderCard is one card of an order. Code is there only while the card can be redeemed.
type StoreOrderCard struct {
	State     string    `json:"state"`
	Code      string    `json:"code,omitempty"`
	ExpiresAt time.Time `json:"expires_at"`
}

// StoreOrderView is what an order page shows; what is set follows the purchase state.
type StoreOrderView struct {
	LineName    string    `json:"line_name"`
	LineIcon    string    `json:"line_icon"`
	ItemType    string    `json:"item_type"`
	ItemCode    string    `json:"item_code"`
	AmountMinor int64     `json:"amount_minor"`
	DisplayCode string    `json:"display_code"`
	PurchasedAt time.Time `json:"purchased_at"`
	Status      string    `json:"status"`
	// While waiting: when the order closes, the wallets it can still pick, and what it pays
	// through once a wallet is picked. PayLapsed marks a picked wallet whose channel order never
	// came back; such an order can only be placed again.
	PayDeadline *time.Time     `json:"pay_deadline,omitempty"`
	Wallets     []string       `json:"wallets,omitempty"`
	Pay         *StorePayEntry `json:"pay,omitempty"`
	PayLapsed   bool           `json:"pay_lapsed,omitempty"`
	// Paid but the cards could not be issued after every retry; a person takes it from here.
	Stuck bool             `json:"stuck,omitempty"`
	Cards []StoreOrderCard `json:"cards,omitempty"`
	// The store to go back to, the link the order belongs to; empty while that store is closed.
	StoreID string `json:"store_id,omitempty"`
}

// StoreOrderInput is what a buyer orders.
type StoreOrderInput struct {
	ItemType string
	ItemCode string
	Email    string
}

// StorePayInput is the buyer's pick of a way to pay.
type StorePayInput struct {
	PurchaseID string
	Wallet     string
	Mode       string
	ClientIP   string
}

// StoreCheckoutService serves the public store: what a store sells, placing and paying an
// order, and what an order page shows.
type StoreCheckoutService struct {
	db *gorm.DB
}

// NewStoreCheckoutService creates the service. A DB may be injected for tests.
func NewStoreCheckoutService(db ...*gorm.DB) *StoreCheckoutService {
	return &StoreCheckoutService{db: selectServiceDB(db...)}
}

// openStore follows a store address to its current link and the line behind it.
func (s *StoreCheckoutService) openStore(storeID string) (*models.StoreLink, *models.App, error) {
	links := NewStoreLinkService(s.db)
	target, err := links.Resolve(storeID)
	if err != nil {
		return nil, nil, err
	}
	if target.RedirectTo != "" {
		if target, err = links.Resolve(target.RedirectTo); err != nil {
			return nil, nil, err
		}
		if target.RedirectTo != "" {
			return nil, nil, ErrStoreLinkNotFound
		}
	}
	var app models.App
	if err := s.db.Where("app_id = ?", target.Link.AppID).Take(&app).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, ErrStoreLinkNotFound
		}
		return nil, nil, err
	}
	return target.Link, &app, nil
}

// storeOpen reports whether a store sells: its store switch on and its line enabled, and for an
// agent's link the line's agent switch on as well.
func storeOpen(app *models.App, link *models.StoreLink) bool {
	return app.MarketEnabled && app.Status == models.AppStatusActive && (link.AgentID == nil || app.AgentEnabled)
}

// View reads what a store page shows.
func (s *StoreCheckoutService) View(storeID string) (*StoreView, error) {
	link, app, err := s.openStore(storeID)
	if err != nil {
		return nil, err
	}
	view := &StoreView{StoreID: link.StoreID, LineName: app.Name, LineIcon: app.Icon, Items: []StoreItem{}, Wallets: []string{}}
	if !storeOpen(app, link) {
		return view, nil
	}
	view.Open = true
	if view.Items, err = s.storeItems(app); err != nil {
		return nil, err
	}
	if view.Wallets, err = s.storeWalletsOf(app); err != nil {
		return nil, err
	}
	sender, _, err := NewSenderConfigService(s.db).EnabledSender(app.UserID, models.SenderChannelEmail)
	if err != nil {
		return nil, err
	}
	view.EmailEnabled = sender != nil
	return view, nil
}

// storeItems lists the rows a line sells in the store: open to the store, of a type the line
// sells now, and not tied to an edition.
func (s *StoreCheckoutService) storeItems(app *models.App) ([]StoreItem, error) {
	var rows []models.Pricing
	if err := s.db.Where("app_id = ? AND edition_id = ''", app.AppID).Order("created_at, price_id").Find(&rows).Error; err != nil {
		return nil, err
	}
	types := PriceTypesFor(app.BillingMode)
	items := []StoreItem{}
	for _, row := range rows {
		if !slices.Contains(types, row.ItemType) || !slices.Contains(strings.Split(row.Channels, ","), models.PurchaseChannelStore) {
			continue
		}
		item := StoreItem{ItemType: row.ItemType, ItemCode: row.ItemCode, AmountMinor: row.AmountMinor, Features: []string{}}
		if row.ItemType == models.ItemTypeTime {
			features, err := TierFeatureCodes(s.db, app.AppID, strings.SplitN(row.ItemCode, ":", 2)[0])
			if err != nil {
				return nil, err
			}
			if features != nil {
				item.Features = features
			}
		}
		items = append(items, item)
	}
	return items, nil
}

// storeWalletsOf lists the wallets the line has a working merchant config for.
func (s *StoreCheckoutService) storeWalletsOf(app *models.App) ([]string, error) {
	merchants := NewMerchantConfigService(s.db)
	wallets := []string{}
	for _, wallet := range storeWallets {
		merchant, err := merchants.EffectiveMerchant(app, wallet)
		if err != nil {
			return nil, err
		}
		if merchant != nil {
			wallets = append(wallets, wallet)
		}
	}
	return wallets, nil
}

// CreateOrder places an order through a store address. The price comes from the line's price
// list and the agent from the link; the request carries neither. An email the line cannot send
// to is not kept.
func (s *StoreCheckoutService) CreateOrder(storeID string, input StoreOrderInput, now time.Time) (*models.Purchase, error) {
	link, app, err := s.openStore(storeID)
	if err != nil {
		return nil, err
	}
	if !storeOpen(app, link) {
		return nil, ErrStoreClosed
	}
	var row models.Pricing
	err = s.db.Where("app_id = ? AND item_type = ? AND item_code = ? AND edition_id = ''", app.AppID, input.ItemType, input.ItemCode).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrStoreItemUnavailable
	}
	if err != nil {
		return nil, err
	}
	if !slices.Contains(PriceTypesFor(app.BillingMode), row.ItemType) || !slices.Contains(strings.Split(row.Channels, ","), models.PurchaseChannelStore) {
		return nil, ErrStoreItemUnavailable
	}
	email := ""
	if strings.TrimSpace(input.Email) != "" {
		if email, err = kit.NormalizeShopBuyerEmail(input.Email); err != nil {
			return nil, ErrStoreEmailInvalid
		}
		sender, _, err := NewSenderConfigService(s.db).EnabledSender(app.UserID, models.SenderChannelEmail)
		if err != nil {
			return nil, err
		}
		if sender == nil {
			email = ""
		}
	}
	purchase := models.Purchase{
		AppID: app.AppID, Channel: models.PurchaseChannelStore, ItemType: row.ItemType, ItemCode: row.ItemCode,
		AmountMinor: row.AmountMinor, SoldByAgentID: link.AgentID, Status: models.PurchaseStatusCreated,
	}
	PreparePurchase(&purchase, now)
	if email != "" {
		if purchase.BuyerEmail, err = sealBuyerEmail(purchase.PurchaseID, email); err != nil {
			return nil, err
		}
	}
	if err := s.db.Create(&purchase).Error; err != nil {
		return nil, err
	}
	return &purchase, nil
}

func buyerEmailAAD(purchaseID string) []byte {
	return []byte("buyer_email:" + purchaseID)
}

func sealBuyerEmail(purchaseID, email string) (string, error) {
	return kit.SealBound([]byte(email), buyerEmailAAD(purchaseID))
}

func openBuyerEmail(purchaseID, sealed string) (string, error) {
	plain, err := kit.OpenBound(sealed, buyerEmailAAD(purchaseID))
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

// OrderExists reports whether an order page address names a store purchase.
func (s *StoreCheckoutService) OrderExists(purchaseID string) (bool, error) {
	_, err := s.storePurchase(purchaseID)
	if errors.Is(err, ErrPurchaseNotFound) {
		return false, nil
	}
	return err == nil, err
}

// storePurchase loads a store purchase; purchases of other entries do not exist here.
func (s *StoreCheckoutService) storePurchase(purchaseID string) (*models.Purchase, error) {
	var purchase models.Purchase
	err := s.db.Where("purchase_id = ? AND channel = ?", purchaseID, models.PurchaseChannelStore).Take(&purchase).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrPurchaseNotFound
	}
	if err != nil {
		return nil, err
	}
	return &purchase, nil
}

// Pay opens the order at the channel of the wallet the buyer picked. A wallet that cannot be used
// right now leaves the order as it was, so the buyer can pick the other one. Once a channel order
// is open, asking again with the same wallet gives the same entry back; another wallet means
// another order.
func (s *StoreCheckoutService) Pay(input StorePayInput, now time.Time) (*StorePayEntry, error) {
	if !slices.Contains(storeWallets, input.Wallet) || (input.Mode != StorePayModeScan && input.Mode != StorePayModeMobile) {
		return nil, fmt.Errorf("%w: wallet or mode", ErrStoreRequestInvalid)
	}
	purchase, err := s.storePurchase(input.PurchaseID)
	if err != nil {
		return nil, err
	}
	if purchase.Status != models.PurchaseStatusCreated {
		return nil, ErrPurchaseStateConflict
	}
	if purchase.PayStartedAt != nil {
		if entry := storedPayEntry(purchase); entry != nil && entry.Wallet == input.Wallet && entry.ExpiresAt.After(now) {
			return entry, nil
		}
		return nil, ErrPaymentStarted
	}
	var app models.App
	if err := s.db.Where("app_id = ?", purchase.AppID).Take(&app).Error; err != nil {
		return nil, err
	}
	link, err := s.purchaseLink(purchase)
	if err != nil {
		return nil, err
	}
	if link == nil || !storeOpen(&app, link) {
		return nil, ErrStoreClosed
	}

	paymentType, ticket, returnURL := payment.PaymentTypeNative, "", ""
	if input.Mode == StorePayModeMobile {
		paymentType = payment.PaymentTypeH5
		if ticket, err = newReturnTicket(); err != nil {
			return nil, err
		}
		returnURL = config.GetAppPublicBaseURL() + "/pay/back/" + ticket
	}
	started, err := NewPaymentFlowService(s.db).Start(StartPaymentInput{
		PurchaseID: purchase.PurchaseID, Wallet: input.Wallet, PaymentType: paymentType,
		Subject: storeOrderSubject(app.Name, purchase), ClientIP: input.ClientIP, ReturnURL: returnURL,
	}, now)
	if err != nil {
		return nil, err
	}
	entry := &StorePayEntry{Wallet: input.Wallet, Kind: StorePayEntryQR, Content: started.QRCode, ExpiresAt: started.ExpireAt}
	if started.PayURL != "" {
		entry.Kind, entry.Content = StorePayEntryURL, started.PayURL
	}
	encoded, err := json.Marshal(entry)
	if err != nil {
		return nil, err
	}
	updates := map[string]any{"pay_entry": string(encoded)}
	if ticket != "" {
		updates["return_ticket"] = returnTicketHash(ticket)
	}
	if err := s.db.Model(&models.Purchase{}).Where("purchase_id = ? AND status = ?", purchase.PurchaseID, models.PurchaseStatusCreated).
		Updates(updates).Error; err != nil {
		return nil, err
	}
	return entry, nil
}

func storedPayEntry(purchase *models.Purchase) *StorePayEntry {
	if purchase.PayEntry == nil || *purchase.PayEntry == "" {
		return nil
	}
	var entry StorePayEntry
	if json.Unmarshal([]byte(*purchase.PayEntry), &entry) != nil || entry.Content == "" {
		return nil
	}
	return &entry
}

// storeOrderSubject names an order the way the buyer's wallet shows it: the line and the item.
func storeOrderSubject(lineName string, purchase *models.Purchase) string {
	subject := strings.TrimSpace(lineName + " " + StoreItemWords(purchase.ItemType, purchase.ItemCode))
	runes := []rune(subject)
	if len(runes) > 40 {
		subject = string(runes[:40])
	}
	return subject
}

func newReturnTicket() (string, error) {
	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("failed to make a return ticket: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

func returnTicketHash(ticket string) string {
	sum := sha256.Sum256([]byte(ticket))
	return hex.EncodeToString(sum[:])
}

// ReturnedOrder finds the order a mobile payment came back for. The ticket counts only inside the
// payment window; buyers often come back after the money has already arrived, so a paid order still
// answers.
func (s *StoreCheckoutService) ReturnedOrder(ticket string, now time.Time) (string, error) {
	if ticket == "" || len(ticket) > 64 {
		return "", ErrReturnTicketInvalid
	}
	var purchase models.Purchase
	err := s.db.Select("purchase_id", "pay_started_at").
		Where("return_ticket = ? AND channel = ?", returnTicketHash(ticket), models.PurchaseChannelStore).Take(&purchase).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", ErrReturnTicketInvalid
	}
	if err != nil {
		return "", err
	}
	if purchase.PayStartedAt == nil || !purchase.PayStartedAt.Add(config.GetPayWindow()).After(now) {
		return "", ErrReturnTicketInvalid
	}
	return purchase.PurchaseID, nil
}

// purchaseLink is the store a purchase belongs to now: its agent's current link, or the owner's
// when the agent has none. Nil when the line has no owner link.
func (s *StoreCheckoutService) purchaseLink(purchase *models.Purchase) (*models.StoreLink, error) {
	keys := []string{}
	if purchase.SoldByAgentID != nil {
		keys = append(keys, models.StoreLinkActiveKey(purchase.AppID, purchase.SoldByAgentID))
	}
	keys = append(keys, models.StoreLinkActiveKey(purchase.AppID, nil))
	for _, key := range keys {
		var link models.StoreLink
		err := s.db.Where("active_key = ?", key).Take(&link).Error
		if err == nil {
			return &link, nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
	}
	return nil, nil
}

// Order reads what an order page shows.
func (s *StoreCheckoutService) Order(purchaseID string, now time.Time) (*StoreOrderView, error) {
	purchase, err := s.storePurchase(purchaseID)
	if err != nil {
		return nil, err
	}
	var app models.App
	if err := s.db.Where("app_id = ?", purchase.AppID).Take(&app).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrPurchaseNotFound
		}
		return nil, err
	}
	view := &StoreOrderView{
		LineName: app.Name, LineIcon: app.Icon, ItemType: purchase.ItemType, ItemCode: purchase.ItemCode,
		AmountMinor: purchase.AmountMinor, DisplayCode: purchase.DisplayCode, PurchasedAt: purchase.PurchasedAt,
		Status: purchase.Status,
	}
	link, err := s.purchaseLink(purchase)
	if err != nil {
		return nil, err
	}
	open := link != nil && storeOpen(&app, link)
	if open {
		view.StoreID = link.StoreID
	}

	switch purchase.Status {
	case models.PurchaseStatusCreated:
		window := config.GetPayWindow()
		deadline := purchase.PurchasedAt.Add(window)
		if purchase.PayStartedAt != nil {
			deadline = purchase.PayStartedAt.Add(window)
			if entry := storedPayEntry(purchase); entry != nil && entry.ExpiresAt.After(now) {
				view.Pay = entry
			} else {
				view.PayLapsed = true
			}
		} else if open {
			if view.Wallets, err = s.storeWalletsOf(&app); err != nil {
				return nil, err
			}
		}
		view.PayDeadline = &deadline
	case models.PurchaseStatusPaid:
		view.Stuck = purchase.Attempts > fulfillRetries
	case models.PurchaseStatusFulfilled:
		if view.Cards, err = s.orderCards(purchase, now); err != nil {
			return nil, err
		}
	}
	return view, nil
}

// orderCards lists the cards of a fulfilled order; only cards that can still be redeemed show
// their numbers.
func (s *StoreCheckoutService) orderCards(purchase *models.Purchase, now time.Time) ([]StoreOrderCard, error) {
	var cards []models.RedeemCode
	if err := s.db.Where("app_id = ? AND purchase_id = ?", purchase.AppID, purchase.PurchaseID).
		Order("created_at, redeem_code_id").Find(&cards).Error; err != nil {
		return nil, err
	}
	out := make([]StoreOrderCard, 0, len(cards))
	for i := range cards {
		card := StoreOrderCard{State: RedeemCodeState(&cards[i], now), ExpiresAt: cards[i].ExpiresAt}
		if card.State == RedeemCodeStateUnused {
			code, err := kit.DeriveCardCode(cards[i].RedeemCodeID)
			if err != nil {
				return nil, err
			}
			card.Code = code
		}
		out = append(out, card)
	}
	return out, nil
}

// Item words, the same the console's price list shows.
var (
	storeTimeTierWords = map[string]string{
		models.TimeTierCustom: "自定", models.TimeTierDays: "天卡", models.TimeTierWeek: "周卡", models.TimeTierMonth: "月卡",
		models.TimeTierSeason: "季卡", models.TimeTierYear: "年卡", models.TimeTierLife: "永久",
	}
	storeCoinTierWords = map[string]string{
		coinTierCustom: "自定", "King": "王者", "Star": "星耀", "Diam": "钻石", "Plat": "铂金", "Gold": "黄金", "Silv": "白银",
	}
)

// StoreItemWords names an item the way the console's price list does, such as "月卡 · 30 天" or
// "换机码 · 10 张"; an item code it cannot read is shown as it is.
func StoreItemWords(itemType, itemCode string) string {
	name, amount, hasAmount := strings.Cut(itemCode, ":")
	switch itemType {
	case models.ItemTypeTime:
		grant, err := ParseItemCode(itemCode)
		if err != nil {
			return itemCode
		}
		if grant.Permanent {
			return storeTimeTierWords[models.TimeTierLife]
		}
		return storeTimeTierWords[name] + " · " + storeMinutesWords(grant.Seconds/60)
	case models.ItemTypeCoin:
		if words, ok := storeCoinTierWords[name]; ok && hasAmount {
			return words + " · " + amount + " 点"
		}
	case models.ItemTypeRebind:
		if count, err := ParseRebindCount(itemCode); err == nil {
			return fmt.Sprintf("换机码 · %d 张", count)
		}
	case models.ItemTypeFreeze:
		if name == freezeItemPrefix && hasAmount {
			return "冻结 · " + amount + " 天"
		}
	case models.ItemTypeFeatCode:
		if name == featItemPrefix && hasAmount {
			return "功能买断 · " + amount
		}
	}
	return itemCode
}

func storeMinutesWords(minutes int64) string {
	switch {
	case minutes > 0 && minutes%1440 == 0:
		return fmt.Sprintf("%d 天", minutes/1440)
	case minutes > 0 && minutes%60 == 0:
		return fmt.Sprintf("%d 小时", minutes/60)
	}
	return fmt.Sprintf("%d 分钟", minutes)
}
