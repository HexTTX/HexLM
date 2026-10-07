package services

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"gorm.io/gorm"
)

// Batch sources the card page filters by. A batch is the purchase its cards hang off, and its
// source is the entry the purchase came through: store orders, console orders, wholesale orders
// and the zero-amount purchases that trial issues and invite rewards create.
const (
	CardBatchSourceShop      = "shop"
	CardBatchSourceDirect    = "direct"
	CardBatchSourceWholesale = "wholesale"
	CardBatchSourceTrial     = "trial_issue"
	CardBatchSourceInApp     = "in_app"
	CardBatchSourceInvite    = "invite"
)

// cardBatchChannels maps each source the console filters by to the purchase entry behind it.
var cardBatchChannels = map[string]string{
	CardBatchSourceShop:      models.PurchaseChannelStore,
	CardBatchSourceDirect:    models.PurchaseChannelDirect,
	CardBatchSourceWholesale: models.PurchaseChannelWholesale,
	CardBatchSourceTrial:     models.PurchaseChannelIssue,
	CardBatchSourceInApp:     models.PurchaseChannelInApp,
	CardBatchSourceInvite:    models.PurchaseChannelInvite,
}

// CardBatchSourceOf names the source of a purchase entry for the console.
func CardBatchSourceOf(channel string) string {
	for source, mapped := range cardBatchChannels {
		if mapped == channel {
			return source
		}
	}
	return channel
}

// Who handled a batch: the agent it is credited to, or the operator who issued it.
const (
	CardBatchHandlerAgent    = "agent"
	CardBatchHandlerOperator = "operator"
)

var (
	// ErrCardBatchFilterInvalid rejects an unknown source or card state filter.
	ErrCardBatchFilterInvalid = errors.New("invalid card batch filter")
	// ErrCardBatchNotFound is returned for a purchase that has no cards.
	ErrCardBatchNotFound = errors.New("card batch not found")
)

// CardBatchListFilter selects a page of batches across the given lines.
type CardBatchListFilter struct {
	AppIDs []string
	// AgentID narrows the page to one agent's batches, for the agent portal: the trial cards the
	// agent issued and the wholesale cards the agent bought, whose purchases record the agent.
	AgentID  string
	Source   string
	Keyword  string
	Page     int
	PageSize int
	Now      time.Time
}

// CardBatchGrant is what each card of a batch gives. It is nil when the purchase's item cannot be
// read as a grant, such as a rebind card; the item type and code still say what was sold.
type CardBatchGrant struct {
	Kind      GrantKind `json:"kind"`
	Tier      string    `json:"tier"`
	Minutes   int64     `json:"minutes"`
	Permanent bool      `json:"permanent"`
	Coins     int64     `json:"coins"`
	Feat      string    `json:"feat"`
}

// cardBatchGrantOf reads the grant of a purchase for the console, or nil when it has none.
func cardBatchGrantOf(purchase *models.Purchase) *CardBatchGrant {
	grant, err := PurchaseGrant(purchase)
	if err != nil {
		return nil
	}
	return &CardBatchGrant{
		Kind: grant.Kind, Tier: grant.Tier, Minutes: grant.Seconds / 60, Permanent: grant.Permanent, Coins: grant.Coins,
		Feat: grant.Feat,
	}
}

// CardBatchCounts splits a batch by card state. A revoked card counts as revoked even if it was
// redeemed first, the same precedence order pages use.
type CardBatchCounts struct {
	Total    int64 `json:"total"`
	Unused   int64 `json:"unused"`
	Redeemed int64 `json:"redeemed"`
	Expired  int64 `json:"expired"`
	Revoked  int64 `json:"revoked"`
}

// CardBatch is one row of the card page. Card numbers are never part of it. OrderNo is the
// purchase's display code, the number people read out and type to confirm a batch revocation.
type CardBatch struct {
	ID          string          `json:"id"`
	AppID       string          `json:"app_id"`
	OrderNo     string          `json:"order_no"`
	Source      string          `json:"source"`
	Kind        string          `json:"kind"`
	ItemType    string          `json:"item_type"`
	ItemCode    string          `json:"item_code"`
	Grant       *CardBatchGrant `json:"grant"`
	Counts      CardBatchCounts `json:"counts"`
	ExpiresAt   *time.Time      `json:"expires_at"`
	HandlerKind string          `json:"handler_kind"`
	HandlerName string          `json:"handler_name"`
	Remark      string          `json:"remark"`
	CreatedAt   time.Time       `json:"created_at"`
	// EditionName names the edition the cards are for, empty for the main line.
	EditionName string `json:"edition_name,omitempty"`
}

// CardRedeemer is the identity that redeemed a card, with what the console needs to name it.
type CardRedeemer = IdentitySummary

// CardBatchCard is one card of a batch. Index counts from one in a stable order, so the admin
// can tell cards apart without their numbers.
type CardBatchCard struct {
	ID         string        `json:"id"`
	Index      int           `json:"index"`
	State      string        `json:"state"`
	ExpiresAt  time.Time     `json:"expires_at"`
	RedeemedAt *time.Time    `json:"redeemed_at"`
	RevokedAt  *time.Time    `json:"revoked_at"`
	RedeemedBy *CardRedeemer `json:"redeemed_by"`
}

// CardLookup is a card found by its number, with the batch it belongs to.
type CardLookup struct {
	Card  CardBatchCard `json:"card"`
	Batch CardBatch     `json:"batch"`
}

// CardBatchAdminService reads cards by batch for the owner's card page.
type CardBatchAdminService struct {
	db *gorm.DB
}

// NewCardBatchAdminService creates the service. A DB may be injected for tests.
func NewCardBatchAdminService(db ...*gorm.DB) *CardBatchAdminService {
	return &CardBatchAdminService{db: selectServiceDB(db...)}
}

// WithContext returns a service whose database work honors ctx.
func (s *CardBatchAdminService) WithContext(ctx context.Context) *CardBatchAdminService {
	if ctx == nil {
		return s
	}
	return &CardBatchAdminService{db: s.db.WithContext(ctx)}
}

// List returns one page of batches, newest first, with the total that matches.
func (s *CardBatchAdminService) List(filter CardBatchListFilter) ([]CardBatch, int64, error) {
	if len(filter.AppIDs) == 0 {
		return []CardBatch{}, 0, nil
	}
	if filter.Now.IsZero() {
		filter.Now = time.Now()
	}
	query := s.db.Model(&models.Purchase{}).
		Where("app_id IN ?", filter.AppIDs).
		Where("purchase_id IN (?)", s.db.Model(&models.RedeemCode{}).Select("purchase_id").Where("app_id IN ?", filter.AppIDs))
	if filter.AgentID != "" {
		query = query.Where("(sold_by_agent_id = ? OR buyer_agent_id = ?)", filter.AgentID, filter.AgentID)
	}
	if source := filter.Source; source != "" && source != "all" {
		channel, ok := cardBatchChannels[source]
		if !ok {
			return nil, 0, ErrCardBatchFilterInvalid
		}
		query = query.Where("channel = ?", channel)
	}
	if keyword := strings.TrimSpace(filter.Keyword); keyword != "" {
		like := "%" + kit.SanitizeSearchKeyword(keyword) + "%"
		query = query.Where("(display_code LIKE ? OR note LIKE ?)", like, like)
	}
	var total int64
	if err := query.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	page, pageSize := filter.Page, filter.PageSize
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	var purchases []models.Purchase
	if err := query.Order("purchased_at DESC, purchase_id").Offset((page - 1) * pageSize).Limit(pageSize).Find(&purchases).Error; err != nil {
		return nil, 0, err
	}
	batches, err := s.buildBatches(purchases, filter.Now)
	if err != nil {
		return nil, 0, err
	}
	return batches, total, nil
}

// StateCounts counts the cards of the given lines by state, with the precedence the batches use.
// A non-empty agentID counts only the agent's own batches.
func (s *CardBatchAdminService) StateCounts(appIDs []string, agentID string, now time.Time) (CardBatchCounts, error) {
	if len(appIDs) == 0 {
		return CardBatchCounts{}, nil
	}
	scope := s.db.Model(&models.RedeemCode{}).Where("app_id IN ?", appIDs)
	if agentID != "" {
		scope = agentRedeemCodesQuery(s.db, appIDs, agentID)
	}
	var row cardBatchCountRow
	if err := scope.Select(`COUNT(*) AS total,
			COALESCE(SUM(CASE WHEN revoked_at IS NULL AND redeemed_at IS NOT NULL THEN 1 ELSE 0 END), 0) AS redeemed,
			COALESCE(SUM(CASE WHEN revoked_at IS NULL AND redeemed_at IS NULL AND expires_at <= ? THEN 1 ELSE 0 END), 0) AS expired,
			COALESCE(SUM(CASE WHEN revoked_at IS NOT NULL THEN 1 ELSE 0 END), 0) AS revoked`, now).
		Scan(&row).Error; err != nil {
		return CardBatchCounts{}, err
	}
	return CardBatchCounts{
		Total: row.Total, Redeemed: row.Redeemed, Expired: row.Expired, Revoked: row.Revoked,
		Unused: row.Total - row.Redeemed - row.Expired - row.Revoked,
	}, nil
}

// AppIDOf returns the line of the batch in the path, so the caller can check ownership first.
func (s *CardBatchAdminService) AppIDOf(batchID string) (string, error) {
	var card models.RedeemCode
	err := s.db.Select("app_id").Where("purchase_id = ?", batchID).Take(&card).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", ErrCardBatchNotFound
	}
	if err != nil {
		return "", err
	}
	return card.AppID, nil
}

// AgentBatchAppID returns the line of a batch that belongs to the agent on one of appIDs. Anyone
// else's batch, one on a line the agent may not see included, reads as ErrCardBatchNotFound, so the
// agent cannot tell another batch from a missing one.
func (s *CardBatchAdminService) AgentBatchAppID(agentID string, appIDs []string, batchID string) (string, error) {
	if agentID == "" || len(appIDs) == 0 || batchID == "" {
		return "", ErrCardBatchNotFound
	}
	var card models.RedeemCode
	err := agentRedeemCodesQuery(s.db, appIDs, agentID).Select("app_id").Where("purchase_id = ?", batchID).Take(&card).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", ErrCardBatchNotFound
	}
	if err != nil {
		return "", err
	}
	return card.AppID, nil
}

// Batch returns one batch of a line.
func (s *CardBatchAdminService) Batch(appID, batchID string, now time.Time) (*CardBatch, error) {
	var purchase models.Purchase
	err := s.db.Where("app_id = ? AND purchase_id = ?", appID, batchID).Take(&purchase).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrCardBatchNotFound
	}
	if err != nil {
		return nil, err
	}
	batches, err := s.buildBatches([]models.Purchase{purchase}, now)
	if err != nil {
		return nil, err
	}
	if len(batches) == 0 || batches[0].Counts.Total == 0 {
		return nil, ErrCardBatchNotFound
	}
	return &batches[0], nil
}

// Cards lists the cards of one batch, optionally only those in one state.
func (s *CardBatchAdminService) Cards(appID, batchID, state string, now time.Time) ([]CardBatchCard, error) {
	switch state {
	case "", "all", RedeemCodeStateUnused, RedeemCodeStateRedeemed, RedeemCodeStateExpired, RedeemCodeStateRevoked:
	default:
		return nil, ErrCardBatchFilterInvalid
	}
	var codes []models.RedeemCode
	if err := s.db.Where("app_id = ? AND purchase_id = ?", appID, batchID).
		Order("created_at, redeem_code_id").Find(&codes).Error; err != nil {
		return nil, err
	}
	if len(codes) == 0 {
		return nil, ErrCardBatchNotFound
	}
	redeemers, err := s.redeemers(codes)
	if err != nil {
		return nil, err
	}
	cards := make([]CardBatchCard, 0, len(codes))
	for index := range codes {
		card := batchCard(&codes[index], index+1, redeemers, now)
		if state == "" || state == "all" || card.State == state {
			cards = append(cards, card)
		}
	}
	return cards, nil
}

// LookupByCode finds a card by its number among the given lines.
func (s *CardBatchAdminService) LookupByCode(appIDs []string, code string, now time.Time) (*CardLookup, error) {
	return s.lookupByCode(appIDs, "", code, now)
}

// AgentLookupByCode finds a card by its number among the agent's own batches only; any other card
// reads as ErrRedeemCodeNotFound.
func (s *CardBatchAdminService) AgentLookupByCode(agentID string, appIDs []string, code string, now time.Time) (*CardLookup, error) {
	if agentID == "" {
		return nil, ErrRedeemCodeNotFound
	}
	return s.lookupByCode(appIDs, agentID, code, now)
}

func (s *CardBatchAdminService) lookupByCode(appIDs []string, agentID, code string, now time.Time) (*CardLookup, error) {
	hash, err := kit.HashCardCode(code)
	if err != nil || len(appIDs) == 0 {
		return nil, ErrRedeemCodeNotFound
	}
	scope := s.db.Model(&models.RedeemCode{}).Where("app_id IN ?", appIDs)
	if agentID != "" {
		scope = agentRedeemCodesQuery(s.db, appIDs, agentID)
	}
	var card models.RedeemCode
	err = scope.Where("code_hash = ?", hash).Take(&card).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrRedeemCodeNotFound
	}
	if err != nil {
		return nil, err
	}
	var ids []string
	if err := s.db.Model(&models.RedeemCode{}).Where("app_id = ? AND purchase_id = ?", card.AppID, card.PurchaseID).
		Order("created_at, redeem_code_id").Pluck("redeem_code_id", &ids).Error; err != nil {
		return nil, err
	}
	index := 0
	for position, id := range ids {
		if id == card.RedeemCodeID {
			index = position + 1
			break
		}
	}
	redeemers, err := s.redeemers([]models.RedeemCode{card})
	if err != nil {
		return nil, err
	}
	batch, err := s.Batch(card.AppID, card.PurchaseID, now)
	if err != nil {
		return nil, err
	}
	return &CardLookup{Card: batchCard(&card, index, redeemers, now), Batch: *batch}, nil
}

func batchCard(code *models.RedeemCode, index int, redeemers map[string]*CardRedeemer, now time.Time) CardBatchCard {
	card := CardBatchCard{
		ID: code.RedeemCodeID, Index: index, State: RedeemCodeState(code, now), ExpiresAt: code.ExpiresAt,
		RedeemedAt: code.RedeemedAt, RevokedAt: code.RevokedAt,
	}
	if code.RedeemedByEndUserID != nil {
		card.RedeemedBy = redeemers[*code.RedeemedByEndUserID]
	}
	return card
}

// redeemers loads the identities that redeemed the given cards. An identity erased since is
// already unlinked from its cards, so every linked ID resolves.
func (s *CardBatchAdminService) redeemers(codes []models.RedeemCode) (map[string]*CardRedeemer, error) {
	ids := make([]string, 0, len(codes))
	for _, code := range codes {
		if code.RedeemedByEndUserID != nil {
			ids = append(ids, *code.RedeemedByEndUserID)
		}
	}
	return loadIdentitySummaries(s.db, ids)
}

type cardBatchCountRow struct {
	PurchaseID string
	Total      int64
	Redeemed   int64
	Expired    int64
	Revoked    int64
}

type cardBatchDeadlineRow struct {
	PurchaseID string
	Kind       string
	ExpiresAt  time.Time
}

// buildBatches adds card counts, deadlines, grants and handlers to the purchases, keeping their
// order.
func (s *CardBatchAdminService) buildBatches(purchases []models.Purchase, now time.Time) ([]CardBatch, error) {
	batches := make([]CardBatch, 0, len(purchases))
	if len(purchases) == 0 {
		return batches, nil
	}
	ids := make([]string, len(purchases))
	for i := range purchases {
		ids[i] = purchases[i].PurchaseID
	}
	var counts []cardBatchCountRow
	if err := s.db.Model(&models.RedeemCode{}).
		Select(`purchase_id, COUNT(*) AS total,
			SUM(CASE WHEN revoked_at IS NULL AND redeemed_at IS NOT NULL THEN 1 ELSE 0 END) AS redeemed,
			SUM(CASE WHEN revoked_at IS NULL AND redeemed_at IS NULL AND expires_at <= ? THEN 1 ELSE 0 END) AS expired,
			SUM(CASE WHEN revoked_at IS NOT NULL THEN 1 ELSE 0 END) AS revoked`, now).
		Where("purchase_id IN ?", ids).Group("purchase_id").Scan(&counts).Error; err != nil {
		return nil, err
	}
	// Cards of one batch are minted together, so a batch normally has one kind and one deadline;
	// grouping on the plain columns keeps their types across drivers.
	var deadlines []cardBatchDeadlineRow
	if err := s.db.Model(&models.RedeemCode{}).Select("purchase_id, kind, expires_at").
		Where("purchase_id IN ?", ids).Group("purchase_id, kind, expires_at").Scan(&deadlines).Error; err != nil {
		return nil, err
	}
	countByID := make(map[string]cardBatchCountRow, len(counts))
	for _, row := range counts {
		countByID[row.PurchaseID] = row
	}
	kindByID := map[string]string{}
	deadlineByID := map[string]time.Time{}
	for _, row := range deadlines {
		if row.ExpiresAt.After(deadlineByID[row.PurchaseID]) {
			deadlineByID[row.PurchaseID] = row.ExpiresAt
		}
		if kindByID[row.PurchaseID] == "" || row.Kind == models.RedeemCodeKindPaid {
			kindByID[row.PurchaseID] = row.Kind
		}
	}
	handlers, err := s.batchHandlers(purchases)
	if err != nil {
		return nil, err
	}
	editionNames, err := s.batchEditionNames(purchases)
	if err != nil {
		return nil, err
	}
	for i := range purchases {
		purchase := &purchases[i]
		row := countByID[purchase.PurchaseID]
		batch := CardBatch{
			ID: purchase.PurchaseID, AppID: purchase.AppID, OrderNo: purchase.DisplayCode,
			Source: CardBatchSourceOf(purchase.Channel), Kind: kindByID[purchase.PurchaseID],
			ItemType: purchase.ItemType, ItemCode: purchase.ItemCode, Grant: cardBatchGrantOf(purchase),
			Counts: CardBatchCounts{
				Total: row.Total, Redeemed: row.Redeemed, Expired: row.Expired, Revoked: row.Revoked,
				Unused: row.Total - row.Redeemed - row.Expired - row.Revoked,
			},
			Remark: purchase.Note, CreatedAt: purchase.PurchasedAt,
		}
		if purchase.EditionID != nil {
			batch.EditionName = editionNames[*purchase.EditionID]
		}
		if deadline, ok := deadlineByID[purchase.PurchaseID]; ok {
			batch.ExpiresAt = &deadline
		}
		if handler, ok := handlers[purchase.PurchaseID]; ok {
			batch.HandlerKind, batch.HandlerName = handler[0], handler[1]
		}
		batches = append(batches, batch)
	}
	return batches, nil
}

// batchHandlers names who handled each batch: the agent a purchase is credited to, as seller or as
// wholesale buyer, otherwise the console account that made it. Store purchases have neither.
func (s *CardBatchAdminService) batchHandlers(purchases []models.Purchase) (map[string][2]string, error) {
	agentIDs := []string{}
	accountIDs := []string{}
	for i := range purchases {
		if agentID := purchaseAgentID(&purchases[i]); agentID != "" {
			agentIDs = append(agentIDs, agentID)
		} else if purchases[i].CreatedBy != "" {
			accountIDs = append(accountIDs, purchases[i].CreatedBy)
		}
	}
	agentNames := map[string]string{}
	if len(agentIDs) > 0 {
		var agents []models.Agent
		if err := s.db.Unscoped().Select("agent_id", "name").Where("agent_id IN ?", agentIDs).Find(&agents).Error; err != nil {
			return nil, err
		}
		for _, agent := range agents {
			agentNames[agent.AgentID] = agent.Name
		}
	}
	accountNames := map[string]string{}
	if len(accountIDs) > 0 {
		var users []models.User
		if err := s.db.Unscoped().Select("user_id", "username").Where("user_id IN ?", accountIDs).Find(&users).Error; err != nil {
			return nil, err
		}
		for _, user := range users {
			accountNames[user.UserID] = user.Username
		}
	}
	handlers := map[string][2]string{}
	for i := range purchases {
		purchase := &purchases[i]
		if agentID := purchaseAgentID(purchase); agentID != "" {
			handlers[purchase.PurchaseID] = [2]string{CardBatchHandlerAgent, agentNames[agentID]}
		} else if purchase.CreatedBy != "" {
			handlers[purchase.PurchaseID] = [2]string{CardBatchHandlerOperator, accountNames[purchase.CreatedBy]}
		}
	}
	return handlers, nil
}

// purchaseAgentID is the agent a purchase is credited to: its seller, or the wholesale buyer.
func purchaseAgentID(purchase *models.Purchase) string {
	switch {
	case purchase.SoldByAgentID != nil && *purchase.SoldByAgentID != "":
		return *purchase.SoldByAgentID
	case purchase.BuyerAgentID != nil && *purchase.BuyerAgentID != "":
		return *purchase.BuyerAgentID
	}
	return ""
}

// OwnerAppIDs lists the lines an administrator owns, for a list or lookup that spans all of them.
func (s *CardBatchAdminService) OwnerAppIDs(userID string) ([]string, error) {
	appIDs := []string{}
	err := s.db.Model(&models.App{}).Where("user_id = ?", userID).Pluck("app_id", &appIDs).Error
	sort.Strings(appIDs)
	return appIDs, err
}

// batchEditionNames names the editions the batches were bought for, by ID.
func (s *CardBatchAdminService) batchEditionNames(purchases []models.Purchase) (map[string]string, error) {
	ids := []string{}
	for _, purchase := range purchases {
		if purchase.EditionID != nil && *purchase.EditionID != "" {
			ids = append(ids, *purchase.EditionID)
		}
	}
	names := map[string]string{}
	if len(ids) == 0 {
		return names, nil
	}
	var editions []models.Edition
	if err := s.db.Select("edition_id", "name").Where("edition_id IN ?", ids).Find(&editions).Error; err != nil {
		return nil, err
	}
	for _, edition := range editions {
		names[edition.EditionID] = edition.Name
	}
	return names, nil
}
