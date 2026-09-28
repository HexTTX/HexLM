package services

import (
	"context"
	"errors"
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Supply orders no longer carry card numbers. A processed supply order is shown by the batch its
// cards form (the wholesale order that shares its number) and how many cards stand in each state;
// the agent who bought them fetches the numbers that can still be redeemed, and every fetch is
// recorded for the owner.

// ErrSupplyOrderNotMinted is returned when card numbers are asked of a supply order whose cards
// were never minted, because it was not processed.
var ErrSupplyOrderNotMinted = errors.New("supply order has no minted cards")

// SupplyOrderBatch is the batch a processed supply order minted, with its cards counted by state.
type SupplyOrderBatch struct {
	BatchID string          `json:"batch_id"`
	Counts  CardBatchCounts `json:"counts"`
}

// SupplyOrderCodes are the card numbers of a supply order that can still be redeemed.
type SupplyOrderCodes struct {
	BatchID string   `json:"batch_id"`
	Codes   []string `json:"codes"`
}

// CardFetchInput names who fetched the numbers of a supply order, for the fetch record.
type CardFetchInput struct {
	AgentID   string
	AgentName string
	IP        string
	Now       time.Time
}

// supplyOrderBatches finds the batch of each processed supply order, keyed by order number. An
// order that was never processed has none.
func supplyOrderBatches(db *gorm.DB, orders []models.SupplyOrder, now time.Time) (map[string]SupplyOrderBatch, error) {
	batches := make(map[string]SupplyOrderBatch, len(orders))
	orderNos := make([]string, 0, len(orders))
	for _, order := range orders {
		if order.Status == models.SupplyOrderStatusCompleted {
			orderNos = append(orderNos, order.OrderNo)
		}
	}
	if len(orderNos) == 0 {
		return batches, nil
	}
	var wholesale []models.Order
	if err := db.Where("source = ? AND order_no IN ?", models.OrderSourceWholesale, orderNos).Find(&wholesale).Error; err != nil {
		return nil, err
	}
	built, err := NewCardBatchAdminService(db).buildBatches(wholesale, now)
	if err != nil {
		return nil, err
	}
	for _, batch := range built {
		if batch.Counts.Total > 0 {
			batches[batch.OrderNo] = SupplyOrderBatch{BatchID: batch.ID, Counts: batch.Counts}
		}
	}
	return batches, nil
}

// Batches finds the batch of each processed supply order, keyed by order number.
func (s *AdminSupplyOrderService) Batches(orders []models.SupplyOrder, now time.Time) (map[string]SupplyOrderBatch, error) {
	return supplyOrderBatches(s.db, orders, now)
}

// Batches finds the batch of each processed supply order of the agent, keyed by order number.
func (s *AgentPortalOrderService) Batches(orders []models.SupplyOrder, now time.Time) (map[string]SupplyOrderBatch, error) {
	return supplyOrderBatches(s.db, orders, now)
}

// GetSupplyOrder returns one supply order of the agent on the given lines. Anyone else's order
// reads as gorm.ErrRecordNotFound.
func (s *AgentPortalOrderService) GetSupplyOrder(userID, agentID string, appIDs []string, orderNo string) (*models.SupplyOrder, error) {
	if len(appIDs) == 0 || strings.TrimSpace(orderNo) == "" {
		return nil, gorm.ErrRecordNotFound
	}
	var order models.SupplyOrder
	if err := s.supplyOrderBaseQuery(userID, agentID, appIDs).Where("order_id = ?", orderNo).Take(&order).Error; err != nil {
		return nil, err
	}
	return &order, nil
}

// FetchCodes derives the numbers of the order's cards that can still be redeemed (unredeemed,
// unrevoked, before their deadline) and records the fetch in the same transaction, so no numbers
// leave without a record. A fetch that finds no live card records nothing.
func (s *AgentPortalOrderService) FetchCodes(order *models.SupplyOrder, input CardFetchInput) (*SupplyOrderCodes, error) {
	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}
	result := &SupplyOrderCodes{Codes: []string{}}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var wholesale models.Order
		err := tx.Select("order_id", "app_id").
			Where("source = ? AND order_no = ? AND app_id = ?", models.OrderSourceWholesale, order.OrderNo, order.AppID).
			Take(&wholesale).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrSupplyOrderNotMinted
		}
		if err != nil {
			return err
		}
		live, err := NewOrderRedeemCodeService(tx).LiveCodesByPurchase(order.AppID, []string{wholesale.OrderID}, now)
		if err != nil {
			return err
		}
		result.BatchID = wholesale.OrderID
		if codes := live[wholesale.OrderID]; len(codes) > 0 {
			result.Codes = codes
		}
		if len(result.Codes) == 0 {
			return nil
		}
		return tx.Create(&models.CardFetchRecord{
			FetchID: uuid.New().String(), CreatedAt: now, UserID: order.UserID, AppID: order.AppID,
			AgentID: input.AgentID, AgentName: input.AgentName, SupplyOrderNo: order.OrderNo,
			PurchaseID: wholesale.OrderID, ProductName: order.ProductName, CardCount: len(result.Codes), IP: input.IP,
		}).Error
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// CardFetchFilter selects a page of an owner's card fetch records.
type CardFetchFilter struct {
	UserID   string
	AppIDs   []string
	Keyword  string
	Page     int
	PageSize int
}

// CardFetchService reads the card fetch records for the owner's 提卡审计 page.
type CardFetchService struct {
	db *gorm.DB
}

// NewCardFetchService creates the service. A DB may be injected for tests.
func NewCardFetchService(db ...*gorm.DB) *CardFetchService {
	return &CardFetchService{db: selectServiceDB(db...)}
}

// WithContext returns a service whose database work honors ctx.
func (s *CardFetchService) WithContext(ctx context.Context) *CardFetchService {
	if ctx == nil {
		return s
	}
	return &CardFetchService{db: s.db.WithContext(ctx)}
}

// List returns one page of the owner's fetch records on the given lines, newest first. The keyword
// matches the agent's name or the supply order number.
func (s *CardFetchService) List(filter CardFetchFilter) ([]models.CardFetchRecord, int64, error) {
	records := []models.CardFetchRecord{}
	if filter.UserID == "" || len(filter.AppIDs) == 0 {
		return records, 0, nil
	}
	query := s.db.Model(&models.CardFetchRecord{}).Where("user_id = ? AND app_id IN ?", filter.UserID, filter.AppIDs)
	if keyword := kit.SanitizeSearchKeyword(strings.TrimSpace(filter.Keyword)); keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where("(agent_name LIKE ? OR supply_order_no LIKE ?)", like, like)
	}
	var total int64
	if err := query.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	page, pageSize := normalizeServicePagination(filter.Page, filter.PageSize)
	if err := query.Order("created_at DESC, fetch_id").Offset((page - 1) * pageSize).Limit(pageSize).Find(&records).Error; err != nil {
		return nil, 0, err
	}
	return records, total, nil
}
