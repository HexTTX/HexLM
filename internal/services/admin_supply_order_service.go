/******************************************************************************
 *  File: internal/services/admin_supply_order_service.go
 *  Description: Business service for admin / order / service, providing AdminSupplyOrderFilters and related types
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package services

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrSupplyOrderNotPending           = errors.New("supply order not pending")
	ErrSupplyOrderQuantityExceeded     = errors.New("supply order quantity exceeds limit")
	ErrSupplyOrderInsufficientFunds    = errors.New("supply order insufficient funds")
	ErrSupplyOrderProductUnavailable   = errors.New("supply order product unavailable")
	ErrSupplyOrderNotDeletable         = errors.New("supply order not deletable")
	ErrSupplyOrderRetryNotAllowed      = errors.New("supply order retry not allowed")
	ErrSupplyOrderAgentAppUnauthorized = errors.New("supply order agent app unauthorized")
	ErrSupplyOrderSnapshotNotReady     = errors.New("supply order snapshot not ready")
	ErrSupplyOrderSnapshotRepairDenied = errors.New("supply order snapshot repair not allowed")
	ErrSupplyOrderUnitPriceInvalid     = errors.New("supply order unit price must be finite and non-negative")
)

const (
	createSupplyOrderMaxAttempts = 5
	MaxSupplyOrderQuantity       = 1000
	supplyOrderCancellationNote  = "供货订单已取消并退款"
)

// ValidateSupplyOrderQuantity validates the permitted quantity for a single supply order.
func ValidateSupplyOrderQuantity(quantity int) error {
	if quantity < 1 || quantity > MaxSupplyOrderQuantity {
		return ErrSupplyOrderQuantityExceeded
	}
	return nil
}

var GenerateSupplyOrderNoForService = models.GenerateSupplyOrderNo

// AdminSupplyOrderFilters 管理后台供货订单筛选条件。
type AdminSupplyOrderFilters struct {
	AppID   string
	AgentID string
	Status  string
	Keyword string
}

// AdminSupplyOrderListResult 管理后台供货订单列表结果。
type AdminSupplyOrderListResult struct {
	Total int64
	Items []models.SupplyOrder
}

// AdminSupplyOrderStats 管理后台供货订单统计。
type AdminSupplyOrderStats struct {
	Total       int64
	Pending     int64
	Processing  int64
	Completed   int64
	Failed      int64
	TotalAmount float64
}

// AdminCreateSupplyOrderInput 管理后台创建供货订单参数。
type AdminCreateSupplyOrderInput struct {
	AppID       string
	AgentID     string
	ProductID   string
	ProductName string
	ProductType string
	Quantity    int
	UnitPrice   float64
	Remark      string
}

// AdminSupplyOrderService 管理后台供货订单 DB 访问。
type AdminSupplyOrderService struct {
	db *gorm.DB
}

const (
	supplyOrderIDPredicate         = "supply_order_id = ?"
	supplyOrderUserPredicate       = "user_id = ?"
	supplyOrderUserStatusPredicate = "user_id = ? AND status = ?"
	supplyOrderStatusPredicate     = "status = ?"
	supplyOrderOrderUserPredicate  = "order_id = ? AND user_id = ?"
	supplyOrderAgentPredicate      = "agent_id = ?"
	supplyOrderActiveProductQuery  = "product_id = ? AND app_id = ? AND status = ?"
)

// NewAdminSupplyOrderService 创建管理后台供货订单服务实例。允许注入 DB，便于测试；无参时使用默认 DB。
func NewAdminSupplyOrderService(db ...*gorm.DB) *AdminSupplyOrderService {
	selectedDB := selectServiceDB(db...)
	return &AdminSupplyOrderService{db: selectedDB}
}

// WithContext returns an immutable request-scoped service instance.
func (s *AdminSupplyOrderService) WithContext(ctx context.Context) *AdminSupplyOrderService {
	if ctx == nil {
		return s
	}
	scoped := *s
	scoped.db = s.db.WithContext(ctx)
	return &scoped
}

// ListSupplyOrders 查询管理后台供货订单列表。
func (s *AdminSupplyOrderService) ListSupplyOrders(userID string, filters AdminSupplyOrderFilters, page, pageSize int) (*AdminSupplyOrderListResult, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	query := s.applySupplyOrderFilters(s.db.Model(&models.SupplyOrder{}).Where(supplyOrderUserPredicate, userID), filters)

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, err
	}

	var orders []models.SupplyOrder
	if err := query.Order("created_at DESC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&orders).Error; err != nil {
		return nil, err
	}

	return &AdminSupplyOrderListResult{Total: total, Items: orders}, nil
}

// ListOwnerAppIDs returns the applications currently owned by an administrator.
func (s *AdminSupplyOrderService) ListOwnerAppIDs(userID string) ([]string, error) {
	var appIDs []string
	if err := s.db.Model(&models.App{}).Where("user_id = ?", userID).Pluck("app_id", &appIDs).Error; err != nil {
		return nil, err
	}
	return appIDs, nil
}

// GetSupplyOrderStats 获取管理后台供货订单统计。
func (s *AdminSupplyOrderService) GetSupplyOrderStats(userID, appID string) (AdminSupplyOrderStats, error) {
	var stats AdminSupplyOrderStats
	baseQuery := s.db.Model(&models.SupplyOrder{}).Where(supplyOrderUserPredicate, userID)
	if appID != "" {
		baseQuery = baseQuery.Where("app_id = ?", appID)
	}

	if err := baseQuery.Count(&stats.Total).Error; err != nil {
		return stats, err
	}
	statusQuery := s.db.Model(&models.SupplyOrder{}).Where(supplyOrderUserPredicate, userID)
	if err := statusQuery.Where(supplyOrderStatusPredicate, models.SupplyOrderStatusPending).Count(&stats.Pending).Error; err != nil {
		return stats, err
	}
	if err := s.db.Model(&models.SupplyOrder{}).Where(supplyOrderUserStatusPredicate, userID, models.SupplyOrderStatusProcessing).Count(&stats.Processing).Error; err != nil {
		return stats, err
	}
	if err := s.db.Model(&models.SupplyOrder{}).Where(supplyOrderUserStatusPredicate, userID, models.SupplyOrderStatusCompleted).Count(&stats.Completed).Error; err != nil {
		return stats, err
	}
	if err := s.db.Model(&models.SupplyOrder{}).Where(supplyOrderUserStatusPredicate, userID, models.SupplyOrderStatusFailed).Count(&stats.Failed).Error; err != nil {
		return stats, err
	}
	if err := s.db.Model(&models.SupplyOrder{}).
		Where(supplyOrderUserStatusPredicate, userID, models.SupplyOrderStatusCompleted).
		Select("COALESCE(SUM(total_price), 0)").
		Scan(&stats.TotalAmount).Error; err != nil {
		return stats, err
	}

	return stats, nil
}

// GetSupplyOrderByOrderNo 按订单号读取管理员名下供货订单。
func (s *AdminSupplyOrderService) GetSupplyOrderByOrderNo(userID, orderNo string) (*models.SupplyOrder, error) {
	var order models.SupplyOrder
	if err := s.db.Where(supplyOrderOrderUserPredicate, orderNo, userID).First(&order).Error; err != nil {
		return nil, err
	}
	return &order, nil
}

// FindAgentForUser 读取管理员名下代理商。
func (s *AdminSupplyOrderService) FindAgentForUser(agentID, userID string) (*models.Agent, error) {
	var agent models.Agent
	if err := s.db.Where(supplyOrderAgentPredicate+" AND user_id = ?", agentID, userID).First(&agent).Error; err != nil {
		return nil, err
	}
	return &agent, nil
}

// FindActiveProductForApp 按商品 ID、应用和 active 状态读取可供货商品。
func (s *AdminSupplyOrderService) FindActiveProductForApp(productID, appID string) (*models.Product, error) {
	var product models.Product
	if err := s.db.Where(supplyOrderActiveProductQuery, productID, appID, models.ProductStatusActive).First(&product).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrSupplyOrderProductUnavailable
		}
		return nil, err
	}
	return &product, nil
}

// CreateSupplyOrder 创建供货订单，并扣减代理商余额。
func (s *AdminSupplyOrderService) CreateSupplyOrder(userID string, input AdminCreateSupplyOrderInput) (*models.SupplyOrder, error) {
	if err := ValidateSupplyOrderQuantity(input.Quantity); err != nil {
		return nil, err
	}
	if strings.TrimSpace(input.ProductID) == "" {
		return nil, ErrSupplyOrderProductUnavailable
	}
	if input.UnitPrice != 0 && !isFiniteNonNegativeMoney(input.UnitPrice) {
		return nil, ErrSupplyOrderUnitPriceInvalid
	}

	agent, err := s.FindAgentForUser(input.AgentID, userID)
	if err != nil {
		return nil, err
	}
	if !IsAgentAuthorizedForApp(agent, input.AppID) {
		return nil, ErrSupplyOrderAgentAppUnauthorized
	}

	var order models.SupplyOrder
	for attempt := 0; attempt < createSupplyOrderMaxAttempts; attempt++ {
		orderNo := GenerateSupplyOrderNoForService()
		order = models.SupplyOrder{}
		err = s.db.Transaction(func(tx *gorm.DB) error {
			var product models.Product
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where(supplyOrderActiveProductQuery, input.ProductID, input.AppID, models.ProductStatusActive).
				First(&product).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return ErrSupplyOrderProductUnavailable
				}
				return err
			}
			if err := ValidateProductCardContract(ProductCardContractFromProduct(&product)); err != nil {
				return err
			}

			unitPrice := input.UnitPrice
			if unitPrice == 0 {
				unitPrice = product.Price * agent.DiscountRate / 100
			}
			totalPrice := unitPrice * float64(input.Quantity)
			if !isFiniteNonNegativeMoney(unitPrice) || math.IsNaN(totalPrice) || math.IsInf(totalPrice, 0) {
				return ErrSupplyOrderUnitPriceInvalid
			}

			result := tx.Model(&models.Agent{}).
				Where("agent_id = ? AND user_id = ? AND balance >= ?", agent.AgentID, userID, totalPrice).
				Update("balance", gorm.Expr("balance - ?", totalPrice))
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected == 0 {
				return ErrSupplyOrderInsufficientFunds
			}

			var updatedAgent models.Agent
			if err := tx.Where("agent_id = ? AND user_id = ?", agent.AgentID, userID).First(&updatedAgent).Error; err != nil {
				return err
			}

			balanceLog := models.BalanceLog{
				UserID:        userID,
				AppID:         input.AppID,
				LicenseUserID: agent.AgentID,
				Username:      agent.Name,
				Type:          models.BalanceLogTypeConsume,
				TimeChange:    0,
				PointsChange:  0,
				MoneyChange:   -totalPrice,
				BeforeMoney:   updatedAgent.Balance + totalPrice,
				AfterMoney:    updatedAgent.Balance,
				RelatedType:   "supply_order",
				RelatedID:     orderNo,
				Remark:        fmt.Sprintf("创建供货订单: %s", input.Remark),
			}
			if err := tx.Create(&balanceLog).Error; err != nil {
				return err
			}

			order = models.SupplyOrder{
				OrderNo:           orderNo,
				UserID:            userID,
				AppID:             input.AppID,
				AgentID:           input.AgentID,
				AgentName:         agent.Name,
				ProductID:         product.ProductID,
				ProductName:       product.Name,
				ProductType:       product.Type,
				TimeValue:         product.TimeValue,
				PointsValue:       product.PointsValue,
				IsPermanent:       product.IsPermanent,
				IsUnlimitedPoints: product.IsUnlimitedPoints,
				CardUsageType:     product.CardUsageType,
				UnbindQuota:       product.UnbindQuota,
				SnapshotStatus:    models.SupplyOrderSnapshotReady,
				SnapshotSource:    models.SupplyOrderSnapshotSourceSelf,
				Quantity:          input.Quantity,
				UnitPrice:         unitPrice,
				TotalPrice:        totalPrice,
				Status:            models.SupplyOrderStatusPending,
				Remark:            input.Remark,
			}
			return tx.Create(&order).Error
		})
		if err == nil {
			return &order, nil
		}
		if !IsDuplicateSupplyOrderNoError(err) {
			return nil, err
		}
	}

	return nil, gorm.ErrDuplicatedKey
}

// ProcessSupplyOrder 处理供货订单，生成卡密和审计记录。
func (s *AdminSupplyOrderService) ProcessSupplyOrder(order *models.SupplyOrder, cardCodes []string, now time.Time) ([]string, error) {
	if err := ValidateSupplyOrderQuantity(order.Quantity); err != nil {
		return nil, err
	}

	var cards []string
	var processedOrder models.SupplyOrder
	processErr := s.db.Transaction(func(tx *gorm.DB) error {
		query := tx.Where(supplyOrderOrderUserPredicate, order.OrderNo, order.UserID)
		if order.ID != 0 {
			query = query.Where(supplyOrderIDPredicate, order.ID)
		}
		if err := query.First(&processedOrder).Error; err != nil {
			return err
		}
		if processedOrder.Status != models.SupplyOrderStatusPending {
			return ErrSupplyOrderNotPending
		}
		if processedOrder.SnapshotStatus != models.SupplyOrderSnapshotReady {
			return ErrSupplyOrderSnapshotNotReady
		}
		if err := ValidateSupplyOrderQuantity(processedOrder.Quantity); err != nil {
			return err
		}
		if len(cardCodes) != processedOrder.Quantity {
			return ErrSupplyOrderQuantityExceeded
		}
		if err := ValidateProductCardContract(ProductCardContractFromSupplyOrder(&processedOrder)); err != nil {
			return err
		}

		claim := tx.Model(&models.SupplyOrder{}).
			Where(supplyOrderIDPredicate+" AND order_id = ? AND status = ? AND snapshot_status = ?", processedOrder.ID, processedOrder.OrderNo, models.SupplyOrderStatusPending, models.SupplyOrderSnapshotReady).
			Update("status", models.SupplyOrderStatusProcessing)
		if claim.Error != nil {
			return claim.Error
		}
		if claim.RowsAffected == 0 {
			return ErrSupplyOrderNotPending
		}

		cards = make([]string, processedOrder.Quantity)
		cardModels := make([]models.Card, processedOrder.Quantity)
		for i := 0; i < processedOrder.Quantity; i++ {
			code := cardCodes[i]
			cards[i] = code
			cardModels[i] = models.Card{
				AppID:             processedOrder.AppID,
				AgentID:           processedOrder.AgentID,
				Code:              code,
				Type:              processedOrder.ProductType,
				UsageType:         processedOrder.CardUsageType,
				TimeValue:         processedOrder.TimeValue,
				PointsValue:       processedOrder.PointsValue,
				IsPermanent:       processedOrder.IsPermanent,
				IsUnlimitedPoints: processedOrder.IsUnlimitedPoints,
				UnbindQuota:       processedOrder.UnbindQuota,
				Status:            models.CardStatusUnused,
				BatchNo:           processedOrder.OrderNo,
				Remark:            fmt.Sprintf("代理商供货: %s", processedOrder.AgentName),
			}
		}

		if err := tx.CreateInBatches(cardModels, 100).Error; err != nil {
			return err
		}

		auditRecords := make([]models.AgentAuditRecord, processedOrder.Quantity)
		for i, card := range cardModels {
			auditRecords[i] = models.AgentAuditRecord{
				RecordID:      uuid.New().String(),
				UserID:        processedOrder.UserID,
				CardID:        card.CardID,
				CardCode:      card.Code,
				AppID:         processedOrder.AppID,
				AgentID:       processedOrder.AgentID,
				AgentName:     processedOrder.AgentName,
				ProductName:   processedOrder.ProductName,
				SupplyOrderID: fmt.Sprintf("%d", processedOrder.ID),
				SupplyOrder:   processedOrder.OrderNo,
				FetchTime:     now,
				Status:        models.AuditRecordStatusUnused,
			}
		}
		if err := tx.CreateInBatches(auditRecords, 100).Error; err != nil {
			return err
		}

		complete := tx.Model(&models.SupplyOrder{}).
			Where(supplyOrderIDPredicate+" AND status = ?", processedOrder.ID, models.SupplyOrderStatusProcessing).
			Updates(map[string]interface{}{
				"status":       models.SupplyOrderStatusCompleted,
				"cards":        models.StringArray(cards),
				"completed_at": now,
			})
		if complete.Error != nil {
			return complete.Error
		}
		if complete.RowsAffected == 0 {
			return ErrSupplyOrderNotPending
		}

		if err := tx.Model(&models.Agent{}).Where("agent_id = ?", processedOrder.AgentID).Updates(map[string]interface{}{
			"total_sales":  gorm.Expr("total_sales + ?", processedOrder.TotalPrice),
			"total_orders": gorm.Expr("total_orders + 1"),
			"last_active":  now,
		}).Error; err != nil {
			return err
		}

		return nil
	})
	if processErr != nil {
		if !errors.Is(processErr, ErrSupplyOrderNotPending) && !isSupplyOrderSnapshotError(processErr) {
			_ = s.db.Model(&models.SupplyOrder{}).
				Where("order_id = ? AND user_id = ? AND status = ?", order.OrderNo, order.UserID, models.SupplyOrderStatusPending).
				Updates(map[string]interface{}{
					"status":       models.SupplyOrderStatusFailed,
					"admin_remark": "生成卡密失败",
				}).Error
		}
		return nil, processErr
	}

	processedOrder.Status = models.SupplyOrderStatusCompleted
	processedOrder.Cards = models.StringArray(cards)
	processedOrder.CompletedAt = &now
	*order = processedOrder
	return cards, nil
}

func isSupplyOrderSnapshotError(err error) bool {
	return errors.Is(err, ErrSupplyOrderSnapshotNotReady) ||
		errors.Is(err, ErrInvalidProductCardContract) ||
		errors.Is(err, ErrEntitlementKindsConflict) ||
		errors.Is(err, ErrPermanentEntitlementRequiresTimeProduct) ||
		errors.Is(err, ErrUnlimitedPointsEntitlementRequiresPointsProduct)
}

func IsDuplicateSupplyOrderNoError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return true
	}
	errText := err.Error()
	return strings.Contains(errText, "supply_orders.order_id") ||
		strings.Contains(errText, "idx_supply_orders_order_no") ||
		strings.Contains(errText, "unique constraint failed: supply_orders.order_id") ||
		strings.Contains(strings.ToLower(errText), "duplicate")
}

// CancelSupplyOrder 取消供货订单并退还代理商余额。
func (s *AdminSupplyOrderService) CancelSupplyOrder(order *models.SupplyOrder, userID string) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		return cancelSupplyOrderInTransaction(tx, order, userID)
	})
}

func cancelSupplyOrderInTransaction(tx *gorm.DB, order *models.SupplyOrder, userID string) error {
	cancelled, err := hasSupplyOrderCancellationLog(tx, order.OrderNo)
	if err != nil {
		return err
	}
	if cancelled {
		order.Status = models.SupplyOrderStatusFailed
		return nil
	}

	var current models.SupplyOrder
	query := tx.Where(supplyOrderOrderUserPredicate, order.OrderNo, userID)
	if order.ID != 0 {
		query = query.Where(supplyOrderIDPredicate, order.ID)
	}
	if err := query.First(&current).Error; err != nil {
		return err
	}

	claimQuery := tx.Model(&models.SupplyOrder{}).Where(supplyOrderIDPredicate+" AND user_id = ?", current.ID, userID)
	switch {
	case current.Status == models.SupplyOrderStatusPending:
		claimQuery = claimQuery.Where(supplyOrderStatusPredicate, models.SupplyOrderStatusPending)
	case current.Status == models.SupplyOrderStatusFailed && current.SnapshotStatus == models.SupplyOrderSnapshotManualReview:
		claimQuery = claimQuery.Where("status = ? AND snapshot_status = ? AND COALESCE(admin_remark, '') <> ?", models.SupplyOrderStatusFailed, models.SupplyOrderSnapshotManualReview, supplyOrderCancellationNote)
	default:
		return ErrSupplyOrderNotPending
	}

	claim := claimQuery.Updates(map[string]interface{}{
		"status":       models.SupplyOrderStatusFailed,
		"admin_remark": supplyOrderCancellationNote,
	})
	if claim.Error != nil {
		return claim.Error
	}
	if claim.RowsAffected == 0 {
		cancelled, err := hasSupplyOrderCancellationLog(tx, current.OrderNo)
		if err != nil {
			return err
		}
		if cancelled {
			order.Status = models.SupplyOrderStatusFailed
			return nil
		}
		return ErrSupplyOrderNotPending
	}

	updatedAgent, err := refundSupplyOrderBalance(tx, &current)
	if err != nil {
		return err
	}

	if err := writeSupplyOrderCancellationLog(tx, &current, userID, updatedAgent); err != nil {
		return err
	}
	current.Status = models.SupplyOrderStatusFailed
	current.AdminRemark = supplyOrderCancellationNote
	*order = current
	return nil
}

func hasSupplyOrderCancellationLog(tx *gorm.DB, orderNo string) (bool, error) {
	var count int64
	if err := tx.Model(&models.BalanceLog{}).
		Where("related_type = ? AND related_id = ? AND type = ?", "supply_order_cancel", orderNo, models.BalanceLogTypeCompensate).
		Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

func refundSupplyOrderBalance(tx *gorm.DB, order *models.SupplyOrder) (*models.Agent, error) {
	var agent models.Agent
	if err := tx.Where(supplyOrderAgentPredicate, order.AgentID).First(&agent).Error; err != nil {
		return nil, err
	}

	result := tx.Model(&models.Agent{}).
		Where(supplyOrderAgentPredicate, agent.AgentID).
		Update("balance", gorm.Expr("balance + ?", order.TotalPrice))
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, gorm.ErrRecordNotFound
	}

	var updatedAgent models.Agent
	if err := tx.Where(supplyOrderAgentPredicate, agent.AgentID).First(&updatedAgent).Error; err != nil {
		return nil, err
	}
	return &updatedAgent, nil
}

func writeSupplyOrderCancellationLog(tx *gorm.DB, order *models.SupplyOrder, userID string, agent *models.Agent) error {
	balanceLog := models.BalanceLog{
		UserID:        userID,
		AppID:         order.AppID,
		LicenseUserID: agent.AgentID,
		Username:      agent.Name,
		Type:          models.BalanceLogTypeCompensate,
		TimeChange:    0,
		PointsChange:  0,
		MoneyChange:   order.TotalPrice,
		BeforeMoney:   agent.Balance - order.TotalPrice,
		AfterMoney:    agent.Balance,
		RelatedType:   "supply_order_cancel",
		RelatedID:     order.OrderNo,
		Remark:        fmt.Sprintf("取消供货订单退款: %s", order.Remark),
	}
	return tx.Create(&balanceLog).Error
}

// DeleteSupplyOrder 删除供货订单。
func (s *AdminSupplyOrderService) DeleteSupplyOrder(order *models.SupplyOrder) error {
	if order == nil {
		return ErrSupplyOrderNotDeletable
	}

	// Re-read and lock the current row before checking compensation state.
	// The handler may pass a stale snapshot while cancellation or processing is
	// changing the same order; checking the caller's copy first would leave a
	// window in which a refunded order could still be deleted.
	return s.db.Transaction(func(tx *gorm.DB) error {
		current, err := loadSupplyOrderForDeletion(tx, order)
		if err != nil {
			return err
		}
		if err := validateSupplyOrderDeletion(tx, current); err != nil {
			return err
		}
		return deletePendingSupplyOrder(tx, current)
	})
}

func loadSupplyOrderForDeletion(tx *gorm.DB, order *models.SupplyOrder) (*models.SupplyOrder, error) {
	var current models.SupplyOrder
	query := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("order_id = ?", order.OrderNo)
	if order.ID != 0 {
		query = query.Where(supplyOrderIDPredicate, order.ID)
	}
	if order.UserID != "" {
		query = query.Where(supplyOrderUserPredicate, order.UserID)
	}
	if err := query.First(&current).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrSupplyOrderNotDeletable
		}
		return nil, err
	}
	return &current, nil
}

func validateSupplyOrderDeletion(tx *gorm.DB, order *models.SupplyOrder) error {
	if order.Status != models.SupplyOrderStatusPending && order.Status != models.SupplyOrderStatusFailed {
		return ErrSupplyOrderNotDeletable
	}
	if order.SnapshotStatus == models.SupplyOrderSnapshotManualReview || order.TotalPrice != 0 || order.ProductID != "" || len(order.Cards) > 0 {
		return ErrSupplyOrderNotDeletable
	}
	cancelled, err := hasSupplyOrderCancellationLog(tx, order.OrderNo)
	if err != nil {
		return err
	}
	if cancelled {
		return ErrSupplyOrderNotDeletable
	}
	return nil
}

func deletePendingSupplyOrder(tx *gorm.DB, order *models.SupplyOrder) error {
	result := tx.Where(supplyOrderIDPredicate, order.ID).
		Where("order_id = ? AND status IN ?", order.OrderNo, []string{models.SupplyOrderStatusPending, models.SupplyOrderStatusFailed}).
		Delete(&models.SupplyOrder{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrSupplyOrderNotDeletable
	}
	return nil
}

// RepairSupplyOrderSnapshot freezes a valid same-application product onto a manual-review order.
func (s *AdminSupplyOrderService) RepairSupplyOrderSnapshot(order *models.SupplyOrder, userID, productID string) (*models.SupplyOrder, error) {
	var repaired models.SupplyOrder
	err := s.db.Transaction(func(tx *gorm.DB) error {
		return s.repairSupplyOrderSnapshotTx(tx, order, userID, productID, &repaired)
	})
	if err != nil {
		return nil, err
	}
	*order = repaired
	return &repaired, nil
}

func (s *AdminSupplyOrderService) repairSupplyOrderSnapshotTx(tx *gorm.DB, order *models.SupplyOrder, userID, productID string, repaired *models.SupplyOrder) error {
	if err := loadSupplyOrderSnapshotForRepair(tx, order, userID, repaired); err != nil {
		return err
	}
	if err := validateSupplyOrderSnapshotRepair(tx, repaired); err != nil {
		return err
	}
	product, err := findActiveSupplyOrderRepairProduct(tx, productID, repaired.AppID)
	if err != nil {
		return err
	}
	if err := applySupplyOrderSnapshotRepair(tx, repaired, userID, product); err != nil {
		return err
	}
	return tx.Where(supplyOrderIDPredicate, repaired.ID).First(repaired).Error
}

func loadSupplyOrderSnapshotForRepair(tx *gorm.DB, order *models.SupplyOrder, userID string, repaired *models.SupplyOrder) error {
	query := tx.Where(supplyOrderOrderUserPredicate, order.OrderNo, userID)
	if order.ID != 0 {
		query = query.Where(supplyOrderIDPredicate, order.ID)
	}
	return query.First(repaired).Error
}

func validateSupplyOrderSnapshotRepair(tx *gorm.DB, order *models.SupplyOrder) error {
	if order.SnapshotStatus != models.SupplyOrderSnapshotManualReview ||
		(order.Status != models.SupplyOrderStatusPending && order.Status != models.SupplyOrderStatusFailed) {
		return ErrSupplyOrderSnapshotRepairDenied
	}
	cancelled, err := hasSupplyOrderCancellationLog(tx, order.OrderNo)
	if err != nil {
		return err
	}
	if cancelled {
		return ErrSupplyOrderSnapshotRepairDenied
	}
	return nil
}

func findActiveSupplyOrderRepairProduct(tx *gorm.DB, productID, appID string) (*models.Product, error) {
	var product models.Product
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where(supplyOrderActiveProductQuery, productID, appID, models.ProductStatusActive).
		First(&product).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrSupplyOrderProductUnavailable
	}
	if err != nil {
		return nil, err
	}
	if err := ValidateProductCardContract(ProductCardContractFromProduct(&product)); err != nil {
		return nil, err
	}
	return &product, nil
}

func applySupplyOrderSnapshotRepair(tx *gorm.DB, order *models.SupplyOrder, userID string, product *models.Product) error {
	updates := map[string]interface{}{
		"product_id":          product.ProductID,
		"product_name":        product.Name,
		"product_type":        product.Type,
		"time_value":          product.TimeValue,
		"points_value":        product.PointsValue,
		"is_permanent":        product.IsPermanent,
		"is_unlimited_points": product.IsUnlimitedPoints,
		"card_usage_type":     product.CardUsageType,
		"unbind_quota":        product.UnbindQuota,
		"snapshot_status":     models.SupplyOrderSnapshotReady,
		"snapshot_source":     models.SupplyOrderSnapshotSourceAdminProduct,
		"admin_remark":        "",
	}
	result := tx.Model(&models.SupplyOrder{}).
		Where(supplyOrderIDPredicate+" AND user_id = ? AND snapshot_status = ? AND status IN ?", order.ID, userID, models.SupplyOrderSnapshotManualReview, []string{models.SupplyOrderStatusPending, models.SupplyOrderStatusFailed}).
		Updates(updates)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrSupplyOrderSnapshotRepairDenied
	}
	return nil
}

// RetrySupplyOrder 将失败供货订单重置为待处理。
func (s *AdminSupplyOrderService) RetrySupplyOrder(order *models.SupplyOrder) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		return retrySupplyOrderInTransaction(tx, order)
	})
}

func retrySupplyOrderInTransaction(tx *gorm.DB, order *models.SupplyOrder) error {
	cancelled, err := hasSupplyOrderCancellationLog(tx, order.OrderNo)
	if err != nil {
		return err
	}
	if cancelled {
		return ErrSupplyOrderRetryNotAllowed
	}
	current, err := loadSupplyOrderForRetry(tx, order)
	if err != nil {
		return err
	}
	if current.Status != models.SupplyOrderStatusFailed || current.SnapshotStatus != models.SupplyOrderSnapshotReady {
		return ErrSupplyOrderRetryNotAllowed
	}
	if err := ValidateProductCardContract(ProductCardContractFromSupplyOrder(current)); err != nil {
		return err
	}
	if err := claimSupplyOrderRetry(tx, order); err != nil {
		return err
	}
	order.Status = models.SupplyOrderStatusPending
	return nil
}

func loadSupplyOrderForRetry(tx *gorm.DB, order *models.SupplyOrder) (*models.SupplyOrder, error) {
	var current models.SupplyOrder
	query := tx.Where("order_id = ?", order.OrderNo)
	if order.ID != 0 {
		query = query.Where(supplyOrderIDPredicate, order.ID)
	}
	if err := query.First(&current).Error; err != nil {
		return nil, err
	}
	return &current, nil
}

func claimSupplyOrderRetry(tx *gorm.DB, order *models.SupplyOrder) error {
	retryQuery := tx.Model(&models.SupplyOrder{}).
		Where("order_id = ? AND status = ? AND snapshot_status = ?", order.OrderNo, models.SupplyOrderStatusFailed, models.SupplyOrderSnapshotReady)
	if order.ID != 0 {
		retryQuery = retryQuery.Where(supplyOrderIDPredicate, order.ID)
	}
	result := retryQuery.Update("status", models.SupplyOrderStatusPending)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrSupplyOrderRetryNotAllowed
	}
	return nil
}

func (s *AdminSupplyOrderService) applySupplyOrderFilters(query *gorm.DB, filters AdminSupplyOrderFilters) *gorm.DB {
	if filters.AppID != "" {
		query = query.Where("app_id = ?", filters.AppID)
	}
	if filters.AgentID != "" {
		query = query.Where(supplyOrderAgentPredicate, filters.AgentID)
	}
	if filters.Status != "" && filters.Status != "all" {
		query = query.Where(supplyOrderStatusPredicate, filters.Status)
	}
	if filters.Keyword != "" {
		keyword := kit.SanitizeSearchKeyword(filters.Keyword)
		if keyword != "" {
			query = query.Where("order_id LIKE ? OR agent_name LIKE ? OR product_name LIKE ?", "%"+keyword+"%", "%"+keyword+"%", "%"+keyword+"%")
		}
	}
	return query
}
