package services

import (
	"cmp"
	"errors"
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"gorm.io/gorm"
)

const (
	refundPageSizeDefault = 15
	refundPageSizeMax     = 100
)

// ErrRefundFilterInvalid is returned for a status group the refund list does not know.
var ErrRefundFilterInvalid = errors.New("refund filter invalid")

// refundStatusGroups are the refund page's status segments; ended covers both final states.
var refundStatusGroups = map[string][]string{
	"pending":   {models.RefundAskPending},
	"refunding": {models.RefundAskRefunding},
	"failed":    {models.RefundAskFailed},
	"ended":     {models.RefundAskRefunded, models.RefundAskRejected},
}

// RefundFilter narrows the refund page: a status group, a search over the ask's and the order's
// display codes, and one line.
type RefundFilter struct {
	Status, Query, AppID string
	Page, PageSize       int
}

// RefundCounts are the segment counts the refund page shows: asks waiting for the owner and
// refunds that failed.
type RefundCounts struct {
	Pending int64 `json:"pending"`
	Failed  int64 `json:"failed"`
}

// RefundView is one refund ask with the order it refunds, as the refund page shows it.
type RefundView struct {
	AskID          string     `json:"ask_id"`
	DisplayCode    string     `json:"display_code"`
	Origin         string     `json:"origin"`
	Status         string     `json:"status"`
	Reason         string     `json:"reason"`
	Verdict        string     `json:"verdict"`
	SubmittedAt    time.Time  `json:"submitted_at"`
	CreatedByName  string     `json:"created_by_name"`
	ReviewedByName string     `json:"reviewed_by_name"`
	ReviewedAt     *time.Time `json:"reviewed_at"`
	OutRefundNo    string     `json:"out_refund_no"`
	FailReason     string     `json:"fail_reason"`
	ResolvedAt     *time.Time `json:"resolved_at"`
	ReclaimedAt    *time.Time `json:"reclaimed_at"`
	PayCaseID      string     `json:"pay_case_id"`

	PurchaseID     string           `json:"purchase_id"`
	OrderCode      string           `json:"order_code"`
	AppID          string           `json:"app_id"`
	AppName        string           `json:"app_name"`
	Channel        string           `json:"channel"`
	ItemType       string           `json:"item_type"`
	ItemWords      string           `json:"item_words"`
	AmountMinor    int64            `json:"amount_minor"`
	Currency       string           `json:"currency"`
	PayChannel     string           `json:"pay_channel"`
	Wallet         string           `json:"wallet"`
	PaidAt         *time.Time       `json:"paid_at"`
	PurchaseStatus string           `json:"purchase_status"`
	Buyer          *IdentitySummary `json:"buyer"`
	CardTotal      int64            `json:"card_total"`
	CardRedeemed   int64            `json:"card_redeemed"`
}

// RefundCandidate is an order found by its number on the refund page, with whether it can be
// refunded from there and, when not, why.
type RefundCandidate struct {
	PurchaseID  string     `json:"purchase_id"`
	OrderCode   string     `json:"order_code"`
	AppName     string     `json:"app_name"`
	Channel     string     `json:"channel"`
	ItemWords   string     `json:"item_words"`
	AmountMinor int64      `json:"amount_minor"`
	PaidAt      *time.Time `json:"paid_at"`
	CanRefund   bool       `json:"can_refund"`
	Block       string     `json:"block"`
	// The ask already under way for the order, when that is why it cannot start another.
	OpenAskID string `json:"open_ask_id"`
}

// ownerLines is the subquery of the owner's lines.
func ownerLines(db *gorm.DB, ownerID string) *gorm.DB {
	return db.Model(&models.App{}).Select("app_id").Where("user_id = ?", ownerID)
}

// List returns one page of the owner's refund asks, newest first, the total that match and the
// segment counts on the same line filter.
func (s *RefundService) List(ownerID string, filter RefundFilter) ([]RefundView, int64, RefundCounts, error) {
	var counts RefundCounts
	statuses, ok := refundStatusGroups[filter.Status]
	if filter.Status != "" && !ok {
		return nil, 0, counts, ErrRefundFilterInvalid
	}
	base := func() *gorm.DB {
		query := s.db.Model(&models.RefundAsk{}).Where("app_id IN (?)", ownerLines(s.db, ownerID))
		if filter.AppID != "" {
			query = query.Where("app_id = ?", filter.AppID)
		}
		return query
	}
	if err := base().Where("status = ?", models.RefundAskPending).Count(&counts.Pending).Error; err != nil {
		return nil, 0, counts, err
	}
	if err := base().Where("status = ?", models.RefundAskFailed).Count(&counts.Failed).Error; err != nil {
		return nil, 0, counts, err
	}
	query := base()
	if len(statuses) > 0 {
		query = query.Where("status IN ?", statuses)
	}
	if keyword := kit.SanitizeSearchKeyword(filter.Query); keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where("display_code LIKE ? OR purchase_id IN (?)", like,
			s.db.Model(&models.Purchase{}).Select("purchase_id").Where("display_code LIKE ?", like))
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, counts, err
	}
	size := filter.PageSize
	if size <= 0 {
		size = refundPageSizeDefault
	}
	size = min(size, refundPageSizeMax)
	page := max(filter.Page, 1)
	var asks []models.RefundAsk
	if err := query.Order("submitted_at DESC, ask_id DESC").Limit(size).Offset((page - 1) * size).Find(&asks).Error; err != nil {
		return nil, 0, counts, err
	}
	views, err := s.views(asks)
	return views, total, counts, err
}

// View returns one of the owner's asks.
func (s *RefundService) View(ownerID, askID string) (*RefundView, error) {
	var ask models.RefundAsk
	err := s.db.Where("ask_id = ? AND app_id IN (?)", askID, ownerLines(s.db, ownerID)).Take(&ask).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrRefundAskNotFound
	}
	if err != nil {
		return nil, err
	}
	views, err := s.views([]models.RefundAsk{ask})
	if err != nil {
		return nil, err
	}
	return &views[0], nil
}

// Orders finds the owner's orders with this order number on any line (order numbers may collide)
// and says whether each can be refunded from the refund page.
func (s *RefundService) Orders(ownerID, orderCode string) ([]RefundCandidate, error) {
	orderCode = strings.TrimSpace(orderCode)
	candidates := []RefundCandidate{}
	if orderCode == "" {
		return candidates, nil
	}
	var purchases []models.Purchase
	if err := s.db.Where("display_code = ? AND app_id IN (?)", orderCode, ownerLines(s.db, ownerID)).
		Order("purchased_at DESC").Limit(20).Find(&purchases).Error; err != nil {
		return nil, err
	}
	for i := range purchases {
		purchase := &purchases[i]
		words, err := PurchaseItemWords(s.db, purchase)
		if err != nil {
			return nil, err
		}
		candidate := RefundCandidate{
			PurchaseID: purchase.PurchaseID, OrderCode: purchase.DisplayCode, AppName: lineNameOf(s.db, purchase.AppID),
			Channel: purchase.Channel, ItemWords: words, AmountMinor: purchase.AmountMinor, PaidAt: purchase.PaidAt,
		}
		block := refundableBlock(purchase)
		if block == "" {
			var open models.RefundAsk
			err := s.db.Select("ask_id").Where("purchase_id = ? AND status IN ?", purchase.PurchaseID, refundUnderWay).Take(&open).Error
			switch {
			case err == nil:
				block, candidate.OpenAskID = RefundBlockUnderWay, open.AskID
			case !errors.Is(err, gorm.ErrRecordNotFound):
				return nil, err
			}
		}
		candidate.CanRefund, candidate.Block = block == "", string(block)
		candidates = append(candidates, candidate)
	}
	return candidates, nil
}

// views joins asks with their orders, lines, configs, buyers, cards and the accounts involved.
func (s *RefundService) views(asks []models.RefundAsk) ([]RefundView, error) {
	views := make([]RefundView, 0, len(asks))
	if len(asks) == 0 {
		return views, nil
	}
	purchaseIDs, userIDs := make([]string, 0, len(asks)), []string{}
	for _, ask := range asks {
		purchaseIDs = append(purchaseIDs, ask.PurchaseID)
		userIDs = append(userIDs, ask.CreatedBy, ask.ReviewedBy)
	}
	purchases := map[string]*models.Purchase{}
	var foundPurchases []models.Purchase
	if err := s.db.Where("purchase_id IN ?", purchaseIDs).Find(&foundPurchases).Error; err != nil {
		return nil, err
	}
	merchantIDs, buyerIDs, appIDs := []string{}, []string{}, []string{}
	for i := range foundPurchases {
		purchase := &foundPurchases[i]
		purchases[purchase.PurchaseID] = purchase
		appIDs = append(appIDs, purchase.AppID)
		if purchase.MerchantConfigID != nil {
			merchantIDs = append(merchantIDs, *purchase.MerchantConfigID)
		}
		if purchase.Channel != models.PurchaseChannelStore && purchase.EndUserID != nil {
			buyerIDs = append(buyerIDs, *purchase.EndUserID)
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
	var foundUsers []models.User
	if err := s.db.Unscoped().Select("user_id", "username", "display_name").Where("user_id IN ?", userIDs).Find(&foundUsers).Error; err != nil {
		return nil, err
	}
	for _, user := range foundUsers {
		users[user.UserID] = cmp.Or(strings.TrimSpace(user.DisplayName), user.Username)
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
	for _, ask := range asks {
		view := RefundView{
			AskID: ask.AskID, DisplayCode: ask.DisplayCode, Origin: ask.Origin, Status: ask.Status, Reason: ask.Reason, Verdict: ask.Verdict,
			SubmittedAt: ask.SubmittedAt, CreatedByName: users[ask.CreatedBy], ReviewedByName: users[ask.ReviewedBy], ReviewedAt: ask.ReviewedAt,
			FailReason: ask.FailReason, ResolvedAt: ask.ResolvedAt, ReclaimedAt: ask.ReclaimedAt, PurchaseID: ask.PurchaseID, AppID: ask.AppID,
			AppName: apps[ask.AppID],
		}
		if ask.OutRefundNo != nil {
			view.OutRefundNo = *ask.OutRefundNo
		}
		if ask.PayCaseID != nil {
			view.PayCaseID = *ask.PayCaseID
		}
		if purchase, ok := purchases[ask.PurchaseID]; ok {
			words, err := PurchaseItemWords(s.db, purchase)
			if err != nil {
				return nil, err
			}
			view.OrderCode, view.Channel, view.ItemType, view.ItemWords = purchase.DisplayCode, purchase.Channel, purchase.ItemType, words
			view.AmountMinor, view.Currency, view.PaidAt, view.PurchaseStatus = purchase.AmountMinor, purchase.Currency, purchase.PaidAt, purchase.Status
			if purchase.MerchantConfigID != nil {
				merchant := merchants[*purchase.MerchantConfigID]
				view.PayChannel, view.Wallet = merchant.PayChannel, merchant.Wallet
			}
			if purchase.Channel != models.PurchaseChannelStore && purchase.EndUserID != nil {
				view.Buyer = buyers[*purchase.EndUserID]
			}
			view.CardTotal, view.CardRedeemed = cards[ask.PurchaseID].Total, cards[ask.PurchaseID].Redeemed
		}
		views = append(views, view)
	}
	return views, nil
}
