package services

import (
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// wholesaleCardsMax caps the cards one wholesale order mints; one minting and one fetch of the
// numbers stay well under a second.
const wholesaleCardsMax = maxMintCount

var (
	// ErrWholesaleBuyerInvalid is returned for a buyer that is not an active wholesaler of the owner
	// with a wholesale discount.
	ErrWholesaleBuyerInvalid = errors.New("wholesale buyer is no active wholesaler with a discount")
	// ErrWholesaleLineNotAuthorized is returned for a line not authorized to the wholesaler: he could
	// not see the cards nor fetch their numbers there.
	ErrWholesaleLineNotAuthorized = errors.New("line not authorized to the wholesaler")
	// ErrWholesaleItemInvalid is returned for a row that is not sold wholesale or mints no cards.
	ErrWholesaleItemInvalid = errors.New("item is not sold wholesale")
	// ErrWholesalePacksInvalid is returned for a pack count below one.
	ErrWholesalePacksInvalid = errors.New("wholesale pack count invalid")
	// ErrWholesaleBelowMinimum is returned for an order minting fewer cards than the buyer's minimum.
	ErrWholesaleBelowMinimum = errors.New("wholesale order below the minimum")
	// ErrWholesaleAboveMaximum is returned for an order minting more cards than one order may.
	ErrWholesaleAboveMaximum = errors.New("wholesale order above the card cap")
	// ErrWholesaleBuyerGone is returned when booking the payment of an order whose buyer was deleted
	// since: nobody could fetch the cards, so the order can only be voided.
	ErrWholesaleBuyerGone = errors.New("wholesale buyer was deleted")
	// ErrWholesaleNotFulfilled is returned for card numbers of an order not paid yet.
	ErrWholesaleNotFulfilled = errors.New("wholesale order has no cards yet")
)

// wholesaleItemTypes are the kinds that mint cards a buyer redeems in the app.
var wholesaleItemTypes = []string{
	models.ItemTypeTime, models.ItemTypeCoin, models.ItemTypeFreeze, models.ItemTypeFeatCode, models.ItemTypeRebind,
}

// wholesaleStatusGroups are the wholesale page's status filter: an order is booked and minted in
// one step, and it is never refunded.
var wholesaleStatusGroups = map[string]string{
	"created":   models.PurchaseStatusCreated,
	"fulfilled": models.PurchaseStatusFulfilled,
	"closed":    models.PurchaseStatusClosed,
}

// WholesalePackCards is how many cards one pack of an item mints: a rebind row's count, one for
// every other kind.
func WholesalePackCards(itemType, itemCode string) (int64, error) {
	if itemType == models.ItemTypeRebind {
		return ParseRebindCount(itemCode)
	}
	return 1, nil
}

// WholesaleUnitMinor is one pack's wholesale price: the row's price times the discount, rounded to
// the fen.
func WholesaleUnitMinor(listMinor, discountBps int64) int64 {
	return (listMinor*discountBps + 5000) / 10000
}

// WholesaleBuyer is a wholesaler an order can be opened for, with his terms and lines.
type WholesaleBuyer struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	DiscountBps int64           `json:"discount_bps"`
	MinQty      *int64          `json:"min_qty"`
	Lines       []AgentLinkLine `json:"lines"`
}

// WholesaleItem is a row a wholesaler can buy: what one pack holds, the list price and his price.
type WholesaleItem struct {
	ItemType    string `json:"item_type"`
	ItemCode    string `json:"item_code"`
	Edition     string `json:"edition,omitempty"`
	EditionName string `json:"edition_name,omitempty"`
	PackCards   int64  `json:"pack_cards"`
	ListMinor   int64  `json:"list_minor"`
	UnitMinor   int64  `json:"unit_minor"`
}

// WholesalePriceList is a wholesaler's terms and what he can buy on one line.
type WholesalePriceList struct {
	DiscountBps *int64          `json:"discount_bps"`
	MinQty      *int64          `json:"min_qty"`
	Items       []WholesaleItem `json:"items"`
}

// WholesaleOrder is a wholesale order with its packs, its cards and where they stand.
type WholesaleOrder struct {
	OrderView
	Packs     int64           `json:"packs"`
	PackCards int64           `json:"pack_cards"`
	Cards     int64           `json:"cards"`
	Counts    CardBatchCounts `json:"counts"`
	ExpiresAt *time.Time      `json:"expires_at"`
}

// WholesaleFetch is one time an agent fetched the numbers of a wholesale order.
type WholesaleFetch struct {
	ID         string    `json:"id"`
	AgentID    string    `json:"agent_id"`
	AgentName  string    `json:"agent_name"`
	PurchaseID string    `json:"purchase_id"`
	OrderCode  string    `json:"order_code"`
	AppID      string    `json:"app_id"`
	AppName    string    `json:"app_name"`
	ItemWords  string    `json:"item_words"`
	Count      int       `json:"count"`
	IP         string    `json:"ip"`
	CreatedAt  time.Time `json:"created_at"`
}

// WholesaleCreateInput is one wholesale order: the wholesaler, the line, the row and how many packs.
type WholesaleCreateInput struct {
	OwnerID  string
	AgentID  string
	AppID    string
	ItemType string
	ItemCode string
	Edition  string
	Packs    int64
	Note     string
}

// WholesaleFilter narrows the wholesale page: a status, a line and a search over the order number,
// the offline reference and the wholesaler's name.
type WholesaleFilter struct {
	Status, AppID, Query string
	Page, PageSize       int
}

// WholesaleService runs wholesale (FD 三十二): the owner opens orders for his wholesalers, the
// payment is booked offline through the order page's step, and the wholesaler fetches the numbers
// of the cards he can still sell.
type WholesaleService struct {
	db *gorm.DB
}

// NewWholesaleService creates the service. A DB may be injected for tests.
func NewWholesaleService(db ...*gorm.DB) *WholesaleService {
	return &WholesaleService{db: selectServiceDB(db...)}
}

// wholesalers reads the owner's agents that can buy wholesale now, with their terms: active
// wholesalers with a discount, or the one asked for when he is one.
func (s *WholesaleService) wholesalers(ownerID, agentID string) ([]models.Agent, map[string]models.AgentTerms, error) {
	query := s.db.Where("user_id = ? AND kind = ? AND status = ?", ownerID, models.AgentKindWholesaler, models.AgentStatusActive)
	if agentID != "" {
		query = query.Where("agent_id = ?", agentID)
	}
	var agents []models.Agent
	if err := query.Order("created_at DESC, agent_id").Find(&agents).Error; err != nil {
		return nil, nil, err
	}
	ids := make([]string, len(agents))
	for i, agent := range agents {
		ids[i] = agent.AgentID
	}
	terms := map[string]models.AgentTerms{}
	if len(ids) > 0 {
		var rows []models.AgentTerms
		if err := s.db.Where("agent_id IN ? AND wholesale_discount_bps IS NOT NULL", ids).Find(&rows).Error; err != nil {
			return nil, nil, err
		}
		for _, row := range rows {
			terms[row.AgentID] = row
		}
	}
	agents = slices.DeleteFunc(agents, func(agent models.Agent) bool {
		_, ok := terms[agent.AgentID]
		return !ok
	})
	return agents, terms, nil
}

// buyerLines lists the owner's lines authorized to an agent, by name.
func (s *WholesaleService) buyerLines(ownerID string, agent *models.Agent) ([]AgentLinkLine, error) {
	lines := []AgentLinkLine{}
	if len(agent.AuthorizedApps) == 0 {
		return lines, nil
	}
	var apps []models.App
	if err := s.db.Select("app_id", "name").Where("user_id = ? AND app_id IN ?", ownerID, []string(agent.AuthorizedApps)).
		Order("name, app_id").Find(&apps).Error; err != nil {
		return nil, err
	}
	for _, app := range apps {
		lines = append(lines, AgentLinkLine{AppID: app.AppID, Name: app.Name})
	}
	return lines, nil
}

// Buyers lists the owner's wholesalers an order can be opened for.
func (s *WholesaleService) Buyers(ownerID string) ([]WholesaleBuyer, error) {
	agents, terms, err := s.wholesalers(ownerID, "")
	if err != nil {
		return nil, err
	}
	buyers := make([]WholesaleBuyer, 0, len(agents))
	for i := range agents {
		agent := &agents[i]
		lines, err := s.buyerLines(ownerID, agent)
		if err != nil {
			return nil, err
		}
		row := terms[agent.AgentID]
		buyers = append(buyers, WholesaleBuyer{
			ID: agent.AgentID, Name: agent.Name, DiscountBps: *row.WholesaleDiscountBps, MinQty: row.WholesaleMinQty, Lines: lines,
		})
	}
	return buyers, nil
}

// buyer checks that an agent can buy wholesale on a line of the owner.
func (s *WholesaleService) buyer(ownerID, agentID, appID string) (*models.Agent, *models.AgentTerms, *models.App, error) {
	agents, terms, err := s.wholesalers(ownerID, agentID)
	if err != nil {
		return nil, nil, nil, err
	}
	if agentID == "" || len(agents) != 1 {
		return nil, nil, nil, ErrWholesaleBuyerInvalid
	}
	agent := agents[0]
	row := terms[agent.AgentID]
	app, err := NewOrderService(s.db).ownedApp(ownerID, appID)
	if err != nil {
		return nil, nil, nil, err
	}
	if !slices.Contains(agent.AuthorizedApps, app.AppID) {
		return nil, nil, nil, ErrWholesaleLineNotAuthorized
	}
	return &agent, &row, app, nil
}

// wholesaleItems lists the rows of a line sold wholesale that mint cards, priced at a discount.
func wholesaleItems(db *gorm.DB, app *models.App, discountBps int64) ([]WholesaleItem, error) {
	rows, err := saleItems(db, app, models.PurchaseChannelWholesale)
	if err != nil {
		return nil, err
	}
	items := []WholesaleItem{}
	for _, row := range rows {
		if !slices.Contains(wholesaleItemTypes, row.ItemType) {
			continue
		}
		packCards, err := WholesalePackCards(row.ItemType, row.ItemCode)
		if err != nil {
			continue
		}
		items = append(items, WholesaleItem{
			ItemType: row.ItemType, ItemCode: row.ItemCode, Edition: row.Edition, EditionName: row.EditionName,
			PackCards: packCards, ListMinor: row.AmountMinor, UnitMinor: WholesaleUnitMinor(row.AmountMinor, discountBps),
		})
	}
	return items, nil
}

// Items lists what an order for the wholesaler can sell on the line.
func (s *WholesaleService) Items(ownerID, agentID, appID string) ([]WholesaleItem, error) {
	_, terms, app, err := s.buyer(ownerID, agentID, appID)
	if err != nil {
		return nil, err
	}
	return wholesaleItems(s.db, app, *terms.WholesaleDiscountBps)
}

// Create opens a wholesale order at today's price and the buyer's discount, both fixed on the
// order, and leaves it waiting for the money (decisions WholesalePack, WholesaleGaps).
func (s *WholesaleService) Create(input WholesaleCreateInput, now time.Time) (*models.Purchase, error) {
	agent, terms, app, err := s.buyer(input.OwnerID, input.AgentID, input.AppID)
	if err != nil {
		return nil, err
	}
	note := strings.TrimSpace(input.Note)
	if utf8.RuneCountInString(note) > orderNoteMaxRunes {
		return nil, ErrOrderNoteInvalid
	}
	if !slices.Contains(wholesaleItemTypes, input.ItemType) {
		return nil, ErrWholesaleItemInvalid
	}
	row, err := saleRow(s.db, app, models.PurchaseChannelWholesale, input.ItemType, input.ItemCode, input.Edition)
	if errors.Is(err, ErrStoreItemUnavailable) {
		return nil, ErrWholesaleItemInvalid
	}
	if err != nil {
		return nil, err
	}
	packCards, err := WholesalePackCards(row.ItemType, row.ItemCode)
	if err != nil {
		return nil, ErrWholesaleItemInvalid
	}
	if input.Packs < 1 || input.Packs > wholesaleCardsMax {
		return nil, ErrWholesalePacksInvalid
	}
	cards := input.Packs * packCards
	if cards > wholesaleCardsMax {
		return nil, ErrWholesaleAboveMaximum
	}
	if terms.WholesaleMinQty != nil && cards < *terms.WholesaleMinQty {
		return nil, ErrWholesaleBelowMinimum
	}
	agentID, packs := agent.AgentID, input.Packs
	purchase := models.Purchase{
		AppID: app.AppID, Channel: models.PurchaseChannelWholesale, ItemType: row.ItemType, ItemCode: row.ItemCode,
		AmountMinor: WholesaleUnitMinor(row.AmountMinor, *terms.WholesaleDiscountBps) * packs, Quantity: packs,
		Status: models.PurchaseStatusCreated, BuyerAgentID: &agentID, CreatedBy: input.OwnerID, Note: note,
	}
	if row.EditionID != "" {
		purchase.EditionID = &row.EditionID
	}
	PreparePurchase(&purchase, now)
	remind := purchase.PurchasedAt.Add(consoleUnpaidAfter)
	purchase.NextAttemptAt = &remind
	if err := s.db.Create(&purchase).Error; err != nil {
		return nil, err
	}
	return &purchase, nil
}

// mintWholesaleInTx mints a paid wholesale order's cards, paid cards on the paid deadline counted
// from now (decisions WholesalePack, WholesaleRedeemTTL).
func mintWholesaleInTx(tx *gorm.DB, purchase *models.Purchase, now time.Time) error {
	if purchase.BuyerAgentID == nil || *purchase.BuyerAgentID == "" {
		return ErrWholesaleBuyerGone
	}
	var buyers int64
	if err := tx.Model(&models.Agent{}).Where("agent_id = ?", *purchase.BuyerAgentID).Count(&buyers).Error; err != nil {
		return err
	}
	if buyers == 0 {
		return ErrWholesaleBuyerGone
	}
	packCards, err := WholesalePackCards(purchase.ItemType, purchase.ItemCode)
	if err != nil {
		return err
	}
	packs := max(purchase.Quantity, 1)
	_, err = mintRedeemCodesInTx(tx, MintInput{
		AppID: purchase.AppID, PurchaseID: purchase.PurchaseID, Kind: models.RedeemCodeKindPaid, Count: int(packs * packCards),
		ExpiresAt: RedeemDeadline(models.RedeemCodeKindPaid, now), Now: now,
	})
	return err
}

// List returns one page of the owner's wholesale orders across lines, newest first.
func (s *WholesaleService) List(ownerID string, filter WholesaleFilter, now time.Time) ([]WholesaleOrder, int64, error) {
	query := s.db.Model(&models.Purchase{}).Where("app_id IN (?) AND channel = ?", ownerLines(s.db, ownerID), models.PurchaseChannelWholesale)
	if filter.Status != "" {
		status, ok := wholesaleStatusGroups[filter.Status]
		if !ok {
			return nil, 0, ErrOrderFilterInvalid
		}
		query = query.Where("status = ?", status)
	}
	if filter.AppID != "" {
		query = query.Where("app_id = ?", filter.AppID)
	}
	if keyword := kit.SanitizeSearchKeyword(strings.TrimSpace(filter.Query)); keyword != "" {
		like := "%" + keyword + "%"
		agents := s.db.Unscoped().Model(&models.Agent{}).Select("agent_id").Where("user_id = ? AND name LIKE ?", ownerID, like)
		query = query.Where("(display_code LIKE ? OR platform_txn_id LIKE ? OR buyer_agent_id IN (?))", like, like, agents)
	}
	return s.page(query, filter.Page, filter.PageSize, now)
}

// View returns one of the owner's wholesale orders.
func (s *WholesaleService) View(ownerID, purchaseID string, now time.Time) (*WholesaleOrder, error) {
	var purchase models.Purchase
	err := s.db.Where("purchase_id = ? AND app_id IN (?) AND channel = ?", purchaseID, ownerLines(s.db, ownerID), models.PurchaseChannelWholesale).
		Take(&purchase).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrPurchaseNotFound
	}
	if err != nil {
		return nil, err
	}
	orders, err := s.orders([]models.Purchase{purchase}, now)
	if err != nil {
		return nil, err
	}
	return &orders[0], nil
}

// AgentOrders returns one page of an agent's own wholesale orders on the lines given.
func (s *WholesaleService) AgentOrders(agentID string, appIDs []string, page, size int, now time.Time) ([]WholesaleOrder, int64, error) {
	query := s.db.Model(&models.Purchase{}).
		Where("app_id IN ? AND channel = ? AND buyer_agent_id = ?", appIDs, models.PurchaseChannelWholesale, agentID)
	return s.page(query, page, size, now)
}

func (s *WholesaleService) page(query *gorm.DB, page, size int, now time.Time) ([]WholesaleOrder, int64, error) {
	var total int64
	if err := query.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if size <= 0 {
		size = orderPageSizeDefault
	}
	size = min(size, orderPageSizeMax)
	page = max(page, 1)
	var purchases []models.Purchase
	if err := query.Order("purchased_at DESC, purchase_id DESC").Limit(size).Offset((page - 1) * size).Find(&purchases).Error; err != nil {
		return nil, 0, err
	}
	orders, err := s.orders(purchases, now)
	return orders, total, err
}

// orders adds the packs, the cards and their states to the order views.
func (s *WholesaleService) orders(purchases []models.Purchase, now time.Time) ([]WholesaleOrder, error) {
	views, err := NewOrderService(s.db).views(purchases, now)
	if err != nil {
		return nil, err
	}
	batches, err := NewCardBatchAdminService(s.db).buildBatches(purchases, now)
	if err != nil {
		return nil, err
	}
	orders := make([]WholesaleOrder, 0, len(purchases))
	for i := range purchases {
		purchase := &purchases[i]
		packs := max(purchase.Quantity, 1)
		packCards, err := WholesalePackCards(purchase.ItemType, purchase.ItemCode)
		if err != nil {
			packCards = 1
		}
		order := WholesaleOrder{OrderView: views[i], Packs: packs, PackCards: packCards, Cards: packs * packCards, Counts: batches[i].Counts}
		order.ExpiresAt = batches[i].ExpiresAt
		orders = append(orders, order)
	}
	return orders, nil
}

// FetchCodes gives an agent the numbers of the cards of his paid wholesale order that can still be
// redeemed, and records the fetch when there was anything to give (decisions AgentCardFetch,
// WholesaleGaps).
func (s *WholesaleService) FetchCodes(agent *models.Agent, appIDs []string, purchaseID, ip string, now time.Time) ([]string, error) {
	var purchase models.Purchase
	err := s.db.Where("purchase_id = ? AND app_id IN ? AND channel = ? AND buyer_agent_id = ?",
		purchaseID, appIDs, models.PurchaseChannelWholesale, agent.AgentID).Take(&purchase).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrPurchaseNotFound
	}
	if err != nil {
		return nil, err
	}
	if purchase.Status != models.PurchaseStatusFulfilled {
		return nil, ErrWholesaleNotFulfilled
	}
	live, err := NewRedeemCodeService(nil, s.db).LiveCodesByPurchase(purchase.AppID, []string{purchase.PurchaseID}, now)
	if err != nil {
		return nil, err
	}
	codes := live[purchase.PurchaseID]
	if len(codes) == 0 {
		return []string{}, nil
	}
	words, err := PurchaseItemWords(s.db, &purchase)
	if err != nil {
		return nil, err
	}
	var app models.App
	if err := s.db.Unscoped().Select("user_id").Where("app_id = ?", purchase.AppID).Take(&app).Error; err != nil {
		return nil, err
	}
	record := models.CardFetchRecord{
		FetchID: uuid.NewString(), CreatedAt: now, UserID: app.UserID, AppID: purchase.AppID, AgentID: agent.AgentID,
		AgentName: agent.Name, SupplyOrderNo: purchase.DisplayCode, PurchaseID: purchase.PurchaseID, ProductName: words,
		CardCount: len(codes), IP: ip,
	}
	if err := s.db.Create(&record).Error; err != nil {
		return nil, err
	}
	return codes, nil
}

// AgentPrices lists an agent's wholesale terms and what he can buy on one of his lines; a promoter
// or a wholesaler without a discount sees no rows.
func (s *WholesaleService) AgentPrices(agent *models.Agent, appID string) (*WholesalePriceList, error) {
	list := &WholesalePriceList{Items: []WholesaleItem{}}
	if agent.Kind != models.AgentKindWholesaler {
		return list, nil
	}
	var terms models.AgentTerms
	err := s.db.Where("agent_id = ?", agent.AgentID).Take(&terms).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return list, nil
	}
	if err != nil {
		return nil, err
	}
	list.DiscountBps, list.MinQty = terms.WholesaleDiscountBps, terms.WholesaleMinQty
	if terms.WholesaleDiscountBps == nil {
		return list, nil
	}
	var app models.App
	if err := s.db.Where("app_id = ?", appID).Take(&app).Error; err != nil {
		return nil, err
	}
	items, err := wholesaleItems(s.db, &app, *terms.WholesaleDiscountBps)
	if err != nil {
		return nil, err
	}
	list.Items = items
	return list, nil
}

// Fetches returns one page of the times the owner's agents fetched card numbers, newest first.
func (s *WholesaleService) Fetches(ownerID string, filter WholesaleFilter) ([]WholesaleFetch, int64, error) {
	query := s.db.Model(&models.CardFetchRecord{}).Where("user_id = ?", ownerID)
	if filter.AppID != "" {
		query = query.Where("app_id = ?", filter.AppID)
	}
	if keyword := kit.SanitizeSearchKeyword(strings.TrimSpace(filter.Query)); keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where("(agent_name LIKE ? OR supply_order_no LIKE ?)", like, like)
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
	var records []models.CardFetchRecord
	if err := query.Order("created_at DESC, fetch_id DESC").Limit(size).Offset((page - 1) * size).Find(&records).Error; err != nil {
		return nil, 0, err
	}
	appIDs := []string{}
	for _, record := range records {
		appIDs = append(appIDs, record.AppID)
	}
	names := map[string]string{}
	if len(appIDs) > 0 {
		var apps []models.App
		if err := s.db.Unscoped().Select("app_id", "name").Where("app_id IN ?", appIDs).Find(&apps).Error; err != nil {
			return nil, 0, err
		}
		for _, app := range apps {
			names[app.AppID] = app.Name
		}
	}
	fetches := make([]WholesaleFetch, 0, len(records))
	for _, record := range records {
		fetches = append(fetches, WholesaleFetch{
			ID: record.FetchID, AgentID: record.AgentID, AgentName: record.AgentName, PurchaseID: record.PurchaseID,
			OrderCode: record.SupplyOrderNo, AppID: record.AppID, AppName: names[record.AppID], ItemWords: record.ProductName,
			Count: record.CardCount, IP: record.IP, CreatedAt: record.CreatedAt,
		})
	}
	return fetches, total, nil
}
