/******************************************************************************
 *  File: internal/services/agent_portal_finance_service.go
 *  Description: Business service for agent / service, providing AgentPortalSalesStats and related types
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
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const supplyOrderStatusCondition = "status = ?"

const maxAgentPortalFinancePaginationOffset = 10_000

// AgentPortalSalesStats 是代理门户销售统计。
type AgentPortalSalesStats struct {
	TotalSales      float64
	TotalOrders     int64
	CompletedOrders int64
	PendingOrders   int64
}

// AgentPortalSalesFilters 是代理门户销售记录过滤条件。
type AgentPortalSalesFilters struct {
	Keyword   string
	Status    string
	StartDate *time.Time
	EndDate   *time.Time
}

// AgentPortalSalesListResult 是代理门户销售记录列表结果。
type AgentPortalSalesListResult struct {
	Total int64
	Items []models.SupplyOrder
}

// AgentPortalBalanceFilters 是代理门户余额记录过滤条件。
type AgentPortalBalanceFilters struct {
	Keyword string
	Type    string
}

// AgentPortalBalanceRecord 是代理门户余额记录展示项。
type AgentPortalBalanceRecord struct {
	ID           string  `json:"id"`
	Type         string  `json:"type"`
	Amount       float64 `json:"amount"`
	BalanceAfter float64 `json:"balance_after"`
	Description  string  `json:"description"`
	CreatedAt    string  `json:"created_at"`
}

// AgentPortalBalanceRecordListResult 是代理门户余额记录列表结果。
type AgentPortalBalanceRecordListResult struct {
	Total int64
	Items []AgentPortalBalanceRecord
}

// AgentPortalBalanceStats 是代理门户余额统计。
//
// TotalIncome and TotalExpense intentionally use the completed supply-order
// volume. The existing portal treats completed supply orders as both the
// agent's sales total and balance expense approximation because it has no
// dedicated balance ledger yet.
type AgentPortalBalanceStats struct {
	Balance      float64
	TotalIncome  float64
	TotalExpense float64
}

// AgentPortalFinanceService 管理代理门户财务只读查询。
type AgentPortalFinanceService struct {
	db *gorm.DB
}

// NewAgentPortalFinanceService 创建代理门户财务服务实例。允许注入 DB，便于测试；无参时使用默认 DB。
func NewAgentPortalFinanceService(db ...*gorm.DB) *AgentPortalFinanceService {
	selectedDB := selectServiceDB(db...)
	return &AgentPortalFinanceService{db: selectedDB}
}

// WithContext returns an immutable request-scoped service instance.
func (s *AgentPortalFinanceService) WithContext(ctx context.Context) *AgentPortalFinanceService {
	if ctx == nil {
		return s
	}
	scoped := *s
	scoped.db = s.db.WithContext(ctx)
	return &scoped
}

// GetSalesStats 获取代理销售统计。
func (s *AgentPortalFinanceService) GetSalesStats(userID, agentID string, appIDs []string) (AgentPortalSalesStats, error) {
	if userID == "" || agentID == "" || len(appIDs) == 0 {
		return AgentPortalSalesStats{}, nil
	}

	var stats AgentPortalSalesStats
	if err := s.salesBaseQuery(userID, agentID, appIDs).Select(`
		COUNT(*) AS total_orders,
		COALESCE(SUM(CASE WHEN status = ? THEN 1 ELSE 0 END), 0) AS completed_orders,
		COALESCE(SUM(CASE WHEN status = ? THEN 1 ELSE 0 END), 0) AS pending_orders,
		COALESCE(SUM(CASE WHEN status = ? THEN total_price ELSE 0 END), 0) AS total_sales`,
		models.SupplyOrderStatusCompleted,
		models.SupplyOrderStatusPending,
		models.SupplyOrderStatusCompleted,
	).Scan(&stats).Error; err != nil {
		return AgentPortalSalesStats{}, err
	}

	return stats, nil
}

// ListSalesRecords 获取代理销售记录。
func (s *AgentPortalFinanceService) ListSalesRecords(userID, agentID string, appIDs []string, filters AgentPortalSalesFilters, page, pageSize int) (*AgentPortalSalesListResult, error) {
	if userID == "" || agentID == "" || len(appIDs) == 0 {
		return &AgentPortalSalesListResult{Items: []models.SupplyOrder{}}, nil
	}
	page, pageSize = normalizeAgentPortalFinancePage(page, pageSize)

	query := applyAgentPortalSalesFilters(s.salesBaseQuery(userID, agentID, appIDs), filters)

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

	return &AgentPortalSalesListResult{Total: total, Items: orders}, nil
}

// GetTotalExpense 获取代理已完成供货订单支出总额。
func (s *AgentPortalFinanceService) GetTotalExpense(userID, agentID string) (float64, error) {
	if userID == "" || agentID == "" {
		return 0, nil
	}

	var totalExpense float64
	if err := s.db.Model(&models.SupplyOrder{}).
		Where("user_id = ? AND agent_id = ? AND status = ?", userID, agentID, models.SupplyOrderStatusCompleted).
		Select("COALESCE(SUM(total_price), 0)").
		Scan(&totalExpense).Error; err != nil {
		return 0, err
	}
	return totalExpense, nil
}

// GetBalanceStatsForApps returns the current agent balance together with the
// completed supply-order aggregate limited to a non-empty authorized app set.
// The balance belongs to the agent account, while the historical amounts are
// limited in SQL so scoped integrations cannot infer out-of-scope activity.
func (s *AgentPortalFinanceService) GetBalanceStatsForApps(userID, agentID string, appIDs []string) (AgentPortalBalanceStats, error) {
	if userID == "" || agentID == "" {
		return AgentPortalBalanceStats{}, nil
	}
	if len(appIDs) == 0 {
		return AgentPortalBalanceStats{}, nil
	}

	balance, err := s.GetAgentBalance(userID, agentID)
	if err != nil {
		return AgentPortalBalanceStats{}, err
	}
	stats := AgentPortalBalanceStats{Balance: balance}

	var historical struct {
		TotalIncome  float64
		TotalExpense float64
	}
	if err := s.salesBaseQuery(userID, agentID, appIDs).
		Where(supplyOrderStatusCondition, models.SupplyOrderStatusCompleted).
		Select("COALESCE(SUM(total_price), 0) AS total_income, COALESCE(SUM(total_price), 0) AS total_expense").
		Scan(&historical).Error; err != nil {
		return AgentPortalBalanceStats{}, err
	}
	stats.TotalIncome = historical.TotalIncome
	stats.TotalExpense = historical.TotalExpense
	return stats, nil
}

// GetBalanceStatsForAuthorizedApps resolves the agent's current authorization
// and performs the balance and historical aggregate under one transaction.
func (s *AgentPortalFinanceService) GetBalanceStatsForAuthorizedApps(userID, agentID string) (AgentPortalBalanceStats, error) {
	var stats AgentPortalBalanceStats
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var agent models.Agent
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("user_id = ? AND agent_id = ?", userID, agentID).First(&agent).Error; err != nil {
			return err
		}
		authorizedApps := []string(agent.AuthorizedApps)
		if len(authorizedApps) == 0 {
			return nil
		}
		var appIDs []string
		if err := tx.Model(&models.App{}).Where("user_id = ? AND agent_enabled = ? AND app_id IN ?", userID, true, authorizedApps).Pluck("app_id", &appIDs).Error; err != nil {
			return err
		}
		if len(appIDs) == 0 {
			return nil
		}
		stats.Balance = agent.Balance
		var historical struct{ TotalIncome, TotalExpense float64 }
		if err := tx.Model(&models.SupplyOrder{}).Where("user_id = ? AND agent_id = ? AND app_id IN ? AND status = ?", userID, agentID, appIDs, models.SupplyOrderStatusCompleted).
			Select("COALESCE(SUM(total_price), 0) AS total_income, COALESCE(SUM(total_price), 0) AS total_expense").Scan(&historical).Error; err != nil {
			return err
		}
		stats.TotalIncome, stats.TotalExpense = historical.TotalIncome, historical.TotalExpense
		return nil
	})
	return stats, err
}

// ListBalanceRecords 从已完成供货订单生成余额支出记录。
//
// This preserves the existing agent portal behavior, which lists every
// completed order owned by the agent. Scoped callers such as MCP must use
// ListBalanceRecordsForApps so their authorized application set is enforced
// in the database query.
func (s *AgentPortalFinanceService) ListBalanceRecords(userID, agentID string, balanceAfter float64, filters AgentPortalBalanceFilters, page, pageSize int) (*AgentPortalBalanceRecordListResult, error) {
	return s.listBalanceRecords(s.db.Model(&models.SupplyOrder{}).
		Where("user_id = ? AND agent_id = ? AND status = ?", userID, agentID, models.SupplyOrderStatusCompleted), userID, agentID, balanceAfter, filters, page, pageSize)
}

// ListBalanceRecordsForApps returns balance records only from a non-empty,
// already-authorized application set. It is intended for scoped integrations
// whose application scope must be enforced below the transport layer.
func (s *AgentPortalFinanceService) ListBalanceRecordsForApps(userID, agentID string, appIDs []string, balanceAfter float64, filters AgentPortalBalanceFilters, page, pageSize int) (*AgentPortalBalanceRecordListResult, error) {
	if len(appIDs) == 0 {
		return &AgentPortalBalanceRecordListResult{Items: []AgentPortalBalanceRecord{}}, nil
	}
	return s.listBalanceRecords(s.salesBaseQuery(userID, agentID, appIDs).
		Where(supplyOrderStatusCondition, models.SupplyOrderStatusCompleted), userID, agentID, balanceAfter, filters, page, pageSize)
}

// GetAgentBalance reads the current balance for one agent owned by userID.
// The owner predicate keeps scoped callers from resolving another owner's
// financial data through an arbitrary agent ID.
func (s *AgentPortalFinanceService) GetAgentBalance(userID, agentID string) (float64, error) {
	if userID == "" || agentID == "" {
		return 0, nil
	}

	var agent models.Agent
	if err := s.db.Select("balance").Where("user_id = ? AND agent_id = ?", userID, agentID).First(&agent).Error; err != nil {
		return 0, err
	}
	return agent.Balance, nil
}

func (s *AgentPortalFinanceService) listBalanceRecords(query *gorm.DB, userID, agentID string, balanceAfter float64, filters AgentPortalBalanceFilters, page, pageSize int) (*AgentPortalBalanceRecordListResult, error) {
	if userID == "" || agentID == "" {
		return &AgentPortalBalanceRecordListResult{Items: []AgentPortalBalanceRecord{}}, nil
	}
	if filters.Type != "" && filters.Type != "all" && filters.Type != "expense" {
		return &AgentPortalBalanceRecordListResult{Items: []AgentPortalBalanceRecord{}}, nil
	}
	page, pageSize = normalizeAgentPortalFinancePage(page, pageSize)

	if keyword := kit.SanitizeSearchKeyword(filters.Keyword); keyword != "" {
		query = query.Where("order_id LIKE ? OR product_name LIKE ?", "%"+keyword+"%", "%"+keyword+"%")
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, err
	}

	offset := (page - 1) * pageSize
	var orders []models.SupplyOrder
	if err := query.Order("created_at DESC, supply_order_id DESC").
		Limit(offset + pageSize).
		Find(&orders).Error; err != nil {
		return nil, err
	}
	if offset >= len(orders) {
		return &AgentPortalBalanceRecordListResult{Total: total, Items: []AgentPortalBalanceRecord{}}, nil
	}
	pageOrders := orders[offset:]
	if len(pageOrders) > pageSize {
		pageOrders = pageOrders[:pageSize]
	}

	currentBalance := balanceAfter
	for _, order := range orders[:offset] {
		currentBalance += order.TotalPrice
	}
	records := make([]AgentPortalBalanceRecord, 0, len(pageOrders))
	for _, order := range pageOrders {
		records = append(records, AgentPortalBalanceRecord{
			ID:           order.OrderNo,
			Type:         "expense",
			Amount:       order.TotalPrice,
			BalanceAfter: currentBalance,
			Description:  "采购商品: " + order.ProductName,
			CreatedAt:    order.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		})
		currentBalance += order.TotalPrice
	}

	return &AgentPortalBalanceRecordListResult{Total: total, Items: records}, nil
}

func normalizeAgentPortalFinancePage(page, pageSize int) (int, int) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	maxPage := maxAgentPortalFinancePaginationOffset/pageSize + 1
	if page > maxPage {
		page = maxPage
	}
	return page, pageSize
}

func (s *AgentPortalFinanceService) salesBaseQuery(userID, agentID string, appIDs []string) *gorm.DB {
	return s.db.Model(&models.SupplyOrder{}).
		Where("user_id = ? AND agent_id = ? AND app_id IN ?", userID, agentID, appIDs)
}

func applyAgentPortalSalesFilters(query *gorm.DB, filters AgentPortalSalesFilters) *gorm.DB {
	if keyword := kit.SanitizeSearchKeyword(filters.Keyword); keyword != "" {
		query = query.Where("order_id LIKE ? OR product_name LIKE ?", "%"+keyword+"%", "%"+keyword+"%")
	}
	if filters.Status != "" {
		query = query.Where(supplyOrderStatusCondition, filters.Status)
	}
	if filters.StartDate != nil {
		query = query.Where("created_at >= ?", *filters.StartDate)
	}
	if filters.EndDate != nil {
		query = query.Where("created_at < ?", filters.EndDate.AddDate(0, 0, 1))
	}
	return query
}
