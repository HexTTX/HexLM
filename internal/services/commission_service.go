package services

import (
	"cmp"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

var (
	// ErrCommissionFilterInvalid is returned for a status the commission pages do not know.
	ErrCommissionFilterInvalid = errors.New("commission filter invalid")
	// ErrPayoutRefInvalid is returned for a payout reference that is empty or over 64 characters.
	ErrPayoutRefInvalid = errors.New("payout reference invalid")
	// ErrPayoutNotDue is returned when the agent has nothing to be paid, or is not the owner's.
	ErrPayoutNotDue = errors.New("no payout due for the agent")
	// ErrPayoutChanged is returned when the rows due differ from what the owner saw: an order was
	// refunded, or a new month brought more in, since the queue was read.
	ErrPayoutChanged = errors.New("payout changed since it was read")
)

const (
	payoutRefMax           = 64
	commissionPageSizeMax  = 100
	commissionPageSizeDflt = 15
)

// Status filters of the commission pages. Locked and settlable are read by the clock: a locked
// row past its guard period counts as settlable.
const (
	CommissionFilterLocked    = "locked"
	CommissionFilterSettlable = "settlable"
	CommissionFilterSettled   = "settled"
	CommissionFilterRevoked   = "revoked"
)

// commissionChannels are the orders that earn commission: shop and in-app orders recorded for an
// agent. A wholesale order is the agent buying; console and trial orders are the owner's.
var commissionChannels = []string{models.PurchaseChannelStore, models.PurchaseChannelInApp}

// commissionTiers name the links of a selling chain from the seller up.
var commissionTiers = []string{models.CommissionTierSeller, models.CommissionTierUpline1, models.CommissionTierUpline2}

// commissionUnpaid are the states a commission is in before it is paid.
var commissionUnpaid = []string{models.CommissionLocked, models.CommissionSettlable}

// commissionLink is one agent of a selling chain with the rate he is paid at and whether he is in
// the active state.
type commissionLink struct {
	agentID string
	rateBps int64
	active  bool
}

// commissionShares splits an order's commission along a chain given from the seller up:
// each rate is first capped by the effective rate of the agent above, the seller
// gets his own and every upline the difference to the agent directly below. The total is the
// order times the top effective rate rounded half up to the fen; higher tiers round down and
// the rounding remainder goes to the lowest-index agent in the chain with a positive marginal rate.
func commissionShares(amountMinor int64, rates []int64) []int64 {
	shares := make([]int64, len(rates))
	if len(rates) == 0 || amountMinor <= 0 {
		return shares
	}
	effective := make([]int64, len(rates))
	for i := len(rates) - 1; i >= 0; i-- {
		effective[i] = max(rates[i], 0)
		if i < len(rates)-1 {
			effective[i] = min(effective[i], effective[i+1])
		}
	}
	rest := (amountMinor*effective[len(rates)-1] + 5000) / 10000
	if rest <= 0 {
		return shares
	}
	remainderIdx := -1
	for i := range rates {
		prev := int64(0)
		if i > 0 {
			prev = effective[i-1]
		}
		if effective[i]-prev > 0 {
			remainderIdx = i
			break
		}
	}
	if remainderIdx < 0 {
		return shares
	}
	for i := remainderIdx + 1; i < len(rates); i++ {
		shares[i] = amountMinor * (effective[i] - effective[i-1]) / 10000
		rest -= shares[i]
	}
	shares[remainderIdx] = rest
	return shares
}

// commissionChain reads the selling chain from the seller up to two uplines, as it stands now. Each
// agent is paid the rate of his current grade on his ladder as it is now, the first grade before
// his first period, and nothing without a ladder.
func commissionChain(tx *gorm.DB, sellerID string, now time.Time) ([]commissionLink, error) {
	chain := []commissionLink{}
	next := sellerID
	for len(chain) < len(commissionTiers) && next != "" {
		if slices.ContainsFunc(chain, func(link commissionLink) bool { return link.agentID == next }) {
			break
		}
		var agent models.Agent
		err := tx.Unscoped().Select("agent_id", "status", "parent_agent_id", "deleted_at").Where("agent_id = ?", next).Take(&agent).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			break
		}
		if err != nil {
			return nil, err
		}
		link := commissionLink{agentID: agent.AgentID, active: agent.Status == models.AgentStatusActive && !agent.DeletedAt.Valid}
		var terms models.AgentTerms
		err = tx.Select("agent_id", "rate_ladder").Where("agent_id = ?", agent.AgentID).Take(&terms).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
		if len(terms.RateLadder) > 0 {
			period, err := currentGrade(tx, agent.AgentID, now)
			if err != nil {
				return nil, err
			}
			grade := 1
			if period != nil {
				grade = period.Grade
			}
			link.rateBps = gradeRate(terms.RateLadder, grade)
		}
		chain = append(chain, link)
		next = ""
		if agent.ParentAgentID != nil {
			next = *agent.ParentAgentID
		}
	}
	return chain, nil
}

// accrueCommissionsInTx writes the commissions of an order that just became fulfilled: one row for
// each agent of its chain who earns anything, written locked. An agent not in the
// active state gets nothing and his share stays with the owner.
func accrueCommissionsInTx(tx *gorm.DB, purchaseID string, now time.Time) error {
	var purchase models.Purchase
	if err := tx.Select("purchase_id", "app_id", "channel", "amount_minor", "sold_by_agent_id").
		Where("purchase_id = ?", purchaseID).Take(&purchase).Error; err != nil {
		return err
	}
	if purchase.SoldByAgentID == nil || *purchase.SoldByAgentID == "" || purchase.AmountMinor <= 0 ||
		!slices.Contains(commissionChannels, purchase.Channel) {
		return nil
	}
	var written int64
	if err := tx.Model(&models.CommissionRecord{}).Where("purchase_id = ?", purchaseID).Count(&written).Error; err != nil || written > 0 {
		return err
	}
	chain, err := commissionChain(tx, *purchase.SoldByAgentID, now)
	if err != nil {
		return err
	}
	rates := make([]int64, len(chain))
	for i, link := range chain {
		rates[i] = link.rateBps
	}
	for i, share := range commissionShares(purchase.AmountMinor, rates) {
		if share <= 0 || !chain[i].active {
			continue
		}
		record := models.CommissionRecord{CommissionID: uuid.NewString(), AppID: purchase.AppID, PurchaseID: purchase.PurchaseID,
			AgentID: chain[i].agentID, Tier: commissionTiers[i], AmountMinor: share, Status: models.CommissionLocked, AccruedAt: now}
		if err := tx.Create(&record).Error; err != nil {
			return err
		}
	}
	return nil
}

// revokeCommissionsInTx answers a refunded order: its commissions not yet paid end revoked, and
// each one already paid gets a negative clawback of the same agent and tier, due right away and
// taken off his next payout.
func revokeCommissionsInTx(tx *gorm.DB, purchaseID string, now time.Time) error {
	var purchase models.Purchase
	if err := tx.Select("purchase_id", "sold_by_agent_id").Where("purchase_id = ?", purchaseID).Take(&purchase).Error; err != nil {
		return err
	}
	if purchase.SoldByAgentID == nil || *purchase.SoldByAgentID == "" {
		return nil
	}
	if err := tx.Model(&models.CommissionRecord{}).Where("purchase_id = ? AND amount_minor > 0 AND status IN ?", purchaseID, commissionUnpaid).
		Update("status", models.CommissionRevoked).Error; err != nil {
		return err
	}
	var paid []models.CommissionRecord
	if err := tx.Where("purchase_id = ? AND amount_minor > 0 AND status = ?", purchaseID, models.CommissionSettled).Find(&paid).Error; err != nil {
		return err
	}
	for _, record := range paid {
		var clawed int64
		if err := tx.Model(&models.CommissionRecord{}).Where("purchase_id = ? AND agent_id = ? AND tier = ? AND amount_minor < 0",
			purchaseID, record.AgentID, record.Tier).Count(&clawed).Error; err != nil {
			return err
		}
		if clawed > 0 {
			continue
		}
		clawback := models.CommissionRecord{CommissionID: uuid.NewString(), AppID: record.AppID, PurchaseID: record.PurchaseID,
			AgentID: record.AgentID, Tier: record.Tier, AmountMinor: -record.AmountMinor, Status: models.CommissionSettlable, AccruedAt: now}
		if err := tx.Create(&clawback).Error; err != nil {
			return err
		}
	}
	return nil
}

// instantCondition compares a column with an instant; SQLite keeps instants as text with their own
// offsets, so it compares them as Julian days.
func instantCondition(db *gorm.DB, column, op string, at time.Time) (string, any) {
	if db.Name() == "sqlite" {
		return "julianday(" + column + ") " + op + " julianday(?)", at.UTC().Format(time.RFC3339Nano)
	}
	return column + " " + op + " ?", at.UTC()
}

// newestFirst orders by an instant, newest first.
func newestFirst(db *gorm.DB, column, tieBreak string) string {
	if db.Name() == "sqlite" {
		return "julianday(" + column + ") DESC, " + tieBreak + " DESC"
	}
	return column + " DESC, " + tieBreak + " DESC"
}

// commissionStatusAt reads a commission's state by the clock: locked past its guard period is
// settlable even before the scheduler writes it so.
func commissionStatusAt(record *models.CommissionRecord, guard time.Duration, now time.Time) string {
	if record.Status == models.CommissionLocked && !now.Before(record.AccruedAt.Add(guard)) {
		return models.CommissionSettlable
	}
	return record.Status
}

// payoutCutoff is the start of the current month in the business time zone: what turned settlable
// before it is due in this month's payout.
func payoutCutoff(now time.Time) time.Time {
	return monthStart(now)
}

// CommissionService reads and settles agent commissions.
type CommissionService struct {
	db *gorm.DB
}

// NewCommissionService creates the service. A DB may be injected for tests.
func NewCommissionService(db ...*gorm.DB) *CommissionService {
	return &CommissionService{db: selectServiceDB(db...)}
}

// Promote writes settlable on the locked commissions past their guard period and says how many.
func (s *CommissionService) Promote(now time.Time) (int64, error) {
	condition, at := instantCondition(s.db, "accrued_at", "<=", now.Add(-config.GetCommissionGuardPeriod()))
	result := s.db.Model(&models.CommissionRecord{}).Where("status = ?", models.CommissionLocked).Where(condition, at).
		Update("status", models.CommissionSettlable)
	return result.RowsAffected, result.Error
}

// RunPromotePass runs one promotion; the scheduler calls it, and failures are logged rather than
// returned.
func (s *CommissionService) RunPromotePass(now time.Time) {
	promoted, err := s.Promote(now)
	if kit.Logger == nil {
		return
	}
	if err != nil {
		kit.Logger.Warn("commission promotion failed", zap.Error(err))
	} else if promoted > 0 {
		kit.Logger.Info("commissions turned settlable", zap.Int64("count", promoted))
	}
}

// ownedAgents selects the owner's agents, deleted ones included: what they earned is still owed.
func ownedAgents(db *gorm.DB, ownerID string) *gorm.DB {
	return db.Unscoped().Model(&models.Agent{}).Select("agent_id").Where("user_id = ?", ownerID)
}

// dueRows selects the commissions due in the payout of the month now is in: unpaid rows that
// turned settlable before the cutoff, clawbacks by the moment they were written.
func (s *CommissionService) dueRows(db *gorm.DB, ownerID, agentID string, now time.Time) *gorm.DB {
	cutoff := payoutCutoff(now)
	settled, settledAt := instantCondition(db, "accrued_at", "<", cutoff.Add(-config.GetCommissionGuardPeriod()))
	clawed, clawedAt := instantCondition(db, "accrued_at", "<", cutoff)
	query := db.Model(&models.CommissionRecord{}).Where("status IN ?", commissionUnpaid).
		Where("((amount_minor > 0 AND "+settled+") OR (amount_minor < 0 AND "+clawed+"))", settledAt, clawedAt).
		Where("agent_id IN (?)", ownedAgents(db, ownerID))
	if agentID != "" {
		query = query.Where("agent_id = ?", agentID)
	}
	return query
}

// PayoutDue is what one agent is owed in this month's payout.
type PayoutDue struct {
	AgentID       string    `json:"agent_id"`
	AgentName     string    `json:"agent_name"`
	AgentKind     string    `json:"agent_kind"`
	Count         int64     `json:"count"`
	AmountMinor   int64     `json:"amount_minor"`
	ClawbackCount int64     `json:"clawback_count"`
	ClawbackMinor int64     `json:"clawback_minor"`
	EarliestAt    time.Time `json:"earliest_at"`
}

// PayoutQueue is this month's payout, one line per agent owed more than nothing, and its cutoff.
type PayoutQueue struct {
	Items  []PayoutDue `json:"items"`
	Cutoff time.Time   `json:"cutoff"`
}

// Queue reads this month's payout: per agent what turned settlable before the start of the month
// and is still unpaid, last month's unmarked rows included; an agent whose total is not above zero
// waits for a later month.
func (s *CommissionService) Queue(ownerID string, now time.Time) (*PayoutQueue, error) {
	var rows []models.CommissionRecord
	if err := s.dueRows(s.db, ownerID, "", now).Select("agent_id", "amount_minor", "accrued_at").Find(&rows).Error; err != nil {
		return nil, err
	}
	dues := map[string]*PayoutDue{}
	for _, row := range rows {
		due := dues[row.AgentID]
		if due == nil {
			due = &PayoutDue{AgentID: row.AgentID, EarliestAt: row.AccruedAt}
			dues[row.AgentID] = due
		}
		due.Count++
		due.AmountMinor += row.AmountMinor
		if row.AmountMinor < 0 {
			due.ClawbackCount++
			due.ClawbackMinor += row.AmountMinor
		}
		if row.AccruedAt.Before(due.EarliestAt) {
			due.EarliestAt = row.AccruedAt
		}
	}
	queue := &PayoutQueue{Items: []PayoutDue{}, Cutoff: payoutCutoff(now)}
	agentIDs := []string{}
	for agentID, due := range dues {
		if due.AmountMinor > 0 {
			agentIDs = append(agentIDs, agentID)
		}
	}
	agents, err := agentNames(s.db, agentIDs)
	if err != nil {
		return nil, err
	}
	for _, agentID := range agentIDs {
		due := dues[agentID]
		due.AgentName, due.AgentKind = agents[agentID].Name, agents[agentID].Kind
		queue.Items = append(queue.Items, *due)
	}
	slices.SortFunc(queue.Items, func(a, b PayoutDue) int {
		return cmp.Or(cmp.Compare(b.AmountMinor, a.AmountMinor), strings.Compare(a.AgentID, b.AgentID))
	})
	return queue, nil
}

// agentNames reads agents by their identifiers, deleted ones included.
func agentNames(db *gorm.DB, agentIDs []string) (map[string]models.Agent, error) {
	agents := map[string]models.Agent{}
	if len(agentIDs) == 0 {
		return agents, nil
	}
	var found []models.Agent
	if err := db.Unscoped().Select("agent_id", "name", "kind").Where("agent_id IN ?", agentIDs).Find(&found).Error; err != nil {
		return nil, err
	}
	for _, agent := range found {
		agents[agent.AgentID] = agent
	}
	return agents, nil
}

// PayoutMarkInput is one payout the owner marks paid: the agent, the reference of the transfer and
// the count and total he saw in the queue.
type PayoutMarkInput struct {
	OwnerID, UserID, AgentID, PayoutRef string
	Count, AmountMinor                  int64
}

// PayoutMarked is a payout marked paid.
type PayoutMarked struct {
	AgentID     string    `json:"agent_id"`
	AgentName   string    `json:"agent_name"`
	PayoutRef   string    `json:"payout_ref"`
	Count       int64     `json:"count"`
	AmountMinor int64     `json:"amount_minor"`
	SettledAt   time.Time `json:"settled_at"`
}

// MarkPayout settles an agent's payout of this month with the reference of the offline transfer.
// The rows due must still be the count and total the owner saw; a mark is never undone.
func (s *CommissionService) MarkPayout(input PayoutMarkInput, now time.Time) (*PayoutMarked, error) {
	ref := strings.TrimSpace(input.PayoutRef)
	if ref == "" || utf8.RuneCountInString(ref) > payoutRefMax {
		return nil, ErrPayoutRefInvalid
	}
	var agent models.Agent
	err := s.db.Unscoped().Select("agent_id", "name").Where("agent_id = ? AND user_id = ?", input.AgentID, input.OwnerID).Take(&agent).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrPayoutNotDue
	}
	if err != nil {
		return nil, err
	}
	marked := &PayoutMarked{AgentID: agent.AgentID, AgentName: agent.Name, PayoutRef: ref, SettledAt: now}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		var due struct {
			Count int64
			Total int64
		}
		if err := s.dueRows(tx, input.OwnerID, agent.AgentID, now).Select("COUNT(*) AS count, COALESCE(SUM(amount_minor), 0) AS total").
			Scan(&due).Error; err != nil {
			return err
		}
		if due.Count == 0 || due.Total <= 0 {
			return ErrPayoutNotDue
		}
		if due.Count != input.Count || due.Total != input.AmountMinor {
			return ErrPayoutChanged
		}
		result := s.dueRows(tx, input.OwnerID, agent.AgentID, now).Updates(map[string]any{
			"status": models.CommissionSettled, "settled_at": now, "settled_by": input.UserID, "payout_ref": ref,
		})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != due.Count {
			return ErrPayoutChanged
		}
		marked.Count, marked.AmountMinor = due.Count, due.Total
		return nil
	})
	if err != nil {
		return nil, err
	}
	return marked, nil
}

// CommissionFilter narrows the commission list: a state, one agent, one line and a search over
// order numbers and payout references.
type CommissionFilter struct {
	Status, AgentID, AppID, Query string
	Page, PageSize                int
}

// CommissionView is one commission as the commission pages show it.
type CommissionView struct {
	CommissionID     string     `json:"commission_id"`
	PurchaseID       string     `json:"purchase_id"`
	OrderCode        string     `json:"order_code"`
	AppID            string     `json:"app_id"`
	AppName          string     `json:"app_name"`
	ItemWords        string     `json:"item_words"`
	OrderAmountMinor int64      `json:"order_amount_minor"`
	AgentID          string     `json:"agent_id"`
	AgentName        string     `json:"agent_name"`
	Tier             string     `json:"tier"`
	Clawback         bool       `json:"clawback"`
	AmountMinor      int64      `json:"amount_minor"`
	Status           string     `json:"status"`
	AccruedAt        time.Time  `json:"accrued_at"`
	SettlableAt      time.Time  `json:"settlable_at"`
	SettledAt        *time.Time `json:"settled_at"`
	PayoutRef        string     `json:"payout_ref"`
}

func commissionPage(page, size int) (int, int) {
	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = commissionPageSizeDflt
	}
	return page, min(size, commissionPageSizeMax)
}

// filtered narrows commissions by the state read by the clock and the search.
func (s *CommissionService) filtered(query *gorm.DB, status, keyword string, now time.Time) (*gorm.DB, error) {
	pastGuard, at := instantCondition(s.db, "accrued_at", "<=", now.Add(-config.GetCommissionGuardPeriod()))
	switch status {
	case "":
	case CommissionFilterLocked:
		query = query.Where("status = ? AND NOT ("+pastGuard+")", models.CommissionLocked, at)
	case CommissionFilterSettlable:
		query = query.Where("(status = ? OR (status = ? AND "+pastGuard+"))", models.CommissionSettlable, models.CommissionLocked, at)
	case CommissionFilterSettled:
		query = query.Where("status = ?", models.CommissionSettled)
	case CommissionFilterRevoked:
		query = query.Where("status = ?", models.CommissionRevoked)
	default:
		return nil, ErrCommissionFilterInvalid
	}
	if keyword = kit.SanitizeSearchKeyword(strings.TrimSpace(keyword)); keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where("(purchase_id IN (?) OR payout_ref LIKE ?)",
			s.db.Model(&models.Purchase{}).Select("purchase_id").Where("display_code LIKE ?", like), like)
	}
	return query, nil
}

// List reads one page of the owner's commissions, newest accrual first, and the total that match.
func (s *CommissionService) List(ownerID string, filter CommissionFilter, now time.Time) ([]CommissionView, int64, error) {
	query := s.db.Model(&models.CommissionRecord{}).Where("agent_id IN (?)", ownedAgents(s.db, ownerID))
	if filter.AgentID != "" {
		query = query.Where("agent_id = ?", filter.AgentID)
	}
	if filter.AppID != "" {
		query = query.Where("app_id = ?", filter.AppID)
	}
	return s.page(query, filter, now, false)
}

// AgentList reads one page of an agent's own commissions. Of an order a downline sold he sees his
// share and the line, not who sold it, the order number or what was bought.
func (s *CommissionService) AgentList(agentID string, filter CommissionFilter, now time.Time) ([]CommissionView, int64, error) {
	query := s.db.Model(&models.CommissionRecord{}).Where("agent_id = ?", agentID)
	return s.page(query, filter, now, true)
}

func (s *CommissionService) page(query *gorm.DB, filter CommissionFilter, now time.Time, agentView bool) ([]CommissionView, int64, error) {
	query, err := s.filtered(query, filter.Status, filter.Query, now)
	if err != nil {
		return nil, 0, err
	}
	query = query.Session(&gorm.Session{})
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	page, size := commissionPage(filter.Page, filter.PageSize)
	var records []models.CommissionRecord
	if err := query.Order(newestFirst(s.db, "accrued_at", "commission_id")).Offset((page - 1) * size).Limit(size).Find(&records).Error; err != nil {
		return nil, 0, err
	}
	views, err := s.views(records, now, agentView)
	return views, total, err
}

// views joins commissions with their orders, lines and agents.
func (s *CommissionService) views(records []models.CommissionRecord, now time.Time, agentView bool) ([]CommissionView, error) {
	views := make([]CommissionView, 0, len(records))
	if len(records) == 0 {
		return views, nil
	}
	purchaseIDs, appIDs, agentIDs := []string{}, []string{}, []string{}
	for _, record := range records {
		purchaseIDs, appIDs, agentIDs = append(purchaseIDs, record.PurchaseID), append(appIDs, record.AppID), append(agentIDs, record.AgentID)
	}
	var purchases []models.Purchase
	if err := s.db.Where("purchase_id IN ?", purchaseIDs).Find(&purchases).Error; err != nil {
		return nil, err
	}
	orders := map[string]*models.Purchase{}
	for i := range purchases {
		orders[purchases[i].PurchaseID] = &purchases[i]
	}
	var apps []models.App
	if err := s.db.Unscoped().Select("app_id", "name").Where("app_id IN ?", appIDs).Find(&apps).Error; err != nil {
		return nil, err
	}
	lines := map[string]string{}
	for _, app := range apps {
		lines[app.AppID] = app.Name
	}
	agents, err := agentNames(s.db, agentIDs)
	if err != nil {
		return nil, err
	}
	guard := config.GetCommissionGuardPeriod()
	for i := range records {
		record := &records[i]
		view := CommissionView{
			CommissionID: record.CommissionID, PurchaseID: record.PurchaseID, AppID: record.AppID, AppName: lines[record.AppID],
			AgentID: record.AgentID, AgentName: agents[record.AgentID].Name, Tier: record.Tier, Clawback: record.AmountMinor < 0,
			AmountMinor: record.AmountMinor, Status: commissionStatusAt(record, guard, now), AccruedAt: record.AccruedAt,
			SettlableAt: record.AccruedAt.Add(guard), SettledAt: record.SettledAt, PayoutRef: record.PayoutRef,
		}
		if view.Clawback {
			view.SettlableAt = record.AccruedAt
		}
		if order := orders[record.PurchaseID]; order != nil && (!agentView || record.Tier == models.CommissionTierSeller) {
			words, err := PurchaseItemWords(s.db, order)
			if err != nil {
				return nil, err
			}
			view.OrderCode, view.ItemWords, view.OrderAmountMinor = order.DisplayCode, words, order.AmountMinor
		}
		if agentView {
			view.AgentID, view.AgentName = "", ""
			if record.Tier != models.CommissionTierSeller {
				view.PurchaseID = ""
			}
		}
		views = append(views, view)
	}
	return views, nil
}

// PayoutFilter narrows the payout records by a search over references and agent names.
type PayoutFilter struct {
	Query          string
	Page, PageSize int
}

// PayoutRecord is one payout mark: an agent paid once, with the reference of the transfer.
type PayoutRecord struct {
	AgentID       string    `json:"agent_id,omitempty"`
	AgentName     string    `json:"agent_name,omitempty"`
	PayoutRef     string    `json:"payout_ref"`
	Count         int64     `json:"count"`
	AmountMinor   int64     `json:"amount_minor"`
	SettledAt     time.Time `json:"settled_at"`
	SettledBy     string    `json:"settled_by,omitempty"`
	SettledByName string    `json:"settled_by_name,omitempty"`
}

// payoutGroups groups settled commissions into payouts: one mark writes the same agent, instant,
// person and reference on every row it settles.
func payoutGroups(db *gorm.DB) *gorm.DB {
	return db.Model(&models.CommissionRecord{}).
		Select("agent_id, payout_ref, settled_at, settled_by, COUNT(*) AS count, SUM(amount_minor) AS amount_minor").
		Where("status = ?", models.CommissionSettled).Group("agent_id, payout_ref, settled_at, settled_by")
}

func (s *CommissionService) payoutPage(grouped *gorm.DB, page, size int) ([]PayoutRecord, int64, error) {
	grouped = grouped.Session(&gorm.Session{})
	var total int64
	if err := s.db.Table("(?) AS payouts", grouped).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	page, size = commissionPage(page, size)
	records := []PayoutRecord{}
	if err := grouped.Order(newestFirst(s.db, "settled_at", "payout_ref")).Offset((page - 1) * size).Limit(size).Scan(&records).Error; err != nil {
		return nil, 0, err
	}
	return records, total, nil
}

// Payouts reads one page of the owner's payout marks, newest first.
func (s *CommissionService) Payouts(ownerID string, filter PayoutFilter) ([]PayoutRecord, int64, error) {
	grouped := payoutGroups(s.db).Where("agent_id IN (?)", ownedAgents(s.db, ownerID))
	if keyword := kit.SanitizeSearchKeyword(strings.TrimSpace(filter.Query)); keyword != "" {
		like := "%" + keyword + "%"
		grouped = grouped.Where("(payout_ref LIKE ? OR agent_id IN (?))", like,
			s.db.Unscoped().Model(&models.Agent{}).Select("agent_id").Where("user_id = ? AND name LIKE ?", ownerID, like))
	}
	records, total, err := s.payoutPage(grouped, filter.Page, filter.PageSize)
	if err != nil || len(records) == 0 {
		return records, total, err
	}
	agentIDs, userIDs := []string{}, []string{}
	for _, record := range records {
		agentIDs, userIDs = append(agentIDs, record.AgentID), append(userIDs, record.SettledBy)
	}
	agents, err := agentNames(s.db, agentIDs)
	if err != nil {
		return nil, 0, err
	}
	var users []models.User
	if err := s.db.Unscoped().Select("user_id", "username", "display_name").Where("user_id IN ?", userIDs).Find(&users).Error; err != nil {
		return nil, 0, err
	}
	names := map[string]string{}
	for _, user := range users {
		names[user.UserID] = cmp.Or(strings.TrimSpace(user.DisplayName), user.Username)
	}
	for i := range records {
		records[i].AgentName, records[i].SettledByName = agents[records[i].AgentID].Name, names[records[i].SettledBy]
	}
	return records, total, nil
}

// AgentPayouts reads one page of an agent's own payouts, without who marked them.
func (s *CommissionService) AgentPayouts(agentID string, page, size int) ([]PayoutRecord, int64, error) {
	records, total, err := s.payoutPage(payoutGroups(s.db).Where("agent_id = ?", agentID), page, size)
	for i := range records {
		records[i].AgentID, records[i].SettledBy = "", ""
	}
	return records, total, err
}

// CommissionSummary totals an agent's commissions: still in the guard period, settlable and not
// yet paid (clawbacks taken off), and paid so far.
type CommissionSummary struct {
	LockedMinor int64 `json:"locked_minor"`
	DueMinor    int64 `json:"due_minor"`
	PaidMinor   int64 `json:"paid_minor"`
}

// OwnerCommissionSummary is what the business board shows beside the payout queue: the commissions
// of the owner's agents still in their guard period, and the payouts marked this business month.
type OwnerCommissionSummary struct {
	LockedMinor int64 `json:"locked_minor"`
	PaidCount   int64 `json:"paid_count"`
	PaidMinor   int64 `json:"paid_minor"`
}

// OwnerSummary totals the owner's commissions for the business board by the clock.
func (s *CommissionService) OwnerSummary(ownerID string, now time.Time) (*OwnerCommissionSummary, error) {
	summary := &OwnerCommissionSummary{}
	locked, err := s.filtered(s.db.Model(&models.CommissionRecord{}).Where("agent_id IN (?)", ownedAgents(s.db, ownerID)), CommissionFilterLocked, "", now)
	if err != nil {
		return nil, err
	}
	if err := locked.Select("COALESCE(SUM(amount_minor), 0)").Scan(&summary.LockedMinor).Error; err != nil {
		return nil, err
	}
	start := monthStart(now)
	from, fromAt := instantCondition(s.db, "settled_at", ">=", start)
	to, toAt := instantCondition(s.db, "settled_at", "<", start.AddDate(0, 1, 0))
	paid := payoutGroups(s.db).Where("agent_id IN (?)", ownedAgents(s.db, ownerID)).Where(from, fromAt).Where(to, toAt)
	var row struct {
		Count int64
		Total int64
	}
	if err := s.db.Table("(?) AS payouts", paid).Select("COUNT(*) AS count, COALESCE(SUM(amount_minor), 0) AS total").Scan(&row).Error; err != nil {
		return nil, err
	}
	summary.PaidCount, summary.PaidMinor = row.Count, row.Total
	return summary, nil
}

// AgentSummary totals an agent's commissions by the clock.
func (s *CommissionService) AgentSummary(agentID string, now time.Time) (*CommissionSummary, error) {
	summary := &CommissionSummary{}
	for _, part := range []struct {
		status string
		into   *int64
	}{
		{CommissionFilterLocked, &summary.LockedMinor},
		{CommissionFilterSettlable, &summary.DueMinor},
		{CommissionFilterSettled, &summary.PaidMinor},
	} {
		query, err := s.filtered(s.db.Model(&models.CommissionRecord{}).Where("agent_id = ?", agentID), part.status, "", now)
		if err != nil {
			return nil, err
		}
		if err := query.Select("COALESCE(SUM(amount_minor), 0)").Scan(part.into).Error; err != nil {
			return nil, err
		}
	}
	return summary, nil
}
