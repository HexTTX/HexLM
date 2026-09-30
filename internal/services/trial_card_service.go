package services

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"hexlm/config"
	"hexlm/database/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	// ErrTrialCapReached is returned when issuing would put more live trial cards out than a line
	// may hold at once.
	ErrTrialCapReached = errors.New("trial card cap reached")
	// ErrTrialIssueInvalid rejects an issue request without a known line, a count or a usable grant.
	ErrTrialIssueInvalid = errors.New("invalid trial card request")
	// ErrTrialPermanent rejects a trial card that would grant permanent time: free cards expire.
	ErrTrialPermanent = errors.New("trial cards do not grant permanent time")
	// ErrTrialGrantMismatch rejects a grant on the other billing axis than the line's: a timed
	// line gets time, a coin line gets coins.
	ErrTrialGrantMismatch = errors.New("trial card grant does not match the line billing mode")
)

const maxTrialRemarkLength = 255

// IssueTrialCardsInput asks for Count trial cards that each grant ItemCode. Every free grant goes
// through here, whether it wins a prospect or compensates an existing user, so the trial cap sees
// all of them. AgentID is set when an agent issues, to credit the conversion to them.
type IssueTrialCardsInput struct {
	AppID        string
	ItemCode     string
	Count        int
	Remark       string
	AgentID      string
	OperatorID   string
	OperatorName string
	OperatorType string
	Now          time.Time
}

// TrialCardIssue is the zero-amount order that batches the cards, and the cards with their
// numbers, which are shown in this response only.
type TrialCardIssue struct {
	Order models.Order
	Cards []MintedCard
}

// TrialCardAllowance is how many trial cards of a line are live against its cap, and what the
// line's trial cards grant.
type TrialCardAllowance struct {
	// Live is every free grant still out on the line: Cards live trial cards and Gifts sign-up
	// gifts still being used. The cap bounds the sum.
	Live      int64
	Cards     int64
	Gifts     int64
	Cap       int
	GrantKind GrantKind
}

// TrialCardService issues free trial cards under the per-line cap.
type TrialCardService struct {
	db *gorm.DB
}

// NewTrialCardService creates a trial card issuer. A DB may be injected for tests.
func NewTrialCardService(db ...*gorm.DB) *TrialCardService {
	return &TrialCardService{db: selectServiceDB(db...)}
}

// WithContext returns a service whose database work honors ctx.
func (s *TrialCardService) WithContext(ctx context.Context) *TrialCardService {
	if ctx == nil {
		return s
	}
	return &TrialCardService{db: s.db.WithContext(ctx)}
}

// Allowance reports the live trial cards of a line, its cap and the grant its cards carry.
func (s *TrialCardService) Allowance(appID string, now time.Time) (*TrialCardAllowance, error) {
	var app models.App
	err := s.db.Select("app_id", "billing_mode").Where("app_id = ?", appID).Take(&app).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, fmt.Errorf("%w: unknown line", ErrTrialIssueInvalid)
	}
	if err != nil {
		return nil, err
	}
	cards, err := countLiveTrialCardsInTx(s.db, appID, now)
	if err != nil {
		return nil, err
	}
	gifts, err := countLiveGiftsInTx(s.db, appID, now)
	if err != nil {
		return nil, err
	}
	return &TrialCardAllowance{Live: cards + gifts, Cards: cards, Gifts: gifts, Cap: config.GetTrialCap(), GrantKind: TrialGrantKind(app.BillingMode)}, nil
}

// Issue creates the zero-amount order and mints the cards in one transaction. The line row is
// locked while counting, so concurrent issues on one line cannot pass the cap together.
func (s *TrialCardService) Issue(input IssueTrialCardsInput) (*TrialCardIssue, error) {
	grant, err := ParseItemCode(input.ItemCode)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrTrialIssueInvalid, err)
	}
	if grant.Permanent {
		return nil, fmt.Errorf("%w: %w", ErrTrialIssueInvalid, ErrTrialPermanent)
	}
	if strings.TrimSpace(input.AppID) == "" || input.Count < 1 || input.Count > maxMintCount {
		return nil, fmt.Errorf("%w: need a line and 1-%d cards", ErrTrialIssueInvalid, maxMintCount)
	}
	if utf8.RuneCountInString(input.Remark) > maxTrialRemarkLength {
		return nil, fmt.Errorf("%w: remark is longer than %d characters", ErrTrialIssueInvalid, maxTrialRemarkLength)
	}
	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}
	order := trialIssueOrder(input, grant, now)

	issue := &TrialCardIssue{}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		var app models.App
		lookup := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("app_id", "billing_mode").Where("app_id = ?", input.AppID).Take(&app)
		if errors.Is(lookup.Error, gorm.ErrRecordNotFound) {
			return fmt.Errorf("%w: unknown line", ErrTrialIssueInvalid)
		}
		if lookup.Error != nil {
			return lookup.Error
		}
		if TrialGrantKind(app.BillingMode) != grant.Kind {
			return fmt.Errorf("%w: %w", ErrTrialIssueInvalid, ErrTrialGrantMismatch)
		}
		liveCards, err := countLiveTrialCardsInTx(tx, input.AppID, now)
		if err != nil {
			return err
		}
		liveGifts, err := countLiveGiftsInTx(tx, input.AppID, now)
		if err != nil {
			return err
		}
		if live, limit := liveCards+liveGifts, config.GetTrialCap(); live+int64(input.Count) > int64(limit) {
			return fmt.Errorf("%w: %d of %d live", ErrTrialCapReached, live, limit)
		}
		if err := tx.Create(&order).Error; err != nil {
			return err
		}
		cards, err := mintRedeemCodesInTx(tx, MintInput{
			AppID: input.AppID, PurchaseID: order.OrderID, Kind: models.RedeemCodeKindTrial, Count: input.Count,
			ExpiresAt: RedeemDeadline(models.RedeemCodeKindTrial, now), Now: now,
		})
		if err != nil {
			return err
		}
		issue.Order, issue.Cards = order, cards
		return tx.Create(&models.OrderAuditLog{
			OrderID: order.OrderID, OrderNo: order.OrderNo, Action: models.OrderAuditDelivered,
			Detail: fmt.Sprintf("发放试用卡 %d 张", input.Count), AfterStatus: models.OrderStatusDelivered,
			OperatorID: input.OperatorID, OperatorName: input.OperatorName, OperatorType: input.OperatorType,
			Source: models.OrderSourceTrialIssue, AppID: input.AppID,
		}).Error
	})
	if err != nil {
		return nil, err
	}
	return issue, nil
}

// TrialGrantKind is the grant a line's trial cards carry: coins on a coin line, time otherwise.
func TrialGrantKind(billingMode string) GrantKind {
	if billingMode == models.BillingModePoints {
		return GrantCoin
	}
	return GrantTime
}

// trialIssueOrder writes the grant into the order's product snapshot, where the order grant
// resolver reads it back. The order never goes through payment: it is fulfilled on creation.
func trialIssueOrder(input IssueTrialCardsInput, grant Grant, now time.Time) models.Order {
	order := models.Order{
		AppID: input.AppID, ProductName: "试用卡 " + strings.TrimSpace(input.ItemCode),
		Quantity: float64(input.Count), Status: models.OrderStatusDelivered, DeliveredAt: &now,
		Source: models.OrderSourceTrialIssue, Remark: input.Remark,
	}
	switch {
	case grant.Kind == GrantTime && grant.Permanent:
		order.ProductType, order.IsPermanent = models.ProductTypeTime, true
	case grant.Kind == GrantTime:
		order.ProductType, order.TimeValue = models.ProductTypeTime, int(grant.Seconds/60)
	default:
		order.ProductType, order.PointsValue = models.ProductTypePoints, int(grant.Coins)
	}
	if agentID := strings.TrimSpace(input.AgentID); agentID != "" {
		order.AgentID = &agentID
	}
	return order
}
