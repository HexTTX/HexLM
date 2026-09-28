/******************************************************************************
 *  File: internal/services/agent_portal_service.go
 *  Description: Business service for agent / service, providing AgentAppSummary and related types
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
	"strings"
	"time"

	"hexlm/database/models"

	"gorm.io/gorm"
)

// AgentAppSummary 是代理门户应用概览项。
type AgentAppSummary struct {
	AppID       string `json:"app_id"`
	Name        string `json:"name"`
	Status      string `json:"status"`
	UserCount   int64  `json:"user_count"`
	OnlineCount int64  `json:"online_count"`
}

// AgentPortalDashboardStats 是代理门户仪表盘统计。
type AgentPortalDashboardStats struct {
	TotalOrders     int64
	PendingOrders   int64
	CompletedOrders int64
	MonthSales      float64
	UserCount       int64
	CardCount       int64
	AppCount        int
	RecentOrders    []models.SupplyOrder
}

// AgentPortalService 管理代理门户基础查询。
type AgentPortalService struct {
	db *gorm.DB
}

// NewAgentPortalService 创建代理门户服务实例。允许注入 DB，便于测试；无参时使用默认 DB。
func NewAgentPortalService(db ...*gorm.DB) *AgentPortalService {
	selectedDB := selectServiceDB(db...)
	return &AgentPortalService{db: selectedDB}
}

// WithContext returns a derived service whose database work honors ctx.
// The receiver remains unchanged so shared providers are safe for concurrent
// request-scoped use.
func (s *AgentPortalService) WithContext(ctx context.Context) *AgentPortalService {
	if ctx == nil {
		return s
	}
	scoped := *s
	scoped.db = s.db.WithContext(ctx)
	return &scoped
}

// ListAuthorizedApps 获取代理商已授权且启用代理功能的应用。
func (s *AgentPortalService) ListAuthorizedApps(agent *models.Agent) ([]models.App, error) {
	if agent == nil || len(agent.AuthorizedApps) == 0 {
		return []models.App{}, nil
	}

	var apps []models.App
	if err := s.db.
		Select("app_id", "user_id", "name", "status", "agent_enabled").
		Where("user_id = ? AND agent_enabled = ? AND app_id IN ?", agent.UserID, true, []string(agent.AuthorizedApps)).
		Order("created_at DESC").
		Find(&apps).Error; err != nil {
		return nil, err
	}
	return apps, nil
}

// HasGrant reports whether the owner has granted the agent a delegated write, read from the agent
// record each time so a change takes effect on the next call. An unknown agent has no grants.
func (s *AgentPortalService) HasGrant(agentID, grant string) (bool, error) {
	var agent models.Agent
	err := s.db.Select("agent_id", "granted_cfg").Where("agent_id = ?", agentID).Take(&agent).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return agent.HasGrant(grant), nil
}

// ListAuthorizedAppsContext is the request-scoped variant used by cancellable API paths.
func (s *AgentPortalService) ListAuthorizedAppsContext(ctx context.Context, agent *models.Agent) ([]models.App, error) {
	return s.WithContext(ctx).ListAuthorizedApps(agent)
}

// GetAuthorizedApp 获取代理商已授权的单个应用。未授权、未启用代理或不存在均返回 false。
func (s *AgentPortalService) GetAuthorizedApp(agent *models.Agent, appID string) (*models.App, bool) {
	app, ok, _ := s.GetAuthorizedAppWithError(agent, appID)
	return app, ok
}

// GetAuthorizedAppWithError returns database failures separately from an
// authorization miss so request paths do not turn cancellation into denial.
func (s *AgentPortalService) GetAuthorizedAppWithError(agent *models.Agent, appID string) (*models.App, bool, error) {
	if agent == nil || strings.TrimSpace(appID) == "" {
		return nil, false, nil
	}
	if !agentHasAuthorizedApp(agent, appID) {
		return nil, false, nil
	}

	var app models.App
	if err := s.db.
		Select("app_id", "user_id", "name", "status", "agent_enabled", "default_unbind_quota").
		Where("app_id = ? AND user_id = ? AND agent_enabled = ?", appID, agent.UserID, true).
		First(&app).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, false, nil
		}
		return nil, false, err
	}

	return &app, true, nil
}

// IsAgentAuthorizedForApp 判断代理商是否在授权应用列表中。
func IsAgentAuthorizedForApp(agent *models.Agent, appID string) bool {
	if agent == nil || strings.TrimSpace(appID) == "" {
		return false
	}
	for _, authorizedAppID := range agent.AuthorizedApps {
		if authorizedAppID == appID {
			return true
		}
	}
	return false
}

// BuildAppSummaries 生成代理门户应用概览，包含用户数和在线数。
func (s *AgentPortalService) BuildAppSummaries(agent *models.Agent, apps []models.App, now time.Time) ([]AgentAppSummary, error) {
	if agent == nil || len(apps) == 0 {
		return []AgentAppSummary{}, nil
	}
	if now.IsZero() {
		now = time.Now()
	}

	authorizedApps, err := s.ListAuthorizedApps(agent)
	if err != nil {
		return nil, fmt.Errorf("list agent authorized apps: %w", err)
	}
	authorizedByID := make(map[string]models.App, len(authorizedApps))
	for _, app := range authorizedApps {
		authorizedByID[app.AppID] = app
	}

	appIDs := make([]string, 0, len(apps))
	validatedApps := make([]models.App, 0, len(apps))
	for _, requestedApp := range apps {
		authorizedApp, ok := authorizedByID[requestedApp.AppID]
		if !ok {
			continue
		}
		appIDs = append(appIDs, authorizedApp.AppID)
		validatedApps = append(validatedApps, authorizedApp)
	}
	if len(validatedApps) == 0 {
		return []AgentAppSummary{}, nil
	}

	userCountMap, err := s.countAgentCustomersByApp(appIDs, agent.AgentID)
	if err != nil {
		return nil, fmt.Errorf("count agent customers: %w", err)
	}
	fiveMinAgo := now.Add(-5 * time.Minute)
	onlineCountMap, err := s.countOnlineSessionsByApp(appIDs, agent.AgentID, fiveMinAgo)
	if err != nil {
		return nil, fmt.Errorf("count agent online sessions: %w", err)
	}

	result := make([]AgentAppSummary, 0, len(validatedApps))
	for _, app := range validatedApps {
		result = append(result, AgentAppSummary{
			AppID:       app.AppID,
			Name:        app.Name,
			Status:      app.Status,
			UserCount:   userCountMap[app.AppID],
			OnlineCount: onlineCountMap[app.AppID],
		})
	}
	return result, nil
}

// BuildAppSummariesContext is the request-scoped variant used by cancellable API paths.
func (s *AgentPortalService) BuildAppSummariesContext(ctx context.Context, agent *models.Agent, apps []models.App, now time.Time) ([]AgentAppSummary, error) {
	return s.WithContext(ctx).BuildAppSummaries(agent, apps, now)
}

// GetDashboardStats 获取代理门户仪表盘统计。
func (s *AgentPortalService) GetDashboardStats(agent *models.Agent, appIDs []string, now time.Time) (AgentPortalDashboardStats, error) {
	if agent == nil {
		return AgentPortalDashboardStats{}, nil
	}
	if now.IsZero() {
		now = time.Now()
	}
	appIDs = intersectAgentAuthorizedAppIDs(agent, appIDs)

	var stats AgentPortalDashboardStats
	stats.AppCount = len(appIDs)
	var orderStats struct {
		TotalOrders     int64
		PendingOrders   int64
		CompletedOrders int64
	}
	if err := s.dashboardOrderQuery(agent, appIDs).Select(`
		COUNT(*) AS total_orders,
		COALESCE(SUM(CASE WHEN status = ? THEN 1 ELSE 0 END), 0) AS pending_orders,
		COALESCE(SUM(CASE WHEN status = ? THEN 1 ELSE 0 END), 0) AS completed_orders`,
		models.SupplyOrderStatusPending,
		models.SupplyOrderStatusCompleted,
	).Scan(&orderStats).Error; err != nil {
		return AgentPortalDashboardStats{}, fmt.Errorf("aggregate agent orders: %w", err)
	}
	stats.TotalOrders = orderStats.TotalOrders
	stats.PendingOrders = orderStats.PendingOrders
	stats.CompletedOrders = orderStats.CompletedOrders

	firstOfMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	firstOfNextMonth := firstOfMonth.AddDate(0, 1, 0)
	if err := s.dashboardOrderQuery(agent, appIDs).
		Where("status = ? AND created_at >= ? AND created_at < ?", models.SupplyOrderStatusCompleted, firstOfMonth, firstOfNextMonth).
		Select("COALESCE(SUM(total_price), 0)").
		Scan(&stats.MonthSales).Error; err != nil {
		return AgentPortalDashboardStats{}, fmt.Errorf("sum agent monthly sales: %w", err)
	}

	if len(appIDs) > 0 {
		if err := agentCustomersQuery(s.db, appIDs, agent.AgentID).
			Distinct("redeemed_by_end_user_id").
			Count(&stats.UserCount).Error; err != nil {
			return AgentPortalDashboardStats{}, fmt.Errorf("count agent users: %w", err)
		}
		if err := agentRedeemCodesQuery(s.db, appIDs, agent.AgentID).
			Count(&stats.CardCount).Error; err != nil {
			return AgentPortalDashboardStats{}, fmt.Errorf("count agent cards: %w", err)
		}
	}

	if err := s.dashboardOrderQuery(agent, appIDs).
		Order("created_at DESC").
		Limit(5).
		Find(&stats.RecentOrders).Error; err != nil {
		return AgentPortalDashboardStats{}, fmt.Errorf("list recent agent orders: %w", err)
	}

	return stats, nil
}

func agentHasAuthorizedApp(agent *models.Agent, appID string) bool {
	return IsAgentAuthorizedForApp(agent, appID)
}

func intersectAgentAuthorizedAppIDs(agent *models.Agent, requested []string) []string {
	if agent == nil || len(requested) == 0 || len(agent.AuthorizedApps) == 0 {
		return []string{}
	}
	authorized := make(map[string]struct{}, len(agent.AuthorizedApps))
	for _, appID := range agent.AuthorizedApps {
		if strings.TrimSpace(appID) != "" {
			authorized[appID] = struct{}{}
		}
	}
	result := make([]string, 0, len(requested))
	seen := make(map[string]struct{}, len(requested))
	for _, appID := range requested {
		if _, ok := authorized[appID]; !ok {
			continue
		}
		if _, ok := seen[appID]; ok {
			continue
		}
		seen[appID] = struct{}{}
		result = append(result, appID)
	}
	return result
}

// agentRedeemCodesQuery selects the cards issued under the agent's orders: wholesale cards the
// agent bought and trial cards the agent issued. The order carries the agent, the card its order.
func agentRedeemCodesQuery(db *gorm.DB, appIDs []string, agentID string) *gorm.DB {
	return db.Model(&models.RedeemCode{}).
		Where("app_id IN ?", appIDs).
		Where("purchase_id IN (?)", db.Model(&models.Order{}).Select("order_id").Where("agent_id = ?", agentID))
}

// agentCustomersQuery selects the redemptions of the agent's cards. Whoever redeems one of them is
// a customer the agent brought in; attribution lives on the order, never on the identity.
func agentCustomersQuery(db *gorm.DB, appIDs []string, agentID string) *gorm.DB {
	return agentRedeemCodesQuery(db, appIDs, agentID).Where("redeemed_by_end_user_id IS NOT NULL")
}

func (s *AgentPortalService) countAgentCustomersByApp(appIDs []string, agentID string) (map[string]int64, error) {
	type userCountAgg struct {
		AppID string
		Count int64
	}

	result := make(map[string]int64)
	if len(appIDs) == 0 || agentID == "" {
		return result, nil
	}

	query := agentCustomersQuery(s.db, appIDs, agentID).
		Select("app_id, COUNT(DISTINCT redeemed_by_end_user_id) AS count")

	var aggs []userCountAgg
	if err := query.Group("app_id").Scan(&aggs).Error; err != nil {
		return nil, err
	}
	for _, agg := range aggs {
		result[agg.AppID] = agg.Count
	}
	return result, nil
}

func (s *AgentPortalService) countOnlineSessionsByApp(appIDs []string, agentID string, heartbeatAfter time.Time) (map[string]int64, error) {
	type sessionCountAgg struct {
		AppID string
		Count int64
	}

	result := make(map[string]int64)
	if len(appIDs) == 0 || agentID == "" {
		return result, nil
	}

	customers := agentCustomersQuery(s.db, appIDs, agentID).Select("redeemed_by_end_user_id")
	var aggs []sessionCountAgg
	if err := s.db.Model(&models.Session{}).
		Select("app_id, COUNT(DISTINCT user_id) AS count").
		Where("app_id IN ? AND user_id IN (?)", appIDs, customers).
		Where("status = ? AND last_heartbeat_at > ?", models.SessionStatusOnline, heartbeatAfter).
		Group("app_id").
		Scan(&aggs).Error; err != nil {
		return nil, err
	}
	for _, agg := range aggs {
		result[agg.AppID] = agg.Count
	}
	return result, nil
}

func (s *AgentPortalService) dashboardOrderQuery(agent *models.Agent, appIDs []string) *gorm.DB {
	query := s.db.Model(&models.SupplyOrder{}).
		Where("user_id = ? AND agent_id = ?", agent.UserID, agent.AgentID)
	if len(appIDs) == 0 {
		return query.Where("1 = 0")
	}
	return query.Where("app_id IN ?", appIDs)
}
