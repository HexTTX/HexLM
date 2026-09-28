/******************************************************************************
 *  File: internal/services/agent_portal_order_service.go
 *  Description: Business service for agent / order / service, providing AgentPortalProductStats and related types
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

	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrAgentPortalOrderProductUnavailable      = errors.New("agent portal product unavailable")
	ErrAgentPortalOrderAppUnauthorized         = errors.New("agent portal app unauthorized")
	ErrAgentPortalOrderInvalidDiscount         = errors.New("agent portal invalid discount")
	ErrAgentPortalOrderInsufficientFunds       = errors.New("agent portal insufficient funds")
	ErrAgentPortalOrderConcurrentBalanceChange = errors.New("agent portal concurrent balance change")
)

// AgentPortalProductStats 是代理门户商品统计。
type AgentPortalProductStats struct {
	Total        int64
	Active       int64
	Inactive     int64
	Soldout      int64
	TotalSold    int64
	TotalRevenue float64
}

// AgentPortalSupplyOrderFilters 是代理门户供货订单过滤条件。
type AgentPortalSupplyOrderFilters struct {
	Status  string
	Keyword string
}

// AgentPortalSupplyOrderListResult 是代理门户供货订单列表结果。
type AgentPortalSupplyOrderListResult struct {
	Total int64
	Items []models.SupplyOrder
}

// AgentPortalSupplyOrderStats 是代理门户供货订单统计。
type AgentPortalSupplyOrderStats struct {
	Total       int64
	Pending     int64
	Processing  int64
	Completed   int64
	Failed      int64
	TotalAmount float64
}

// AgentPortalCreateSupplyOrderRequest 是代理门户创建供货订单参数。
type AgentPortalCreateSupplyOrderRequest struct {
	AppID     string
	ProductID string
	Quantity  int
	Remark    string
}

// AgentPortalOrderService 管理代理门户商品与供货订单查询 / 写入。
type AgentPortalOrderService struct {
	db *gorm.DB
}

// NewAgentPortalOrderService 创建代理门户供货订单服务实例。允许注入 DB，便于测试；无参时使用默认 DB。
func NewAgentPortalOrderService(db ...*gorm.DB) *AgentPortalOrderService {
	selectedDB := selectServiceDB(db...)
	return &AgentPortalOrderService{db: selectedDB}
}

// WithContext returns an immutable request-scoped service instance.
func (s *AgentPortalOrderService) WithContext(ctx context.Context) *AgentPortalOrderService {
	if ctx == nil {
		return s
	}
	scoped := *s
	scoped.db = s.db.WithContext(ctx)
	return &scoped
}

// ListProducts 获取代理可购买商品列表。
func (s *AgentPortalOrderService) ListProducts(agent *models.Agent, appID, keyword string) ([]models.Product, error) {
	if agent == nil {
		return nil, ErrAgentPortalOrderAppUnauthorized
	}
	if _, ok, err := (&AgentPortalService{db: s.db}).GetAuthorizedAppWithError(agent, appID); err != nil {
		return nil, err
	} else if !ok {
		return nil, ErrAgentPortalOrderAppUnauthorized
	}

	query := s.db.Model(&models.Product{}).
		Where("app_id = ? AND status = ?", appID, models.ProductStatusActive)

	if keyword != "" {
		keyword = kit.SanitizeSearchKeyword(keyword)
		if keyword != "" {
			query = query.Where("name LIKE ?", "%"+keyword+"%")
		}
	}

	var products []models.Product
	if err := query.Order("sort_order ASC, created_at DESC").Find(&products).Error; err != nil {
		return nil, err
	}
	// A product's sold count covers the whole line; the agent sees only how many he was supplied.
	supplied, err := s.suppliedQuantities(agent, appID)
	if err != nil {
		return nil, err
	}
	for i := range products {
		products[i].Sold = int(supplied[products[i].ProductID])
	}
	return products, nil
}

// suppliedQuantities sums the agent's own completed supply orders on the line by product.
func (s *AgentPortalOrderService) suppliedQuantities(agent *models.Agent, appID string) (map[string]int64, error) {
	var rows []struct {
		ProductID string
		Quantity  int64
	}
	if err := s.supplyOrderBaseQuery(agent.UserID, agent.AgentID, []string{appID}).
		Where("status = ?", models.SupplyOrderStatusCompleted).
		Select("product_id, COALESCE(SUM(quantity), 0) AS quantity").
		Group("product_id").
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	supplied := make(map[string]int64, len(rows))
	for _, row := range rows {
		supplied[row.ProductID] = row.Quantity
	}
	return supplied, nil
}

// GetProductStats 获取代理商品统计：商品数按这条线的商品目录算，销量与销售额只算这个游商自己已完成的供货单。
func (s *AgentPortalOrderService) GetProductStats(agent *models.Agent, appID string) (AgentPortalProductStats, error) {
	var stats AgentPortalProductStats
	if agent == nil {
		return stats, ErrAgentPortalOrderAppUnauthorized
	}
	productCounts := []*int64{&stats.Total, &stats.Active, &stats.Inactive, &stats.Soldout}
	statuses := []string{"", models.ProductStatusActive, models.ProductStatusInactive, models.ProductStatusSoldout}
	for index, status := range statuses {
		query := s.db.Model(&models.Product{}).Where("app_id = ?", appID)
		if status != "" {
			query = query.Where("status = ?", status)
		}
		if err := query.Count(productCounts[index]).Error; err != nil {
			return stats, err
		}
	}
	var sales struct {
		TotalSold    int64
		TotalRevenue float64
	}
	if err := s.supplyOrderBaseQuery(agent.UserID, agent.AgentID, []string{appID}).
		Where("status = ?", models.SupplyOrderStatusCompleted).
		Select("COALESCE(SUM(quantity), 0) AS total_sold, COALESCE(SUM(total_price), 0) AS total_revenue").
		Scan(&sales).Error; err != nil {
		return stats, err
	}
	stats.TotalSold = sales.TotalSold
	stats.TotalRevenue = sales.TotalRevenue
	return stats, nil
}

// ListSupplyOrders 获取代理供货订单列表。
func (s *AgentPortalOrderService) ListSupplyOrders(userID, agentID string, appIDs []string, filters AgentPortalSupplyOrderFilters, page, pageSize int) (*AgentPortalSupplyOrderListResult, error) {
	if len(appIDs) == 0 {
		return &AgentPortalSupplyOrderListResult{Items: []models.SupplyOrder{}}, nil
	}
	page, pageSize = normalizeServicePagination(page, pageSize)

	query := s.applySupplyOrderFilters(s.supplyOrderBaseQuery(userID, agentID, appIDs), filters)

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, err
	}

	var orders []models.SupplyOrder
	if err := query.Order("created_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&orders).Error; err != nil {
		return nil, err
	}

	return &AgentPortalSupplyOrderListResult{Total: total, Items: orders}, nil
}

// GetSupplyOrderStats 获取代理供货订单统计。
func (s *AgentPortalOrderService) GetSupplyOrderStats(userID, agentID string, appIDs []string) (AgentPortalSupplyOrderStats, error) {
	if len(appIDs) == 0 {
		return AgentPortalSupplyOrderStats{}, nil
	}

	var stats AgentPortalSupplyOrderStats
	if err := s.supplyOrderBaseQuery(userID, agentID, appIDs).Select(`
		COUNT(*) AS total,
		COALESCE(SUM(CASE WHEN status = ? THEN 1 ELSE 0 END), 0) AS pending,
		COALESCE(SUM(CASE WHEN status = ? THEN 1 ELSE 0 END), 0) AS processing,
		COALESCE(SUM(CASE WHEN status = ? THEN 1 ELSE 0 END), 0) AS completed,
		COALESCE(SUM(CASE WHEN status = ? THEN 1 ELSE 0 END), 0) AS failed,
		COALESCE(SUM(CASE WHEN status = ? THEN total_price ELSE 0 END), 0) AS total_amount`,
		models.SupplyOrderStatusPending,
		models.SupplyOrderStatusProcessing,
		models.SupplyOrderStatusCompleted,
		models.SupplyOrderStatusFailed,
		models.SupplyOrderStatusCompleted,
	).Scan(&stats).Error; err != nil {
		return AgentPortalSupplyOrderStats{}, err
	}

	return stats, nil
}

// CreateSupplyOrder 创建代理供货订单并扣减余额。
func (s *AgentPortalOrderService) CreateSupplyOrder(agent *models.Agent, req AgentPortalCreateSupplyOrderRequest) (*models.SupplyOrder, error) { // NOSONAR: authorization and order creation stay in one transaction boundary.
	if err := ValidateSupplyOrderQuantity(req.Quantity); err != nil {
		return nil, err
	}

	var product models.Product
	if err := s.db.Where("product_id = ? AND app_id = ? AND status = ?", req.ProductID, req.AppID, models.ProductStatusActive).First(&product).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrAgentPortalOrderProductUnavailable
		}
		return nil, err
	}
	if err := ValidateProductCardContract(ProductCardContractFromProduct(&product)); err != nil {
		return nil, err
	}

	if agent.DiscountRate <= 0 || agent.DiscountRate > 100 {
		return nil, ErrAgentPortalOrderInvalidDiscount
	}

	unitPrice := product.Price * agent.DiscountRate / 100
	totalPrice := unitPrice * float64(req.Quantity)
	if agent.Balance < totalPrice {
		return nil, ErrAgentPortalOrderInsufficientFunds
	}

	var order models.SupplyOrder
	for attempt := 0; attempt < createSupplyOrderMaxAttempts; attempt++ {
		err := s.db.Transaction(func(tx *gorm.DB) error {
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("product_id = ? AND app_id = ? AND status = ?", req.ProductID, req.AppID, models.ProductStatusActive).First(&product).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return ErrAgentPortalOrderProductUnavailable
				}
				return err
			}
			if err := ValidateProductCardContract(ProductCardContractFromProduct(&product)); err != nil {
				return err
			}
			unitPrice = product.Price * agent.DiscountRate / 100
			totalPrice = unitPrice * float64(req.Quantity)

			result := tx.Model(&models.Agent{}).
				Where("agent_id = ? AND balance >= ?", agent.AgentID, totalPrice).
				Update("balance", gorm.Expr("balance - ?", totalPrice))
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected == 0 {
				return ErrAgentPortalOrderConcurrentBalanceChange
			}

			var updatedAgent models.Agent
			if err := tx.Where("agent_id = ?", agent.AgentID).First(&updatedAgent).Error; err != nil {
				return err
			}

			order = models.SupplyOrder{
				OrderNo:           GenerateSupplyOrderNoForService(),
				UserID:            agent.UserID,
				AppID:             req.AppID,
				AgentID:           agent.AgentID,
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
				Quantity:          req.Quantity,
				UnitPrice:         unitPrice,
				TotalPrice:        totalPrice,
				Status:            models.SupplyOrderStatusPending,
				Remark:            req.Remark,
			}
			if err := tx.Create(&order).Error; err != nil {
				return err
			}

			balanceLog := models.BalanceLog{
				LogID:         uuid.New().String(),
				UserID:        agent.UserID,
				AppID:         req.AppID,
				LicenseUserID: agent.AgentID,
				Username:      agent.Name,
				Type:          models.BalanceLogTypeConsume,
				MoneyChange:   -totalPrice,
				BeforeMoney:   updatedAgent.Balance + totalPrice,
				AfterMoney:    updatedAgent.Balance,
				RelatedType:   "agent_supply_order",
				RelatedID:     order.OrderNo,
				Remark:        "代理自助创建供货订单",
			}
			return tx.Create(&balanceLog).Error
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

func (s *AgentPortalOrderService) supplyOrderBaseQuery(userID, agentID string, appIDs []string) *gorm.DB {
	return s.db.Model(&models.SupplyOrder{}).
		Where("user_id = ? AND agent_id = ? AND app_id IN ?", userID, agentID, appIDs)
}

func (s *AgentPortalOrderService) applySupplyOrderFilters(query *gorm.DB, filters AgentPortalSupplyOrderFilters) *gorm.DB {
	if filters.Status != "" && filters.Status != "all" {
		query = query.Where("status = ?", filters.Status)
	}

	if filters.Keyword != "" {
		keyword := kit.SanitizeSearchKeyword(filters.Keyword)
		if keyword != "" {
			query = query.Where("order_id LIKE ? OR product_name LIKE ?", "%"+keyword+"%", "%"+keyword+"%")
		}
	}

	return query
}
