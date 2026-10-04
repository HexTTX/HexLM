package services

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"hexlm/database/models"
)

// revenueTypeOrder is the order the revenue break lists its groups in, the price list's own.
var revenueTypeOrder = []string{
	models.ItemTypeTime, models.ItemTypeCoin, models.ItemTypeRebind, models.ItemTypeFreeze, models.ItemTypeFeatCode,
	models.ItemTypeBizAd, models.ItemTypeSeatPack,
}

// RevenueSummary totals receipts and refunds by count and amount, and what is left. Refunds are
// summed as positive amounts.
type RevenueSummary struct {
	ReceiptCount int64 `json:"receipt_count"`
	ReceiptMinor int64 `json:"receipt_minor"`
	RefundCount  int64 `json:"refund_count"`
	RefundMinor  int64 `json:"refund_minor"`
	NetMinor     int64 `json:"net_minor"`
}

func (s *RevenueSummary) add(other RevenueSummary) {
	s.ReceiptCount += other.ReceiptCount
	s.ReceiptMinor += other.ReceiptMinor
	s.RefundCount += other.RefundCount
	s.RefundMinor += other.RefundMinor
	s.NetMinor += other.NetMinor
}

// RevenueItem is one item of one line: what it sold, and the money it took in and gave back.
type RevenueItem struct {
	AppID       string `json:"app_id"`
	AppName     string `json:"app_name"`
	ItemType    string `json:"item_type"`
	ItemCode    string `json:"item_code"`
	EditionName string `json:"edition_name"`
	Words       string `json:"words"`
	RevenueSummary
}

// RevenueGroup is the items of one item type, highest net first.
type RevenueGroup struct {
	ItemType string        `json:"item_type"`
	NetMinor int64         `json:"net_minor"`
	Items    []RevenueItem `json:"items"`
}

// RevenueBreak is the money of a range broken down by item.
type RevenueBreak struct {
	From    string         `json:"from"`
	To      string         `json:"to"`
	Summary RevenueSummary `json:"summary"`
	Groups  []RevenueGroup `json:"groups"`
}

// revenueKey is what makes one row of the break: an item of a line, by its edition.
type revenueKey struct {
	appID, itemType, itemCode, editionID string
}

// revenueItemCode is the code an order is counted under: a seat order by its period, so renewals
// and add-ons of one price row share a row.
func revenueItemCode(itemType, itemCode string) string {
	if itemType != models.ItemTypeSeatPack {
		return itemCode
	}
	order, err := parseSeatOrder(itemCode)
	if err != nil {
		return itemCode
	}
	return seatOrder{periodDays: order.periodDays}.itemCode()
}

// Revenue breaks the owner's money of a range down by item: receipts
// on the day the money arrived, refunds on the day they went back counted against the item they
// undo. Its total is the sales ledger's receipts less refunds on the same range and line.
func (s *SalesLedgerService) Revenue(ownerID, appID, from, to string, now time.Time) (*RevenueBreak, error) {
	span, err := readLedgerRange(from, to, now)
	if err != nil {
		return nil, err
	}
	return s.revenue(&ledgerQuery{db: s.db, ownerID: ownerID, filter: LedgerFilter{AppID: appID}, span: span, sqlite: s.db.Name() == "sqlite"})
}

// AgentRevenue breaks down an agent's own share on the lines given: the shop and in-app orders
// recorded for him and the wholesale orders he bought.
func (s *SalesLedgerService) AgentRevenue(agentID string, appIDs []string, from, to string, now time.Time) (*RevenueBreak, error) {
	span, err := readLedgerRange(from, to, now)
	if err != nil {
		return nil, err
	}
	if len(appIDs) == 0 {
		return &RevenueBreak{From: span.from, To: span.to, Groups: []RevenueGroup{}}, nil
	}
	return s.revenue(&ledgerQuery{db: s.db, agentID: agentID, appIDs: appIDs, wholesale: true, span: span, sqlite: s.db.Name() == "sqlite"})
}

func (s *SalesLedgerService) revenue(query *ledgerQuery) (*RevenueBreak, error) {
	items := map[revenueKey]*RevenueItem{}
	for _, kind := range []string{LedgerKindReceipt, LedgerKindRefund} {
		var rows []struct {
			AppID     string
			ItemType  string
			ItemCode  string
			EditionID string
			Count     int64
			Total     int64
		}
		if err := query.source(kind, false).
			Select("p.app_id AS app_id, p.item_type AS item_type, p.item_code AS item_code, COALESCE(p.edition_id, '') AS edition_id, " +
				"COUNT(*) AS count, COALESCE(SUM(p.amount_minor), 0) AS total").
			Group("p.app_id, p.item_type, p.item_code, p.edition_id").Scan(&rows).Error; err != nil {
			return nil, err
		}
		for _, row := range rows {
			key := revenueKey{appID: row.AppID, itemType: row.ItemType, itemCode: revenueItemCode(row.ItemType, row.ItemCode), editionID: row.EditionID}
			item := items[key]
			if item == nil {
				item = &RevenueItem{AppID: key.appID, ItemType: key.itemType, ItemCode: key.itemCode}
				items[key] = item
			}
			if kind == LedgerKindRefund {
				item.RefundCount += row.Count
				item.RefundMinor += row.Total
				item.NetMinor -= row.Total
			} else {
				item.ReceiptCount += row.Count
				item.ReceiptMinor += row.Total
				item.NetMinor += row.Total
			}
		}
	}
	if err := s.nameRevenueItems(items); err != nil {
		return nil, err
	}

	result := &RevenueBreak{From: query.span.from, To: query.span.to, Groups: []RevenueGroup{}}
	groups := map[string]*RevenueGroup{}
	for _, item := range items {
		group := groups[item.ItemType]
		if group == nil {
			group = &RevenueGroup{ItemType: item.ItemType, Items: []RevenueItem{}}
			groups[item.ItemType] = group
		}
		group.Items = append(group.Items, *item)
		group.NetMinor += item.NetMinor
		result.Summary.add(item.RevenueSummary)
	}
	types := make([]string, 0, len(groups))
	for itemType := range groups {
		types = append(types, itemType)
	}
	// Known types in the price list's order; any other after them, by name.
	rank := func(itemType string) int {
		if index := slices.Index(revenueTypeOrder, itemType); index >= 0 {
			return index
		}
		return len(revenueTypeOrder)
	}
	slices.SortFunc(types, func(a, b string) int { return cmp.Or(cmp.Compare(rank(a), rank(b)), strings.Compare(a, b)) })
	for _, itemType := range types {
		group := groups[itemType]
		slices.SortFunc(group.Items, func(a, b RevenueItem) int {
			return cmp.Or(cmp.Compare(b.NetMinor, a.NetMinor), strings.Compare(a.AppName, b.AppName), strings.Compare(a.Words, b.Words))
		})
		result.Groups = append(result.Groups, *group)
	}
	return result, nil
}

// nameRevenueItems fills in each item's line, edition and wording; deleted lines still name.
func (s *SalesLedgerService) nameRevenueItems(items map[revenueKey]*RevenueItem) error {
	appIDs, editions := []string{}, []string{}
	for key := range items {
		appIDs = append(appIDs, key.appID)
		if key.editionID != "" {
			editions = append(editions, key.editionID)
		}
	}
	if len(appIDs) == 0 {
		return nil
	}
	var foundApps []models.App
	if err := s.db.Unscoped().Select("app_id", "name").Where("app_id IN ?", appIDs).Find(&foundApps).Error; err != nil {
		return err
	}
	appNames := map[string]string{}
	for _, app := range foundApps {
		appNames[app.AppID] = app.Name
	}
	editionNames := map[string]string{}
	if len(editions) > 0 {
		var found []models.Edition
		if err := s.db.Select("edition_id", "name").Where("edition_id IN ?", editions).Find(&found).Error; err != nil {
			return err
		}
		for _, edition := range found {
			editionNames[edition.EditionID] = edition.Name
		}
	}
	for key, item := range items {
		item.AppName = appNames[key.appID]
		item.EditionName = editionNames[key.editionID]
		item.Words = StoreItemWords(item.ItemType, item.ItemCode)
		if item.EditionName != "" {
			item.Words = item.EditionName + " · " + item.Words
		}
	}
	return nil
}
