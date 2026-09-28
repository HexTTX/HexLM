/******************************************************************************
 *  File: internal/services/dashboard_service.go
 *  Description: Business service for dashboard / service, providing DashboardStats and related types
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
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"hexlm/database/models"
	"hexlm/internal/biztime"

	"gorm.io/gorm"
)

const (
	dashboardAppScope          = "app_id IN ?"
	dashboardAppStatusScope    = "app_id IN ? AND status = ?"
	dashboardAppStatusesScope  = "app_id IN ? AND status IN ?"
	dashboardPaidAtScope       = "app_id IN ? AND status IN ? AND paid_at >= ? AND paid_at < ?"
	dashboardRevenueExpression = "COALESCE(SUM(total_amount), 0)"
)

// DashboardStats 仪表盘统计响应。
type DashboardStats struct {
	TotalApps   int64 `json:"total_apps"`
	ActiveApps  int64 `json:"active_apps"`
	TotalUsers  int64 `json:"total_users"`
	OnlineUsers int64 `json:"online_users"`

	TodayNewUsers    int64 `json:"today_new_users"`
	TodayActiveUsers int64 `json:"today_active_users"`

	YesterdayNewUsers int64 `json:"yesterday_new_users"`

	UserGrowth   float64 `json:"user_growth"`
	OnlineChange float64 `json:"online_change"`
}

// RealtimeStats 实时统计。
type RealtimeStats struct {
	OnlineUsers int64            `json:"online_users"`
	AppStats    []AppOnlineStats `json:"app_stats"`
}

// AppOnlineStats 应用在线统计。
type AppOnlineStats struct {
	AppID       string `json:"app_id"`
	AppName     string `json:"app_name"`
	OnlineCount int64  `json:"online_count"`
}

// DashboardService 管理后台仪表盘统计服务。
type DashboardService struct {
	db *gorm.DB
}

// NewDashboardService 创建仪表盘统计服务实例。允许注入 DB，便于测试；无参时使用默认 DB。
func NewDashboardService(db ...*gorm.DB) *DashboardService {
	selectedDB := selectServiceDB(db...)
	return &DashboardService{db: selectedDB}
}

// DB 返回底层数据库连接，供 handler 层复用。
func (s *DashboardService) DB() *gorm.DB {
	return s.db
}

func (s *DashboardService) runAggregateQuery(wg *sync.WaitGroup, task func()) {
	if s.db.Name() == "sqlite" {
		task()
		return
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		task()
	}()
}

// WithContext returns a service whose database work honors the supplied request context.
func (s *DashboardService) WithContext(ctx context.Context) *DashboardService {
	if ctx == nil {
		return s
	}
	return &DashboardService{db: s.db.WithContext(ctx)}
}

// onlineTerminalUsersQuery counts the identities with an online terminal session on the given
// lines. The owner console's own sessions sit on a line of their own and never match.
const onlineTerminalUsersQuery = "SELECT COUNT(DISTINCT user_id) FROM sessions WHERE app_id IN ? AND status = ?"

// agentCustomerIDs selects the identities an agent brought in on the given lines: whoever redeemed
// a card from his trial or wholesale batches, the same attribution as his user profile page.
func agentCustomerIDs(db *gorm.DB, appIDs []string, agentID string) *gorm.DB {
	return agentCustomersQuery(db, appIDs, agentID).Select("redeemed_by_end_user_id")
}

// GetDashboardStats 获取基础仪表盘统计。
func (s *DashboardService) GetDashboardStats(userID string, now time.Time) (DashboardStats, error) {
	now = now.UTC()
	var stats DashboardStats
	appIDs, err := s.appIDsForUser(userID)
	if err != nil {
		return DashboardStats{}, fmt.Errorf("query dashboard applications: %w", err)
	}
	if len(appIDs) == 0 {
		return stats, nil
	}

	var wg sync.WaitGroup
	var mu sync.Mutex
	var queryErr error

	todayStart := biztime.GetBizDayStart(now)
	tomorrowStart := todayStart.AddDate(0, 0, 1)
	yesterdayStart := todayStart.AddDate(0, 0, -1)
	cutoff := now.Add(-120 * time.Second)
	previousOnlineAt := now.Add(-24 * time.Hour)
	previousOnlineCutoff := previousOnlineAt.Add(-120 * time.Second)

	queryInt64 := func(target *int64, query string, args ...interface{}) {
		execute := func() {
			var result int64
			resultQuery := s.db.Raw(query, args...).Scan(&result)

			mu.Lock()
			if resultQuery.Error != nil && queryErr == nil {
				queryErr = resultQuery.Error
			} else if resultQuery.Error == nil {
				*target = result
			}
			mu.Unlock()
		}
		if s.db.Name() == "sqlite" {
			execute()
			return
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			execute()
		}()
	}

	queryInt64(&stats.TotalApps, "SELECT COUNT(*) FROM apps WHERE user_id = ? AND deleted_at IS NULL", userID)
	queryInt64(&stats.ActiveApps, "SELECT COUNT(*) FROM apps WHERE user_id = ? AND deleted_at IS NULL AND status = ?", userID, "active")
	queryInt64(&stats.TotalUsers, "SELECT COUNT(*) FROM end_users WHERE app_id IN ?", appIDs)
	queryInt64(&stats.OnlineUsers, onlineTerminalUsersQuery+" AND last_heartbeat_at > ?", appIDs, models.SessionStatusOnline, cutoff)
	var previousOnlineUsers int64
	queryInt64(&previousOnlineUsers, onlineTerminalUsersQuery+" AND last_heartbeat_at > ? AND last_heartbeat_at <= ?", appIDs, models.SessionStatusOnline, previousOnlineCutoff, previousOnlineAt)
	queryInt64(&stats.TodayNewUsers, "SELECT COUNT(*) FROM end_users WHERE app_id IN ? AND created_at >= ? AND created_at < ?", appIDs, todayStart.UTC(), tomorrowStart.UTC())
	// Active means authenticated or rebuilt a session; heartbeats never touch last_seen_at.
	queryInt64(&stats.TodayActiveUsers, "SELECT COUNT(*) FROM end_users WHERE app_id IN ? AND last_seen_at >= ? AND last_seen_at < ?", appIDs, todayStart.UTC(), tomorrowStart.UTC())
	queryInt64(&stats.YesterdayNewUsers, "SELECT COUNT(*) FROM end_users WHERE app_id IN ? AND created_at >= ? AND created_at < ?", appIDs, yesterdayStart.UTC(), todayStart.UTC())

	wg.Wait()
	if queryErr != nil {
		return DashboardStats{}, fmt.Errorf("query dashboard statistics: %w", queryErr)
	}

	if stats.YesterdayNewUsers > 0 {
		stats.UserGrowth = float64(stats.TodayNewUsers-stats.YesterdayNewUsers) / float64(stats.YesterdayNewUsers) * 100
	}
	if previousOnlineUsers > 0 {
		stats.OnlineChange = float64(stats.OnlineUsers-previousOnlineUsers) / float64(previousOnlineUsers) * 100
	} else if stats.OnlineUsers > 0 {
		stats.OnlineChange = 100
	}

	return stats, nil
}

// TrendPoint 趋势图单个数据点。
type TrendPoint struct {
	Time     time.Time `json:"time"`
	Requests int64     `json:"requests"`
	Users    int64     `json:"users"`
	IPs      int64     `json:"ips"`
}

// TrendResponse 趋势图响应。
type TrendResponse struct {
	Points []TrendPoint `json:"points"`
}

// periodConfig 时间段参数配置。
type periodConfig struct {
	duration   time.Duration
	bucketSize time.Duration
}

var periodConfigs = map[string]periodConfig{
	"1h":  {duration: 1 * time.Hour, bucketSize: 5 * time.Minute},
	"6h":  {duration: 6 * time.Hour, bucketSize: 15 * time.Minute},
	"24h": {duration: 24 * time.Hour, bucketSize: 1 * time.Hour},
	"7d":  {duration: 7 * 24 * time.Hour, bucketSize: 6 * time.Hour},
	"30d": {duration: 30 * 24 * time.Hour, bucketSize: 24 * time.Hour},
}

// GetTrends 获取请求趋势数据。
func (s *DashboardService) GetTrends(appIDs []string, period string, now time.Time) (TrendResponse, error) {
	return s.trends(appIDs, "", period, now)
}

// GetAgentTrends is GetTrends over the login records of the agent's own customers only.
func (s *DashboardService) GetAgentTrends(appIDs []string, agentID, period string, now time.Time) (TrendResponse, error) {
	if agentID == "" {
		appIDs = nil
	}
	return s.trends(appIDs, agentID, period, now)
}

// trends counts login records by time bucket; a non-empty agentID keeps only his customers' records.
func (s *DashboardService) trends(appIDs []string, agentID, period string, now time.Time) (TrendResponse, error) {
	now = now.UTC()
	cfg, ok := periodConfigs[period]
	if !ok {
		cfg = periodConfigs["24h"]
	}

	if len(appIDs) == 0 {
		return TrendResponse{Points: []TrendPoint{}}, nil
	}

	start := now.Add(-cfg.duration)
	bucketSeconds := int64(cfg.bucketSize.Seconds())

	type row struct {
		Bucket   int64
		Requests int64
		Users    int64
		IPs      int64
	}

	customerFilter := ""
	args := []any{bucketSeconds, bucketSeconds, appIDs, start, now}
	if agentID != "" {
		customerFilter = " AND user_id IN (?)"
		args = append(args, agentCustomerIDs(s.db, appIDs, agentID))
	}

	var rows []row
	result := s.db.Raw(fmt.Sprintf(`
		SELECT
			%s,
			COUNT(*) AS requests,
			COUNT(DISTINCT user_id) AS users,
			COUNT(DISTINCT ip) AS ips
		FROM login_logs
		WHERE app_id IN ? AND created_at >= ? AND created_at < ? AND deleted_at IS NULL%s
		GROUP BY bucket
		ORDER BY bucket
	`, trendBucketExpression(s.db, "created_at"), customerFilter), args...).Scan(&rows)
	if result.Error != nil {
		return TrendResponse{}, fmt.Errorf("query request trends: %w", result.Error)
	}

	rowMap := make(map[int64]row, len(rows))
	for _, r := range rows {
		rowMap[r.Bucket] = r
	}

	startBucket := (start.Unix() / bucketSeconds) * bucketSeconds
	endBucket := (now.Unix() / bucketSeconds) * bucketSeconds
	numBuckets := int((endBucket-startBucket)/bucketSeconds) + 1
	points := make([]TrendPoint, 0, numBuckets)

	for b := startBucket; b <= endBucket; b += bucketSeconds {
		p := TrendPoint{Time: time.Unix(b, 0).UTC()}
		if r, exists := rowMap[b]; exists {
			p.Requests = r.Requests
			p.Users = r.Users
			p.IPs = r.IPs
		}
		points = append(points, p)
	}

	return TrendResponse{Points: points}, nil
}

// GetRealtimeStats 获取实时应用在线统计。
func (s *DashboardService) GetRealtimeStats(userID string, now time.Time) (RealtimeStats, error) {
	now = now.UTC()
	var apps []models.App
	if err := s.db.Where("user_id = ? AND status = ?", userID, "active").Find(&apps).Error; err != nil {
		return RealtimeStats{}, fmt.Errorf("query active applications: %w", err)
	}

	stats := RealtimeStats{
		AppStats: make([]AppOnlineStats, len(apps)),
	}

	for i, app := range apps {
		onlineCount, err := s.getOnlineCount(app.AppID, app.HeartbeatInterval, now)
		if err != nil {
			return RealtimeStats{}, fmt.Errorf("query application online users: %w", err)
		}
		stats.AppStats[i] = AppOnlineStats{
			AppID:       app.AppID,
			AppName:     app.Name,
			OnlineCount: onlineCount,
		}
		stats.OnlineUsers += onlineCount
	}

	return stats, nil
}

func (s *DashboardService) appIDsForUser(userID string) ([]string, error) {
	var appIDs []string
	if err := s.db.Model(&models.App{}).Where("user_id = ?", userID).Pluck("app_id", &appIDs).Error; err != nil {
		return nil, err
	}
	return appIDs, nil
}

func (s *DashboardService) getOnlineCount(appID string, heartbeatInterval int, now time.Time) (int64, error) {
	if heartbeatInterval <= 0 {
		heartbeatInterval = 60
	}

	var count int64
	timeout := heartbeatInterval * 2
	cutoff := now.Add(-time.Duration(timeout) * time.Second)
	if err := s.db.Model(&models.Session{}).
		Where("app_id = ? AND status = ? AND last_heartbeat_at > ?", appID, models.SessionStatusOnline, cutoff).
		Distinct("user_id").
		Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

// RegionItem 地区分布项。
type RegionItem struct {
	Name    string  `json:"name"`
	Count   int64   `json:"count"`
	Percent float64 `json:"percent"`
}

// RegionDistributionResponse 地区分布响应。
type RegionDistributionResponse struct {
	Regions []RegionItem `json:"regions"`
	Total   int64        `json:"total"`
}

// GetRegionDistribution 获取地区分布数据。
// province 为空时按省份/国家聚合；指定国内省份后按城市聚合。
func (s *DashboardService) GetRegionDistribution(appIDs []string, period string, scope string, now time.Time, province ...string) (RegionDistributionResponse, error) {
	return s.regionDistribution(appIDs, "", period, scope, now, province...)
}

// GetAgentRegionDistribution is GetRegionDistribution over the login records of the agent's own
// customers only.
func (s *DashboardService) GetAgentRegionDistribution(appIDs []string, agentID, period, scope string, now time.Time, province ...string) (RegionDistributionResponse, error) {
	if agentID == "" {
		appIDs = nil
	}
	return s.regionDistribution(appIDs, agentID, period, scope, now, province...)
}

func (s *DashboardService) regionDistribution(appIDs []string, agentID, period, scope string, now time.Time, province ...string) (RegionDistributionResponse, error) {
	now = now.UTC()
	if len(appIDs) == 0 {
		return RegionDistributionResponse{Regions: []RegionItem{}}, nil
	}

	ipSvc := GetIPRegionService()
	if ipSvc == nil {
		return RegionDistributionResponse{Regions: []RegionItem{}}, nil
	}

	cfg, ok := periodConfigs[period]
	if !ok {
		cfg = periodConfigs["24h"]
	}
	start := now.Add(-cfg.duration)

	var ips []string
	query := s.db.Model(&models.LoginLog{}).
		Where(dashboardAppScope+" AND created_at >= ? AND created_at < ? AND deleted_at IS NULL AND ip != ''", appIDs, start, now)
	if agentID != "" {
		query = query.Where("user_id IN (?)", agentCustomerIDs(s.db, appIDs, agentID))
	}
	if err := query.Pluck("ip", &ips).Error; err != nil {
		return RegionDistributionResponse{}, fmt.Errorf("query region distribution IPs: %w", err)
	}

	requestedProvince := ""
	if len(province) > 0 {
		requestedProvince = province[0]
	}
	counts := make(map[string]int64)
	var total int64
	for _, ip := range ips {
		region := ipSvc.Resolve(ip)
		if requestedProvince != "" {
			if scope != "domestic" || !dashboardProvinceMatches(region.Province, requestedProvince) {
				continue
			}
		}
		counts[dashboardRegionName(region, scope, requestedProvince)]++
		total++
	}

	if requestedProvince != "" {
		return RegionDistributionResponse{Regions: dashboardRegionItemsWithLimit(counts, total, 0), Total: total}, nil
	}
	return RegionDistributionResponse{Regions: dashboardRegionItems(counts, total), Total: total}, nil
}

func dashboardRegionName(result IPRegionResult, scope string, province ...string) string {
	if scope == "international" {
		if result.Country != "" {
			return result.Country
		}
		return "未知"
	}
	if result.Country == "中国" {
		if len(province) > 0 && strings.TrimSpace(province[0]) != "" {
			if result.City != "" {
				return result.City
			}
			return "未知"
		}
		if result.Province != "" {
			return result.Province
		}
		return "未知"
	}
	if result.Country != "" {
		return "海外"
	}
	return "未知"
}

func dashboardProvinceMatches(actual, requested string) bool {
	actual = compactChinesePlace(actual)
	requested = compactChinesePlace(requested)
	return actual != "" && requested != "" && actual == requested
}

func dashboardRegionItems(counts map[string]int64, total int64) []RegionItem {
	return dashboardRegionItemsWithLimit(counts, total, 10)
}

func dashboardRegionItemsWithLimit(counts map[string]int64, total int64, limit int) []RegionItem {
	type regionCount struct {
		name  string
		count int64
	}
	sorted := make([]regionCount, 0, len(counts))
	for name, count := range counts {
		sorted = append(sorted, regionCount{name: name, count: count})
	}
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].count > sorted[j].count
	})

	if limit <= 0 || limit > len(sorted) {
		limit = len(sorted)
	}
	regions := make([]RegionItem, limit)
	for i := range regions {
		percent := float64(0)
		if total > 0 {
			percent = float64(sorted[i].count) / float64(total) * 100
		}
		regions[i] = RegionItem{
			Name:    sorted[i].name,
			Count:   sorted[i].count,
			Percent: math.Round(percent*10) / 10,
		}
	}
	return regions
}

// UserStatsResponse 用户统计响应。
type UserStatsResponse struct {
	TotalUsers  int64 `json:"total_users"`
	ActiveUsers int64 `json:"active_users"`
	NewUsers    int64 `json:"new_users"`
	OnlineUsers int64 `json:"online_users"`
}

// GetUserStats 获取用户统计数据。
func (s *DashboardService) GetUserStats(appIDs []string, period string, now time.Time) (UserStatsResponse, error) {
	return s.userStats(appIDs, "", period, now)
}

// GetAgentUserStats is GetUserStats over the agent's own customers only.
func (s *DashboardService) GetAgentUserStats(appIDs []string, agentID, period string, now time.Time) (UserStatsResponse, error) {
	if agentID == "" {
		appIDs = nil
	}
	return s.userStats(appIDs, agentID, period, now)
}

func (s *DashboardService) userStats(appIDs []string, agentID, period string, now time.Time) (UserStatsResponse, error) {
	now = now.UTC()
	if len(appIDs) == 0 {
		return UserStatsResponse{}, nil
	}

	cfg, ok := periodConfigs[period]
	if !ok {
		cfg = periodConfigs["24h"]
	}
	start := now.Add(-cfg.duration)
	cutoff := now.Add(-120 * time.Second)

	var stats UserStatsResponse
	var wg sync.WaitGroup
	var mu sync.Mutex
	var queryErr error

	queryInt64 := func(target *int64, query string, args ...interface{}) {
		s.runAggregateQuery(&wg, func() {
			var result int64
			resultQuery := s.db.Raw(query, args...).Scan(&result)
			mu.Lock()
			if resultQuery.Error != nil && queryErr == nil {
				queryErr = resultQuery.Error
			} else if resultQuery.Error == nil {
				*target = result
			}
			mu.Unlock()
		})
	}

	// For an agent every count is limited to his customers. Each query gets its own subquery,
	// since the queries run concurrently.
	endUserFilter, sessionFilter := "", ""
	customers := func(args ...any) []any { return args }
	if agentID != "" {
		endUserFilter, sessionFilter = " AND end_user_id IN (?)", " AND user_id IN (?)"
		customers = func(args ...any) []any { return append(args, agentCustomerIDs(s.db, appIDs, agentID)) }
	}

	queryInt64(&stats.TotalUsers,
		"SELECT COUNT(*) FROM end_users WHERE app_id IN ?"+endUserFilter, customers(appIDs)...)
	// last_seen_at keeps only the latest authentication, and that one falls in the period
	// exactly when the identity authenticated at least once during it.
	queryInt64(&stats.ActiveUsers,
		"SELECT COUNT(*) FROM end_users WHERE app_id IN ? AND last_seen_at >= ? AND last_seen_at < ?"+endUserFilter, customers(appIDs, start, now)...)
	queryInt64(&stats.NewUsers,
		"SELECT COUNT(*) FROM end_users WHERE app_id IN ? AND created_at >= ? AND created_at < ?"+endUserFilter, customers(appIDs, start, now)...)
	queryInt64(&stats.OnlineUsers, onlineTerminalUsersQuery+" AND last_heartbeat_at > ?"+sessionFilter, customers(appIDs, models.SessionStatusOnline, cutoff)...)

	wg.Wait()
	if queryErr != nil {
		return UserStatsResponse{}, fmt.Errorf("query user statistics: %w", queryErr)
	}
	return stats, nil
}

// FinanceStatsResponse 财务统计响应。
type FinanceStatsResponse struct {
	Revenue      float64 `json:"revenue"`
	OrderCount   int64   `json:"order_count"`
	PaidCount    int64   `json:"paid_count"`
	PendingCount int64   `json:"pending_count"`
}

// FinanceTrendPoint 财务趋势数据点。
type FinanceTrendPoint struct {
	Time    time.Time `json:"time"`
	Revenue float64   `json:"revenue"`
	Orders  int64     `json:"orders"`
}

// FinanceTrendResponse 财务趋势响应。
type FinanceTrendResponse struct {
	Points []FinanceTrendPoint `json:"points"`
}

// GetFinanceTrends 获取财务趋势数据。
func (s *DashboardService) GetFinanceTrends(appIDs []string, period string, now time.Time) (FinanceTrendResponse, error) {
	now = now.UTC()
	cfg, ok := periodConfigs[period]
	if !ok {
		cfg = periodConfigs["24h"]
	}

	if len(appIDs) == 0 {
		return FinanceTrendResponse{Points: []FinanceTrendPoint{}}, nil
	}

	start := now.Add(-cfg.duration)
	bucketSeconds := int64(cfg.bucketSize.Seconds())
	successStatuses := GetSuccessStatuses()

	type row struct {
		Bucket  int64
		Revenue float64
		Orders  int64
	}

	var rows []row
	result := s.db.Raw(fmt.Sprintf(`
		SELECT
			%s,
			COALESCE(SUM(total_amount), 0) AS revenue,
			COUNT(*) AS orders
		FROM orders
		WHERE app_id IN ? AND status IN ? AND paid_at >= ? AND paid_at < ? AND deleted_at IS NULL
		GROUP BY bucket
		ORDER BY bucket
	`, trendBucketExpression(s.db, "paid_at")), bucketSeconds, bucketSeconds, appIDs, successStatuses, start, now).Scan(&rows)
	if result.Error != nil {
		return FinanceTrendResponse{}, fmt.Errorf("query finance trends: %w", result.Error)
	}

	rowMap := make(map[int64]row, len(rows))
	for _, r := range rows {
		rowMap[r.Bucket] = r
	}

	startBucket := (start.Unix() / bucketSeconds) * bucketSeconds
	endBucket := (now.Unix() / bucketSeconds) * bucketSeconds
	numBuckets := int((endBucket-startBucket)/bucketSeconds) + 1
	points := make([]FinanceTrendPoint, 0, numBuckets)

	for b := startBucket; b <= endBucket; b += bucketSeconds {
		p := FinanceTrendPoint{Time: time.Unix(b, 0).UTC()}
		if r, exists := rowMap[b]; exists {
			p.Revenue = r.Revenue
			p.Orders = r.Orders
		}
		points = append(points, p)
	}

	return FinanceTrendResponse{Points: points}, nil
}

// trendBucketExpression returns a dialect-specific Unix-second bucket expression.
// The column names are internal constants, never user input.
func trendBucketExpression(db *gorm.DB, column string) string {
	switch db.Name() {
	case "mysql":
		return fmt.Sprintf("CAST(FLOOR(UNIX_TIMESTAMP(%s) / ?) * ? AS SIGNED) AS bucket", column)
	case "postgres":
		return fmt.Sprintf("CAST(FLOOR(EXTRACT(EPOCH FROM %s) / ?) * ? AS BIGINT) AS bucket", column)
	default:
		return fmt.Sprintf("CAST(CAST(strftime('%%s', %s) AS INTEGER) / ? * ? AS INTEGER) AS bucket", column)
	}
}

// GetFinanceStats 获取财务统计数据。
func (s *DashboardService) GetFinanceStats(appIDs []string, period string, now time.Time) (FinanceStatsResponse, error) {
	now = now.UTC()
	if len(appIDs) == 0 {
		return FinanceStatsResponse{}, nil
	}

	cfg, ok := periodConfigs[period]
	if !ok {
		cfg = periodConfigs["24h"]
	}
	start := now.Add(-cfg.duration)
	successStatuses := GetSuccessStatuses()

	var stats FinanceStatsResponse
	var wg sync.WaitGroup
	var mu sync.Mutex
	var queryErr error
	recordQueryError := func(err error) {
		if err == nil {
			return
		}
		mu.Lock()
		defer mu.Unlock()
		if queryErr == nil {
			queryErr = err
		}
	}

	s.runAggregateQuery(&wg, func() {
		var revenue float64
		if err := s.db.Model(&models.Order{}).
			Where(dashboardPaidAtScope, appIDs, successStatuses, start, now).
			Select(dashboardRevenueExpression).Scan(&revenue).Error; err != nil {
			recordQueryError(err)
			return
		}
		mu.Lock()
		stats.Revenue = revenue
		mu.Unlock()
	})

	s.runAggregateQuery(&wg, func() {
		var count int64
		if err := s.db.Model(&models.Order{}).
			Where("app_id IN ? AND created_at >= ? AND created_at < ?", appIDs, start, now).
			Count(&count).Error; err != nil {
			recordQueryError(err)
			return
		}
		mu.Lock()
		stats.OrderCount = count
		mu.Unlock()
	})

	s.runAggregateQuery(&wg, func() {
		var count int64
		if err := s.db.Model(&models.Order{}).
			Where(dashboardPaidAtScope, appIDs, successStatuses, start, now).
			Count(&count).Error; err != nil {
			recordQueryError(err)
			return
		}
		mu.Lock()
		stats.PaidCount = count
		mu.Unlock()
	})

	s.runAggregateQuery(&wg, func() {
		var count int64
		if err := s.db.Model(&models.Order{}).
			Where(dashboardAppStatusScope, appIDs, models.OrderStatusPending).
			Count(&count).Error; err != nil {
			recordQueryError(err)
			return
		}
		mu.Lock()
		stats.PendingCount = count
		mu.Unlock()
	})

	wg.Wait()
	if queryErr != nil {
		return FinanceStatsResponse{}, fmt.Errorf("query finance statistics: %w", queryErr)
	}
	return stats, nil
}
