package services

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/internal/biztime"
	"hexlm/internal/kit"

	"gorm.io/gorm"
)

const (
	ledgerPageSizeDefault = 15
	ledgerPageSizeMax     = 100
	// ledgerRangeMaxDays caps a chosen range; ledgerRowsMax caps an export and how deep the list
	// pages.
	ledgerRangeMaxDays = 366
	ledgerRowsMax      = 10000
	ledgerDateLayout   = "2006-01-02"
)

// Kinds of ledger rows: money in, money back, and commissions paid out to agents.
const (
	LedgerKindReceipt    = "receipt"
	LedgerKindRefund     = "refund"
	LedgerKindCommission = "commission"
)

// LedgerMerchantOffline filters the rows of orders paid offline, which no merchant config took.
const LedgerMerchantOffline = "offline"

// byteOrderMark starts an export so spreadsheets read it as UTF-8.
var byteOrderMark = string(rune(0xFEFF))

var (
	// ErrLedgerFilterInvalid is returned for a kind, entry or merchant the ledger does not know.
	ErrLedgerFilterInvalid = errors.New("ledger filter invalid")
	// ErrLedgerRangeInvalid is returned for dates that do not read, run backwards or span more than
	// 366 days.
	ErrLedgerRangeInvalid = errors.New("ledger range invalid")
	// ErrLedgerTooLarge is returned for an export, or a page, past ten thousand rows.
	ErrLedgerTooLarge = errors.New("ledger rows over the cap")
)

// LedgerFilter narrows the ledger: a range of business days, both ends included (the current
// month when empty), a kind, an entry by its card-page source name, a merchant config or offline,
// one line and a search over the order, merchant order, transaction and refund numbers.
type LedgerFilter struct {
	From, To                             string
	Kind, Source, Merchant, AppID, Query string
	Page, PageSize                       int
}

// LedgerEntry is one sum of money: a receipt in, or a refund or a commission payout out with a
// negative amount. A payout row has no order: it names the agent paid, the reference of the
// transfer and how many commissions it settled.
type LedgerEntry struct {
	Kind          string    `json:"kind"`
	At            time.Time `json:"at"`
	AmountMinor   int64     `json:"amount_minor"`
	Currency      string    `json:"currency"`
	PurchaseID    string    `json:"purchase_id"`
	OrderCode     string    `json:"order_code"`
	AppID         string    `json:"app_id"`
	AppName       string    `json:"app_name"`
	Source        string    `json:"source"`
	ItemWords     string    `json:"item_words"`
	PayChannel    string    `json:"pay_channel"`
	Wallet        string    `json:"wallet"`
	MerchantName  string    `json:"merchant_name"`
	Offline       bool      `json:"offline"`
	OutTradeNo    string    `json:"out_trade_no"`
	PlatformTxnID string    `json:"platform_txn_id"`
	AskID         string    `json:"ask_id"`
	OutRefundNo   string    `json:"out_refund_no"`
	RefundReason  string    `json:"refund_reason"`
	AgentID       string    `json:"agent_id"`
	AgentName     string    `json:"agent_name"`
	PayoutRef     string    `json:"payout_ref"`
	PayoutCount   int64     `json:"payout_count"`
}

// LedgerSummary totals a range: receipts, refunds and commission payouts by count and amount, and
// what is left. Refunds and payouts are summed as positive amounts.
type LedgerSummary struct {
	ReceiptCount    int64 `json:"receipt_count"`
	ReceiptMinor    int64 `json:"receipt_minor"`
	RefundCount     int64 `json:"refund_count"`
	RefundMinor     int64 `json:"refund_minor"`
	CommissionCount int64 `json:"commission_count"`
	CommissionMinor int64 `json:"commission_minor"`
	NetMinor        int64 `json:"net_minor"`
}

// LedgerPage is one page of the ledger with the total rows and the range's summary.
type LedgerPage struct {
	Items   []LedgerEntry `json:"items"`
	Total   int64         `json:"total"`
	Summary LedgerSummary `json:"summary"`
	From    string        `json:"from"`
	To      string        `json:"to"`
}

// LedgerExport is the ledger of a filter written out as CSV, with how many rows it holds and the
// range of days it covers.
type LedgerExport struct {
	Data     []byte
	Rows     int
	From, To string
}

// LedgerMerchant is a merchant config the ledger filters by.
type LedgerMerchant struct {
	MerchantConfigID string `json:"merchant_config_id"`
	Name             string `json:"name"`
	PayChannel       string `json:"pay_channel"`
	Wallet           string `json:"wallet"`
}

// SalesLedgerService reads the sales ledger (FD 三十): one row for each sum of money, a receipt
// on the day the money arrived and a refund on the day it went back.
type SalesLedgerService struct {
	db *gorm.DB
}

// NewSalesLedgerService creates the service. A DB may be injected for tests.
func NewSalesLedgerService(db ...*gorm.DB) *SalesLedgerService {
	return &SalesLedgerService{db: selectServiceDB(db...)}
}

// ledgerRange is a filter's range of business days as instants, the end exclusive.
type ledgerRange struct {
	from, to   string
	start, end time.Time
}

func readLedgerRange(from, to string, now time.Time) (ledgerRange, error) {
	location := biztime.GetBizLocation()
	if from == "" && to == "" {
		local := now.In(location)
		start := time.Date(local.Year(), local.Month(), 1, 0, 0, 0, 0, location)
		end := start.AddDate(0, 1, 0)
		return ledgerRange{from: start.Format(ledgerDateLayout), to: end.AddDate(0, 0, -1).Format(ledgerDateLayout), start: start, end: end}, nil
	}
	start, err := time.ParseInLocation(ledgerDateLayout, from, location)
	if err != nil {
		return ledgerRange{}, ErrLedgerRangeInvalid
	}
	last, err := time.ParseInLocation(ledgerDateLayout, to, location)
	if err != nil || last.Before(start) {
		return ledgerRange{}, ErrLedgerRangeInvalid
	}
	end := last.AddDate(0, 0, 1)
	if end.After(start.AddDate(0, 0, ledgerRangeMaxDays)) {
		return ledgerRange{}, ErrLedgerRangeInvalid
	}
	return ledgerRange{from: from, to: to, start: start, end: end}, nil
}

// ledgerQuery builds the sources the ledger reads: paid orders, the refunds of them and the
// commission payouts. An agent's ledger reads only the orders recorded for him on his lines; his
// revenue break adds the wholesale orders he bought himself.
type ledgerQuery struct {
	db        *gorm.DB
	ownerID   string
	agentID   string
	appIDs    []string
	wholesale bool
	filter    LedgerFilter
	span      ledgerRange
	sqlite    bool
}

// atColumn is the instant a kind of row is booked on.
func ledgerAtColumn(kind string) string {
	switch kind {
	case LedgerKindRefund:
		return "r.resolved_at"
	case LedgerKindCommission:
		return "settled_at"
	}
	return "p.paid_at"
}

// payouts says whether payout rows are listed: a payout belongs to no line, entry or merchant, and
// an agent's own ledger has none.
func (q *ledgerQuery) payouts() bool {
	return q.agentID == "" && q.filter.AppID == "" && q.filter.Source == "" && q.filter.Merchant == ""
}

// orderAt sorts by an instant; SQLite keeps instants as text with their own offsets, so it compares
// them as Julian days.
func (q *ledgerQuery) orderAt(column string) string {
	if q.sqlite {
		return "julianday(" + column + ")"
	}
	return column
}

func (q *ledgerQuery) inRange(query *gorm.DB, column string) *gorm.DB {
	if q.sqlite {
		return query.Where("julianday("+column+") >= julianday(?) AND julianday("+column+") < julianday(?)",
			q.span.start.UTC().Format(time.RFC3339Nano), q.span.end.UTC().Format(time.RFC3339Nano))
	}
	return query.Where(column+" >= ? AND "+column+" < ?", q.span.start.UTC(), q.span.end.UTC())
}

// source reads one kind of row with every filter but the kind; withSearch adds the search, which
// the summary leaves out.
func (q *ledgerQuery) source(kind string, withSearch bool) *gorm.DB {
	if kind == LedgerKindCommission {
		query := q.inRange(payoutGroups(q.db).Where("agent_id IN (?)", ownedAgents(q.db, q.ownerID)), ledgerAtColumn(kind))
		if keyword := kit.SanitizeSearchKeyword(strings.TrimSpace(q.filter.Query)); withSearch && keyword != "" {
			query = query.Where("payout_ref LIKE ?", "%"+keyword+"%")
		}
		return query
	}
	var query *gorm.DB
	if kind == LedgerKindRefund {
		query = q.db.Table("refund_asks AS r").Joins("JOIN purchases AS p ON p.purchase_id = r.purchase_id").
			Where("r.status = ?", models.RefundAskRefunded)
	} else {
		query = q.db.Table("purchases AS p")
	}
	if q.agentID != "" && q.wholesale {
		query = query.Where("p.app_id IN ? AND ((p.sold_by_agent_id = ? AND p.channel IN ?) OR (p.buyer_agent_id = ? AND p.channel = ?)) AND p.paid_at IS NOT NULL AND p.amount_minor > 0",
			q.appIDs, q.agentID, commissionChannels, q.agentID, models.PurchaseChannelWholesale)
	} else if q.agentID != "" {
		query = query.Where("p.app_id IN ? AND p.sold_by_agent_id = ? AND p.channel IN ? AND p.paid_at IS NOT NULL AND p.amount_minor > 0",
			q.appIDs, q.agentID, commissionChannels)
	} else {
		query = query.Where("p.app_id IN (?) AND p.channel IN ? AND p.paid_at IS NOT NULL AND p.amount_minor > 0",
			ownerLines(q.db, q.ownerID), orderChannels)
	}
	query = q.inRange(query, ledgerAtColumn(kind))
	if q.filter.AppID != "" {
		query = query.Where("p.app_id = ?", q.filter.AppID)
	}
	if q.filter.Source != "" {
		query = query.Where("p.channel = ?", cardBatchChannels[q.filter.Source])
	}
	switch q.filter.Merchant {
	case "":
	case LedgerMerchantOffline:
		query = query.Where("p.merchant_config_id IS NULL")
	default:
		query = query.Where("p.merchant_config_id = ?", q.filter.Merchant)
	}
	if withSearch {
		if keyword := kit.SanitizeSearchKeyword(strings.TrimSpace(q.filter.Query)); keyword != "" {
			like := "%" + keyword + "%"
			if kind == LedgerKindRefund {
				query = query.Where("(p.display_code LIKE ? OR p.out_trade_no LIKE ? OR p.platform_txn_id LIKE ? OR r.out_refund_no LIKE ?)", like, like, like, like)
			} else {
				query = query.Where("(p.display_code LIKE ? OR p.out_trade_no LIKE ? OR p.platform_txn_id LIKE ?)", like, like, like)
			}
		}
	}
	return query
}

// kinds lists the kinds of row the filter asks for.
func (q *ledgerQuery) kinds() []string {
	kinds := []string{LedgerKindReceipt, LedgerKindRefund}
	if q.payouts() {
		kinds = append(kinds, LedgerKindCommission)
	}
	if q.filter.Kind == "" {
		return kinds
	}
	if slices.Contains(kinds, q.filter.Kind) {
		return []string{q.filter.Kind}
	}
	return nil
}

func (s *SalesLedgerService) query(ownerID string, filter LedgerFilter, now time.Time) (*ledgerQuery, error) {
	if !slices.Contains([]string{"", LedgerKindReceipt, LedgerKindRefund, LedgerKindCommission}, filter.Kind) {
		return nil, ErrLedgerFilterInvalid
	}
	if filter.Source != "" {
		channel, ok := cardBatchChannels[filter.Source]
		if !ok || !slices.Contains(orderChannels, channel) {
			return nil, ErrLedgerFilterInvalid
		}
	}
	if filter.Merchant != "" && filter.Merchant != LedgerMerchantOffline {
		var count int64
		if err := s.db.Model(&models.MerchantConfig{}).Where("merchant_config_id = ? AND user_id = ?", filter.Merchant, ownerID).Count(&count).Error; err != nil {
			return nil, err
		}
		if count == 0 {
			return nil, ErrLedgerFilterInvalid
		}
	}
	span, err := readLedgerRange(filter.From, filter.To, now)
	if err != nil {
		return nil, err
	}
	return &ledgerQuery{db: s.db, ownerID: ownerID, filter: filter, span: span, sqlite: s.db.Name() == "sqlite"}, nil
}

// ledgerKey is a row before its details are read; a payout row carries its own.
type ledgerKey struct {
	Kind       string
	PurchaseID string
	AskID      string
	At         time.Time
	Payout     PayoutRecord
}

// keys reads the newest rows of the filter, enough of each kind to fill the first limit rows of
// all together.
func (q *ledgerQuery) keys(limit int) ([]ledgerKey, error) {
	keys := []ledgerKey{}
	for _, kind := range q.kinds() {
		column := ledgerAtColumn(kind)
		if kind == LedgerKindCommission {
			var payouts []PayoutRecord
			if err := q.source(kind, true).Order(q.orderAt(column) + " DESC, payout_ref DESC").Limit(limit).Scan(&payouts).Error; err != nil {
				return nil, err
			}
			for _, payout := range payouts {
				keys = append(keys, ledgerKey{Kind: kind, At: payout.SettledAt, Payout: payout})
			}
			continue
		}
		selectAsk := "'' AS ask_id"
		if kind == LedgerKindRefund {
			selectAsk = "r.ask_id AS ask_id"
		}
		var rows []struct {
			PurchaseID string
			AskID      string
			At         time.Time
		}
		if err := q.source(kind, true).Select("p.purchase_id AS purchase_id, " + selectAsk + ", " + column + " AS at").
			Order(q.orderAt(column) + " DESC, p.purchase_id DESC").Limit(limit).Scan(&rows).Error; err != nil {
			return nil, err
		}
		for _, row := range rows {
			keys = append(keys, ledgerKey{Kind: kind, PurchaseID: row.PurchaseID, AskID: row.AskID, At: row.At})
		}
	}
	// Newest first; at the same instant a refund comes before the receipt it undoes.
	sort.SliceStable(keys, func(i, j int) bool {
		if !keys[i].At.Equal(keys[j].At) {
			return keys[i].At.After(keys[j].At)
		}
		if keys[i].Kind != keys[j].Kind {
			return keys[i].Kind == LedgerKindRefund || keys[j].Kind == LedgerKindReceipt
		}
		return keys[i].PurchaseID+keys[i].Payout.PayoutRef > keys[j].PurchaseID+keys[j].Payout.PayoutRef
	})
	return keys, nil
}

func (q *ledgerQuery) count() (int64, error) {
	var total int64
	for _, kind := range q.kinds() {
		var count int64
		query := q.source(kind, true)
		if kind == LedgerKindCommission {
			query = q.db.Table("(?) AS payouts", query)
		}
		if err := query.Count(&count).Error; err != nil {
			return 0, err
		}
		total += count
	}
	return total, nil
}

func (q *ledgerQuery) summary() (LedgerSummary, error) {
	var summary LedgerSummary
	kinds := []string{LedgerKindReceipt, LedgerKindRefund}
	if q.payouts() {
		kinds = append(kinds, LedgerKindCommission)
	}
	for _, kind := range kinds {
		var row struct {
			Count int64
			Total int64
		}
		query := q.source(kind, false).Select("COUNT(*) AS count, COALESCE(SUM(p.amount_minor), 0) AS total")
		if kind == LedgerKindCommission {
			query = q.db.Table("(?) AS payouts", q.source(kind, false)).Select("COUNT(*) AS count, COALESCE(SUM(amount_minor), 0) AS total")
		}
		if err := query.Scan(&row).Error; err != nil {
			return summary, err
		}
		switch kind {
		case LedgerKindRefund:
			summary.RefundCount, summary.RefundMinor = row.Count, row.Total
		case LedgerKindCommission:
			summary.CommissionCount, summary.CommissionMinor = row.Count, row.Total
		default:
			summary.ReceiptCount, summary.ReceiptMinor = row.Count, row.Total
		}
	}
	summary.NetMinor = summary.ReceiptMinor - summary.RefundMinor - summary.CommissionMinor
	return summary, nil
}

// List returns one page of the owner's ledger, newest first, with the rows that match and the
// summary of the range on the same line, entry and merchant.
func (s *SalesLedgerService) List(ownerID string, filter LedgerFilter, now time.Time) (*LedgerPage, error) {
	query, err := s.query(ownerID, filter, now)
	if err != nil {
		return nil, err
	}
	return s.page(query, filter)
}

// AgentList returns one page of an agent's own ledger: the receipts and refunds of the shop and
// in-app orders recorded for him on the lines given, with their summary.
func (s *SalesLedgerService) AgentList(agentID string, appIDs []string, filter LedgerFilter, now time.Time) (*LedgerPage, error) {
	if !slices.Contains([]string{"", LedgerKindReceipt, LedgerKindRefund}, filter.Kind) {
		return nil, ErrLedgerFilterInvalid
	}
	span, err := readLedgerRange(filter.From, filter.To, now)
	if err != nil {
		return nil, err
	}
	if len(appIDs) == 0 {
		return &LedgerPage{Items: []LedgerEntry{}, From: span.from, To: span.to}, nil
	}
	filter.Source, filter.Merchant, filter.AppID = "", "", ""
	page, err := s.page(&ledgerQuery{db: s.db, agentID: agentID, appIDs: appIDs, filter: filter, span: span, sqlite: s.db.Name() == "sqlite"}, filter)
	if err != nil {
		return nil, err
	}
	// How the owner was paid and refunded stays with the owner: his merchant configs and the
	// channels' numbers are not the agent's business.
	for i := range page.Items {
		entry := &page.Items[i]
		entry.PayChannel, entry.Wallet, entry.MerchantName, entry.Offline = "", "", "", false
		entry.OutTradeNo, entry.PlatformTxnID, entry.AskID, entry.OutRefundNo, entry.RefundReason = "", "", "", "", ""
	}
	return page, nil
}

func (s *SalesLedgerService) page(query *ledgerQuery, filter LedgerFilter) (*LedgerPage, error) {
	size := filter.PageSize
	if size <= 0 {
		size = ledgerPageSizeDefault
	}
	size = min(size, ledgerPageSizeMax)
	page := max(filter.Page, 1)
	offset := (page - 1) * size
	if offset+size > ledgerRowsMax {
		return nil, ErrLedgerTooLarge
	}
	total, err := query.count()
	if err != nil {
		return nil, err
	}
	summary, err := query.summary()
	if err != nil {
		return nil, err
	}
	keys, err := query.keys(offset + size)
	if err != nil {
		return nil, err
	}
	if offset < len(keys) {
		keys = keys[offset:min(offset+size, len(keys))]
	} else {
		keys = nil
	}
	items, err := s.entries(keys)
	if err != nil {
		return nil, err
	}
	return &LedgerPage{Items: items, Total: total, Summary: summary, From: query.span.from, To: query.span.to}, nil
}

// Merchants lists the owner's merchant configs for the ledger's filter.
func (s *SalesLedgerService) Merchants(ownerID string) ([]LedgerMerchant, error) {
	var configs []models.MerchantConfig
	if err := s.db.Select("merchant_config_id", "name", "pay_channel", "wallet").Where("user_id = ?", ownerID).
		Order("created_at, merchant_config_id").Find(&configs).Error; err != nil {
		return nil, err
	}
	merchants := make([]LedgerMerchant, 0, len(configs))
	for _, config := range configs {
		merchants = append(merchants, LedgerMerchant{
			MerchantConfigID: config.MerchantConfigID, Name: config.Name, PayChannel: config.PayChannel, Wallet: config.Wallet,
		})
	}
	return merchants, nil
}

// Export writes every row of the filter, kind and search included, as CSV with a byte order mark
// so spreadsheets read it as UTF-8. More than ten thousand rows are refused.
func (s *SalesLedgerService) Export(ownerID string, filter LedgerFilter, now time.Time) (*LedgerExport, error) {
	query, err := s.query(ownerID, filter, now)
	if err != nil {
		return nil, err
	}
	total, err := query.count()
	if err != nil {
		return nil, err
	}
	if total > ledgerRowsMax {
		return nil, ErrLedgerTooLarge
	}
	keys, err := query.keys(int(total))
	if err != nil {
		return nil, err
	}
	entries, err := s.entries(keys)
	if err != nil {
		return nil, err
	}
	var buffer bytes.Buffer
	buffer.WriteString(byteOrderMark)
	writer := csv.NewWriter(&buffer)
	_ = writer.Write([]string{"时刻", "类型", "金额（元）", "软件线", "订单号", "商品", "入口", "收款渠道", "商户单号", "平台流水号或退款单号"})
	for _, entry := range entries {
		kind, reference := "收款", entry.PlatformTxnID
		switch entry.Kind {
		case LedgerKindRefund:
			kind, reference = "退款", entry.OutRefundNo
		case LedgerKindCommission:
			_ = writer.Write([]string{
				biztime.ToBizTime(entry.At).Format("2006-01-02 15:04:05"), "佣金", ledgerYuan(entry.AmountMinor), "", "",
				"佣金打款 · " + entry.AgentName, "", "", "", entry.PayoutRef,
			})
			continue
		}
		_ = writer.Write([]string{
			biztime.ToBizTime(entry.At).Format("2006-01-02 15:04:05"), kind, ledgerYuan(entry.AmountMinor), entry.AppName, entry.OrderCode,
			entry.ItemWords, ledgerSourceWords[entry.Source], ledgerChannelWords(entry), entry.OutTradeNo, reference,
		})
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, err
	}
	return &LedgerExport{Data: buffer.Bytes(), Rows: len(entries), From: query.span.from, To: query.span.to}, nil
}

// entries reads the details of rows: their orders, lines, configs and refund asks.
func (s *SalesLedgerService) entries(keys []ledgerKey) ([]LedgerEntry, error) {
	entries := make([]LedgerEntry, 0, len(keys))
	if len(keys) == 0 {
		return entries, nil
	}
	purchaseIDs, askIDs, agentIDs := []string{}, []string{}, []string{}
	for _, key := range keys {
		if key.Kind == LedgerKindCommission {
			agentIDs = append(agentIDs, key.Payout.AgentID)
			continue
		}
		purchaseIDs = append(purchaseIDs, key.PurchaseID)
		if key.AskID != "" {
			askIDs = append(askIDs, key.AskID)
		}
	}
	agents, err := agentNames(s.db, agentIDs)
	if err != nil {
		return nil, err
	}
	var foundPurchases []models.Purchase
	if err := s.db.Where("purchase_id IN ?", purchaseIDs).Find(&foundPurchases).Error; err != nil {
		return nil, err
	}
	purchases := map[string]*models.Purchase{}
	appIDs, merchantIDs := []string{}, []string{}
	for i := range foundPurchases {
		purchase := &foundPurchases[i]
		purchases[purchase.PurchaseID] = purchase
		appIDs = append(appIDs, purchase.AppID)
		if purchase.MerchantConfigID != nil {
			merchantIDs = append(merchantIDs, *purchase.MerchantConfigID)
		}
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
		if err := s.db.Select("merchant_config_id", "name", "pay_channel", "wallet").Where("merchant_config_id IN ?", merchantIDs).Find(&found).Error; err != nil {
			return nil, err
		}
		for _, merchant := range found {
			merchants[merchant.MerchantConfigID] = merchant
		}
	}
	asks := map[string]models.RefundAsk{}
	if len(askIDs) > 0 {
		var found []models.RefundAsk
		if err := s.db.Select("ask_id", "out_refund_no", "reason").Where("ask_id IN ?", askIDs).Find(&found).Error; err != nil {
			return nil, err
		}
		for _, ask := range found {
			asks[ask.AskID] = ask
		}
	}
	words := map[string]string{}
	for _, key := range keys {
		if key.Kind == LedgerKindCommission {
			entries = append(entries, LedgerEntry{
				Kind: key.Kind, At: key.At, AmountMinor: -key.Payout.AmountMinor, Currency: models.CurrencyCNY, AgentID: key.Payout.AgentID,
				AgentName: agents[key.Payout.AgentID].Name, PayoutRef: key.Payout.PayoutRef, PayoutCount: key.Payout.Count,
			})
			continue
		}
		purchase, ok := purchases[key.PurchaseID]
		if !ok {
			continue
		}
		if _, done := words[purchase.PurchaseID]; !done {
			itemWords, err := PurchaseItemWords(s.db, purchase)
			if err != nil {
				return nil, err
			}
			words[purchase.PurchaseID] = itemWords
		}
		entry := LedgerEntry{
			Kind: key.Kind, At: key.At, AmountMinor: purchase.AmountMinor, Currency: purchase.Currency, PurchaseID: purchase.PurchaseID,
			OrderCode: purchase.DisplayCode, AppID: purchase.AppID, AppName: apps[purchase.AppID], Source: CardBatchSourceOf(purchase.Channel),
			ItemWords: words[purchase.PurchaseID], PayChannel: purchase.PayChannel, Offline: purchase.MerchantConfigID == nil,
		}
		if purchase.MerchantConfigID != nil {
			if merchant, ok := merchants[*purchase.MerchantConfigID]; ok {
				entry.PayChannel, entry.Wallet, entry.MerchantName = merchant.PayChannel, merchant.Wallet, merchant.Name
			}
		}
		if purchase.OutTradeNo != nil {
			entry.OutTradeNo = *purchase.OutTradeNo
		}
		if purchase.PlatformTxnID != nil {
			entry.PlatformTxnID = *purchase.PlatformTxnID
		}
		if key.Kind == LedgerKindRefund {
			entry.AmountMinor = -purchase.AmountMinor
			entry.AskID = key.AskID
			if ask, ok := asks[key.AskID]; ok {
				entry.RefundReason = ask.Reason
				if ask.OutRefundNo != nil {
					entry.OutRefundNo = *ask.OutRefundNo
				}
			}
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

var ledgerSourceWords = map[string]string{
	CardBatchSourceShop: "网店", CardBatchSourceInApp: "端内", CardBatchSourceDirect: "后台开单", CardBatchSourceWholesale: "批发",
}

var ledgerWalletWords = map[string]string{models.WalletWeChat: "微信", models.WalletAlipay: "支付宝"}

var ledgerPayChannelWords = map[string]string{
	models.PayChannelWeChat: "微信直连", models.PayChannelAlipay: "支付宝直连", models.PayChannelAggregator: "云购聚合",
}

// ledgerChannelWords names how a row's money moved, the way the console shows it.
func ledgerChannelWords(entry LedgerEntry) string {
	if entry.Offline {
		return "线下"
	}
	channel := ledgerPayChannelWords[entry.PayChannel]
	if wallet := ledgerWalletWords[entry.Wallet]; wallet != "" && channel != "" {
		return wallet + " · " + channel
	}
	return channel
}

// ledgerYuan writes an amount in fen as yuan with two decimals, a refund negative.
func ledgerYuan(minor int64) string {
	sign := ""
	if minor < 0 {
		sign, minor = "-", -minor
	}
	return fmt.Sprintf("%s%d.%02d", sign, minor/100, minor%100)
}
