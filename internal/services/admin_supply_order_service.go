package services

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

var (
	ErrSupplyOrderNotPending           = errors.New("supply order not pending")
	ErrSupplyOrderQuantityExceeded     = errors.New("supply order quantity exceeds limit")
	ErrSupplyOrderInsufficientFunds    = errors.New("supply order insufficient funds")
	ErrSupplyOrderProductUnavailable   = errors.New("supply order product unavailable")
	ErrSupplyOrderNotDeletable         = errors.New("supply order not deletable")
	ErrSupplyOrderRetryNotAllowed      = errors.New("supply order retry not allowed")
	ErrSupplyOrderAgentAppUnauthorized = errors.New("supply order agent app unauthorized")
)

const (
	createSupplyOrderMaxAttempts = 5
	MaxSupplyOrderQuantity       = 1000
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

const supplyOrderIDPredicate = "supply_order_id = ?"

// NewAdminSupplyOrderService 创建管理后台供货订单服务实例。允许注入 DB，便于测试；无参时使用默认 DB。
func NewAdminSupplyOrderService(db ...*gorm.DB) *AdminSupplyOrderService {
	selectedDB := selectServiceDB(db...)
	return &AdminSupplyOrderService{db: selectedDB}
}

// ListSupplyOrders 查询管理后台供货订单列表。
func (s *AdminSupplyOrderService) ListSupplyOrders(userID string, filters AdminSupplyOrderFilters, page, pageSize int) (*AdminSupplyOrderListResult, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	query := s.applySupplyOrderFilters(s.db.Model(&models.SupplyOrder{}).Where("user_id = ?", userID), filters)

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

// GetSupplyOrderStats 获取管理后台供货订单统计。
func (s *AdminSupplyOrderService) GetSupplyOrderStats(userID, appID string) (AdminSupplyOrderStats, error) {
	var stats AdminSupplyOrderStats
	baseQuery := s.db.Model(&models.SupplyOrder{}).Where("user_id = ?", userID)
	if appID != "" {
		baseQuery = baseQuery.Where("app_id = ?", appID)
	}

	if err := baseQuery.Count(&stats.Total).Error; err != nil {
		return stats, err
	}
	statusQuery := s.db.Model(&models.SupplyOrder{}).Where("user_id = ?", userID)
	if err := statusQuery.Where("status = ?", models.SupplyOrderStatusPending).Count(&stats.Pending).Error; err != nil {
		return stats, err
	}
	if err := s.db.Model(&models.SupplyOrder{}).Where("user_id = ? AND status = ?", userID, models.SupplyOrderStatusProcessing).Count(&stats.Processing).Error; err != nil {
		return stats, err
	}
	if err := s.db.Model(&models.SupplyOrder{}).Where("user_id = ? AND status = ?", userID, models.SupplyOrderStatusCompleted).Count(&stats.Completed).Error; err != nil {
		return stats, err
	}
	if err := s.db.Model(&models.SupplyOrder{}).Where("user_id = ? AND status = ?", userID, models.SupplyOrderStatusFailed).Count(&stats.Failed).Error; err != nil {
		return stats, err
	}
	if err := s.db.Model(&models.SupplyOrder{}).
		Where("user_id = ? AND status = ?", userID, models.SupplyOrderStatusCompleted).
		Select("COALESCE(SUM(total_price), 0)").
		Scan(&stats.TotalAmount).Error; err != nil {
		return stats, err
	}

	return stats, nil
}

// GetSupplyOrderByOrderNo 按订单号读取管理员名下供货订单。
func (s *AdminSupplyOrderService) GetSupplyOrderByOrderNo(userID, orderNo string) (*models.SupplyOrder, error) {
	var order models.SupplyOrder
	if err := s.db.Where("order_id = ? AND user_id = ?", orderNo, userID).First(&order).Error; err != nil {
		return nil, err
	}
	return &order, nil
}

// FindAgentForUser 读取管理员名下代理商。
func (s *AdminSupplyOrderService) FindAgentForUser(agentID, userID string) (*models.Agent, error) {
	var agent models.Agent
	if err := s.db.Where("agent_id = ? AND user_id = ?", agentID, userID).First(&agent).Error; err != nil {
		return nil, err
	}
	return &agent, nil
}

// FindActiveProductForApp 按商品 ID、应用和 active 状态读取可供货商品。
func (s *AdminSupplyOrderService) FindActiveProductForApp(productID, appID string) (*models.Product, error) {
	var product models.Product
	if err := s.db.Where("product_id = ? AND app_id = ? AND status = ?", productID, appID, models.ProductStatusActive).First(&product).Error; err != nil {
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

	agent, err := s.FindAgentForUser(input.AgentID, userID)
	if err != nil {
		return nil, err
	}
	if !IsAgentAuthorizedForApp(agent, input.AppID) {
		return nil, ErrSupplyOrderAgentAppUnauthorized
	}

	productName := input.ProductName
	productType := input.ProductType
	timeValue := 0
	pointsValue := 0
	isPermanent := false
	isUnlimitedPoints := false
	unitPrice := input.UnitPrice
	if input.ProductID != "" {
		product, err := s.FindActiveProductForApp(input.ProductID, input.AppID)
		if err != nil {
			return nil, err
		}
		if productName == "" {
			productName = product.Name
		}
		if productType == "" {
			productType = product.Type
		}
		isPermanent = product.IsPermanent
		isUnlimitedPoints = product.IsUnlimitedPoints
		timeValue = product.TimeValue
		pointsValue = product.PointsValue
		if unitPrice == 0 {
			unitPrice = product.Price * agent.DiscountRate / 100
		}
	}

	totalPrice := unitPrice * float64(input.Quantity)

	var order models.SupplyOrder
	for attempt := 0; attempt < createSupplyOrderMaxAttempts; attempt++ {
		orderNo := GenerateSupplyOrderNoForService()
		order = models.SupplyOrder{}
		err = s.db.Transaction(func(tx *gorm.DB) error {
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
				ProductID:         input.ProductID,
				ProductName:       productName,
				ProductType:       productType,
				TimeValue:         timeValue,
				PointsValue:       pointsValue,
				IsPermanent:       isPermanent,
				IsUnlimitedPoints: isUnlimitedPoints,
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

	cards := make([]string, order.Quantity)
	processErr := s.db.Transaction(func(tx *gorm.DB) error {
		claim := tx.Model(&models.SupplyOrder{}).
			Where(supplyOrderIDPredicate+" AND order_id = ? AND status = ?", order.ID, order.OrderNo, models.SupplyOrderStatusPending).
			Update("status", models.SupplyOrderStatusProcessing)
		if claim.Error != nil {
			return claim.Error
		}
		if claim.RowsAffected == 0 {
			return ErrSupplyOrderNotPending
		}

		timeValue := order.TimeValue
		pointsValue := order.PointsValue
		if order.ProductID != "" && timeValue == 0 && pointsValue == 0 && !order.IsPermanent && !order.IsUnlimitedPoints {
			var product models.Product
			if err := tx.Where("product_id = ?", order.ProductID).First(&product).Error; err == nil {
				timeValue = product.TimeValue
				pointsValue = product.PointsValue
			}
		}

		cardModels := make([]models.Card, order.Quantity)
		for i := 0; i < order.Quantity; i++ {
			code := cardCodes[i]
			cards[i] = code
			cardModels[i] = models.Card{
				AppID:             order.AppID,
				AgentID:           order.AgentID,
				Code:              code,
				Type:              order.ProductType,
				TimeValue:         timeValue,
				PointsValue:       pointsValue,
				IsPermanent:       order.IsPermanent,
				IsUnlimitedPoints: order.IsUnlimitedPoints,
				Status:            models.CardStatusUnused,
				BatchNo:           order.OrderNo,
				Remark:            fmt.Sprintf("代理商供货: %s", order.AgentName),
			}
		}

		if err := tx.CreateInBatches(cardModels, 100).Error; err != nil {
			return err
		}

		auditRecords := make([]models.AgentAuditRecord, order.Quantity)
		for i, card := range cardModels {
			auditRecords[i] = models.AgentAuditRecord{
				RecordID:      uuid.New().String(),
				UserID:        order.UserID,
				CardID:        card.CardID,
				CardCode:      card.Code,
				AppID:         order.AppID,
				AgentID:       order.AgentID,
				AgentName:     order.AgentName,
				ProductName:   order.ProductName,
				SupplyOrderID: fmt.Sprintf("%d", order.ID),
				SupplyOrder:   order.OrderNo,
				FetchTime:     now,
				Status:        models.AuditRecordStatusUnused,
			}
		}
		if err := tx.CreateInBatches(auditRecords, 100).Error; err != nil {
			return err
		}

		if err := tx.Model(order).Updates(map[string]interface{}{
			"status":       models.SupplyOrderStatusCompleted,
			"cards":        models.StringArray(cards),
			"completed_at": now,
		}).Error; err != nil {
			return err
		}

		if err := tx.Model(&models.Agent{}).Where("agent_id = ?", order.AgentID).Updates(map[string]interface{}{
			"total_sales":  gorm.Expr("total_sales + ?", order.TotalPrice),
			"total_orders": gorm.Expr("total_orders + 1"),
			"last_active":  now,
		}).Error; err != nil {
			return err
		}

		return nil
	})
	if processErr != nil {
		if !errors.Is(processErr, ErrSupplyOrderNotPending) {
			_ = s.db.Model(order).Updates(map[string]interface{}{
				"status":       models.SupplyOrderStatusFailed,
				"admin_remark": "生成卡密失败",
			}).Error
		}
		return nil, processErr
	}

	order.Status = models.SupplyOrderStatusCompleted
	order.Cards = models.StringArray(cards)
	order.CompletedAt = &now
	return cards, nil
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
	if err := claimSupplyOrderCancellation(tx, order, userID); err != nil {
		return err
	}

	updatedAgent, err := refundSupplyOrderBalance(tx, order)
	if err != nil {
		return err
	}

	return writeSupplyOrderCancellationLog(tx, order, userID, updatedAgent)
}

func claimSupplyOrderCancellation(tx *gorm.DB, order *models.SupplyOrder, userID string) error {
	claimQuery := tx.Model(&models.SupplyOrder{}).
		Where("order_id = ? AND user_id = ? AND status = ?", order.OrderNo, userID, models.SupplyOrderStatusPending)
	if order.ID != 0 {
		claimQuery = claimQuery.Where(supplyOrderIDPredicate, order.ID)
	}

	claim := claimQuery.Update("status", models.SupplyOrderStatusFailed)
	if claim.Error != nil {
		return claim.Error
	}
	if claim.RowsAffected == 0 {
		return ErrSupplyOrderNotPending
	}
	return nil
}

func refundSupplyOrderBalance(tx *gorm.DB, order *models.SupplyOrder) (*models.Agent, error) {
	var agent models.Agent
	if err := tx.Where("agent_id = ?", order.AgentID).First(&agent).Error; err != nil {
		return nil, err
	}

	result := tx.Model(&models.Agent{}).
		Where("agent_id = ?", agent.AgentID).
		Update("balance", gorm.Expr("balance + ?", order.TotalPrice))
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, gorm.ErrRecordNotFound
	}

	var updatedAgent models.Agent
	if err := tx.Where("agent_id = ?", agent.AgentID).First(&updatedAgent).Error; err != nil {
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
	deleteQuery := s.db.Model(&models.SupplyOrder{}).
		Where("order_id = ? AND status IN ?", order.OrderNo, []string{models.SupplyOrderStatusPending, models.SupplyOrderStatusFailed})
	if order.ID != 0 {
		deleteQuery = deleteQuery.Where(supplyOrderIDPredicate, order.ID)
	}
	result := deleteQuery.Delete(&models.SupplyOrder{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrSupplyOrderNotDeletable
	}
	return nil
}

// RetrySupplyOrder 将失败供货订单重置为待处理。
func (s *AdminSupplyOrderService) RetrySupplyOrder(order *models.SupplyOrder) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		var cancellationCount int64
		if err := tx.Model(&models.BalanceLog{}).
			Where("related_type = ? AND related_id = ? AND type = ?", "supply_order_cancel", order.OrderNo, models.BalanceLogTypeCompensate).
			Count(&cancellationCount).Error; err != nil {
			return err
		}
		if cancellationCount > 0 {
			return ErrSupplyOrderRetryNotAllowed
		}

		retryQuery := tx.Model(&models.SupplyOrder{}).
			Where("order_id = ? AND status = ?", order.OrderNo, models.SupplyOrderStatusFailed)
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
	})
}

func (s *AdminSupplyOrderService) applySupplyOrderFilters(query *gorm.DB, filters AdminSupplyOrderFilters) *gorm.DB {
	if filters.AppID != "" {
		query = query.Where("app_id = ?", filters.AppID)
	}
	if filters.AgentID != "" {
		query = query.Where("agent_id = ?", filters.AgentID)
	}
	if filters.Status != "" && filters.Status != "all" {
		query = query.Where("status = ?", filters.Status)
	}
	if filters.Keyword != "" {
		keyword := kit.SanitizeSearchKeyword(filters.Keyword)
		if keyword != "" {
			query = query.Where("order_id LIKE ? OR agent_name LIKE ? OR product_name LIKE ?", "%"+keyword+"%", "%"+keyword+"%", "%"+keyword+"%")
		}
	}
	return query
}
