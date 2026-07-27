package services

import (
	"context"
	"fmt"
	"math"
	"sort"
	"sync"
	"time"

	"hexlm/database/models"

	"gorm.io/gorm"
)

const (
	dashboardDateFormat        = "2006-01-02"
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

// DashboardStatsV2 增强版仪表盘统计。
type DashboardStatsV2 struct {
	DashboardStats

	TotalOrders   int64   `json:"total_orders"`
	TodayOrders   int64   `json:"today_orders"`
	TodayRevenue  float64 `json:"today_revenue"`
	TotalRevenue  float64 `json:"total_revenue"`
	PendingOrders int64   `json:"pending_orders"`

	TotalCards     int64 `json:"total_cards"`
	UnusedCards    int64 `json:"unused_cards"`
	UsedCards      int64 `json:"used_cards"`
	TodayUsedCards int64 `json:"today_used_cards"`

	ActiveSessions int64 `json:"active_sessions"`
	TodayLogins    int64 `json:"today_logins"`

	ChannelStats []ChannelStat `json:"channel_stats"`
}

// ChannelStat 支付渠道统计。
type ChannelStat struct {
	ChannelCode string  `json:"channel_code"`
	TotalAmount float64 `json:"total_amount"`
	TodayAmount float64 `json:"today_amount"`
	TotalCount  int64   `json:"total_count"`
	TodayCount  int64   `json:"today_count"`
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

// GetDashboardStats 获取基础仪表盘统计。
func (s *DashboardService) GetDashboardStats(userID string, now time.Time) (DashboardStats, error) {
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

	today := now.Format(dashboardDateFormat)
	yesterday := now.AddDate(0, 0, -1).Format(dashboardDateFormat)
	cutoff := now.Add(-120 * time.Second)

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
	queryInt64(&stats.TotalUsers, "SELECT COUNT(*) FROM license_users WHERE app_id IN ? AND deleted_at IS NULL", appIDs)
	queryInt64(&stats.OnlineUsers, `
		SELECT COUNT(DISTINCT sessions.user_id)
		FROM sessions
		INNER JOIN license_users ON sessions.user_id = license_users.user_id AND sessions.app_id = license_users.app_id AND license_users.deleted_at IS NULL
		WHERE sessions.app_id IN ? AND sessions.status = ? AND sessions.last_heartbeat_at > ?
	`, appIDs, models.SessionStatusOnline, cutoff)
	queryInt64(&stats.TodayNewUsers, "SELECT COUNT(*) FROM license_users WHERE app_id IN ? AND deleted_at IS NULL AND DATE(created_at) = ?", appIDs, today)
	queryInt64(&stats.TodayActiveUsers, "SELECT COUNT(*) FROM license_users WHERE app_id IN ? AND deleted_at IS NULL AND DATE(last_login_at) = ?", appIDs, today)
	queryInt64(&stats.YesterdayNewUsers, "SELECT COUNT(*) FROM license_users WHERE app_id IN ? AND deleted_at IS NULL AND DATE(created_at) = ?", appIDs, yesterday)

	wg.Wait()
	if queryErr != nil {
		return DashboardStats{}, fmt.Errorf("query dashboard statistics: %w", queryErr)
	}

	if stats.YesterdayNewUsers > 0 {
		stats.UserGrowth = float64(stats.TodayNewUsers-stats.YesterdayNewUsers) / float64(stats.YesterdayNewUsers) * 100
	}

	return stats, nil
}

// GetDashboardStatsV2 获取增强版仪表盘统计。
func (s *DashboardService) GetDashboardStatsV2(userID string, now time.Time) (DashboardStatsV2, error) {
	var stats DashboardStatsV2
	appIDs, err := s.appIDsForUser(userID)
	if err != nil {
		return DashboardStatsV2{}, fmt.Errorf("query dashboard applications: %w", err)
	}
	if len(appIDs) == 0 {
		return stats, nil
	}

	window := newDashboardDateWindow(now)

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
		recordQueryError(s.populateDashboardAppStats(userID, &stats))
	})
	s.runAggregateQuery(&wg, func() {
		recordQueryError(s.populateDashboardUserStats(appIDs, window.today, &stats))
	})
	s.runAggregateQuery(&wg, func() {
		recordQueryError(s.populateDashboardOnlineStats(appIDs, window.cutoff, &stats))
	})
	s.runAggregateQuery(&wg, func() {
		recordQueryError(s.populateDashboardOrderStats(appIDs, window.todayStart, window.todayEnd, &stats))
	})
	s.runAggregateQuery(&wg, func() {
		recordQueryError(s.populateDashboardCardStats(appIDs, window.today, &stats))
	})
	s.runAggregateQuery(&wg, func() {
		recordQueryError(s.populateDashboardSessionStats(appIDs, window.today, &stats))
	})
	s.runAggregateQuery(&wg, func() {
		channelStats, err := s.getChannelStats(appIDs, GetPaidStatuses(), window.todayStart, window.todayEnd)
		if err != nil {
			recordQueryError(err)
			return
		}

		mu.Lock()
		stats.ChannelStats = channelStats
		mu.Unlock()
	})

	wg.Wait()
	if queryErr != nil {
		return DashboardStatsV2{}, fmt.Errorf("query dashboard statistics: %w", queryErr)
	}

	return stats, nil
}

type dashboardDateWindow struct {
	today      string
	todayStart time.Time
	todayEnd   time.Time
	cutoff     time.Time
}

func newDashboardDateWindow(now time.Time) dashboardDateWindow {
	today := now.Format(dashboardDateFormat)
	todayStart, _ := time.Parse(dashboardDateFormat, today)
	return dashboardDateWindow{
		today:      today,
		todayStart: todayStart,
		todayEnd:   todayStart.Add(24 * time.Hour),
		cutoff:     now.Add(-120 * time.Second),
	}
}

func (s *DashboardService) populateDashboardAppStats(userID string, stats *DashboardStatsV2) error {
	if err := s.db.Model(&models.App{}).Where("user_id = ?", userID).Count(&stats.TotalApps).Error; err != nil {
		return err
	}
	return s.db.Model(&models.App{}).
		Where("user_id = ? AND status = ?", userID, "active").
		Count(&stats.ActiveApps).Error
}

func (s *DashboardService) populateDashboardUserStats(appIDs []string, today string, stats *DashboardStatsV2) error {
	if err := s.db.Model(&models.LicenseUser{}).Where(dashboardAppScope, appIDs).Count(&stats.TotalUsers).Error; err != nil {
		return err
	}
	if err := s.db.Model(&models.LicenseUser{}).
		Where(dashboardAppScope+" AND DATE(created_at) = ?", appIDs, today).
		Count(&stats.TodayNewUsers).Error; err != nil {
		return err
	}
	return s.db.Model(&models.LicenseUser{}).
		Where(dashboardAppScope+" AND DATE(last_login_at) = ?", appIDs, today).
		Count(&stats.TodayActiveUsers).Error
}

func (s *DashboardService) populateDashboardOnlineStats(appIDs []string, cutoff time.Time, stats *DashboardStatsV2) error {
	return s.db.Model(&models.Session{}).
		Where(dashboardAppStatusScope+" AND last_heartbeat_at > ?", appIDs, models.SessionStatusOnline, cutoff).
		Distinct("user_id").Count(&stats.OnlineUsers).Error
}

func (s *DashboardService) populateDashboardOrderStats(appIDs []string, todayStart, todayEnd time.Time, stats *DashboardStatsV2) error {
	if err := s.db.Model(&models.Order{}).Where(dashboardAppScope, appIDs).Count(&stats.TotalOrders).Error; err != nil {
		return err
	}
	if err := s.db.Model(&models.Order{}).
		Where(dashboardAppScope+" AND created_at >= ? AND created_at < ?", appIDs, todayStart, todayEnd).
		Count(&stats.TodayOrders).Error; err != nil {
		return err
	}
	if err := s.db.Model(&models.Order{}).
		Where(dashboardAppStatusScope, appIDs, models.OrderStatusPending).
		Count(&stats.PendingOrders).Error; err != nil {
		return err
	}

	if err := s.db.Model(&models.Order{}).
		Where(dashboardAppStatusesScope, appIDs, GetPaidStatuses()).
		Select(dashboardRevenueExpression).Scan(&stats.TotalRevenue).Error; err != nil {
		return err
	}
	return s.db.Model(&models.Order{}).
		Where(dashboardPaidAtScope, appIDs, GetSuccessStatuses(), todayStart, todayEnd).
		Select(dashboardRevenueExpression).Scan(&stats.TodayRevenue).Error
}

func (s *DashboardService) populateDashboardCardStats(appIDs []string, today string, stats *DashboardStatsV2) error {
	if err := s.db.Model(&models.Card{}).Where(dashboardAppScope, appIDs).Count(&stats.TotalCards).Error; err != nil {
		return err
	}
	if err := s.db.Model(&models.Card{}).
		Where(dashboardAppStatusScope, appIDs, models.CardStatusUnused).
		Count(&stats.UnusedCards).Error; err != nil {
		return err
	}
	usedStatuses := []string{models.CardStatusBound, models.CardStatusRecharged}
	if err := s.db.Model(&models.Card{}).
		Where(dashboardAppStatusesScope, appIDs, usedStatuses).
		Count(&stats.UsedCards).Error; err != nil {
		return err
	}
	return s.db.Model(&models.Card{}).
		Where(dashboardAppStatusesScope+" AND DATE(updated_at) = ?", appIDs, usedStatuses, today).
		Count(&stats.TodayUsedCards).Error
}

func (s *DashboardService) populateDashboardSessionStats(appIDs []string, today string, stats *DashboardStatsV2) error {
	if err := s.db.Model(&models.Session{}).
		Where(dashboardAppStatusScope, appIDs, models.SessionStatusOnline).
		Count(&stats.ActiveSessions).Error; err != nil {
		return err
	}
	return s.db.Model(&models.LoginLog{}).
		Where(dashboardAppScope+" AND DATE(created_at) = ?", appIDs, today).
		Count(&stats.TodayLogins).Error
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

	var rows []row
	result := s.db.Raw(fmt.Sprintf(`
		SELECT
			%s,
			COUNT(*) AS requests,
			COUNT(DISTINCT user_id) AS users,
			COUNT(DISTINCT ip) AS ips
		FROM login_logs
		WHERE app_id IN ? AND created_at >= ? AND created_at < ? AND deleted_at IS NULL
		GROUP BY bucket
		ORDER BY bucket
	`, trendBucketExpression(s.db, "created_at")), bucketSeconds, bucketSeconds, appIDs, start, now).Scan(&rows)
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

// GetTotalOnlineCount 获取所有应用的总在线人数。
func (s *DashboardService) GetTotalOnlineCount(appIDs []string, now time.Time) (int64, error) {
	if len(appIDs) == 0 {
		return 0, nil
	}

	var count int64
	cutoff := now.Add(-120 * time.Second)
	if err := s.db.Model(&models.Session{}).
		Where("app_id IN ? AND status = ? AND last_heartbeat_at > ?",
			appIDs, models.SessionStatusOnline, cutoff).
		Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

// GetRealtimeStats 获取实时应用在线统计。
func (s *DashboardService) GetRealtimeStats(userID string, now time.Time) (RealtimeStats, error) {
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
		Where("app_id = ? AND status = ? AND last_heartbeat_at > ?",
			appID, models.SessionStatusOnline, cutoff).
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
func (s *DashboardService) GetRegionDistribution(appIDs []string, period string, scope string, now time.Time) RegionDistributionResponse {
	if len(appIDs) == 0 {
		return RegionDistributionResponse{Regions: []RegionItem{}}
	}

	ipSvc := GetIPRegionService()
	if ipSvc == nil {
		return RegionDistributionResponse{Regions: []RegionItem{}}
	}

	cfg, ok := periodConfigs[period]
	if !ok {
		cfg = periodConfigs["24h"]
	}
	start := now.Add(-cfg.duration)

	var ips []string
	s.db.Model(&models.LoginLog{}).
		Where(dashboardAppScope+" AND created_at >= ? AND created_at < ? AND deleted_at IS NULL AND ip != ''", appIDs, start, now).
		Pluck("ip", &ips)

	counts := make(map[string]int64)
	for _, ip := range ips {
		counts[dashboardRegionName(ipSvc.Resolve(ip), scope)]++
	}

	total := int64(len(ips))
	return RegionDistributionResponse{Regions: dashboardRegionItems(counts, total), Total: total}
}

func dashboardRegionName(result IPRegionResult, scope string) string {
	if scope == "international" {
		if result.Country != "" {
			return result.Country
		}
		return "未知"
	}
	if result.Country == "中国" {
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

func dashboardRegionItems(counts map[string]int64, total int64) []RegionItem {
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

	limit := min(10, len(sorted))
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

	queryInt64(&stats.TotalUsers,
		"SELECT COUNT(*) FROM license_users WHERE app_id IN ? AND deleted_at IS NULL", appIDs)
	queryInt64(&stats.ActiveUsers,
		"SELECT COUNT(DISTINCT user_id) FROM login_logs WHERE app_id IN ? AND created_at >= ? AND created_at < ? AND deleted_at IS NULL", appIDs, start, now)
	queryInt64(&stats.NewUsers,
		"SELECT COUNT(*) FROM license_users WHERE app_id IN ? AND created_at >= ? AND created_at < ? AND deleted_at IS NULL", appIDs, start, now)
	queryInt64(&stats.OnlineUsers, `
		SELECT COUNT(DISTINCT sessions.user_id)
		FROM sessions
		INNER JOIN license_users ON sessions.user_id = license_users.user_id AND sessions.app_id = license_users.app_id AND license_users.deleted_at IS NULL
		WHERE sessions.app_id IN ? AND sessions.status = ? AND sessions.last_heartbeat_at > ?
	`, appIDs, models.SessionStatusOnline, cutoff)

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

func (s *DashboardService) getChannelStats(appIDs []string, paidStatuses []string, todayStart, todayEnd time.Time) ([]ChannelStat, error) {
	type channelAgg struct {
		PaymentMethod string
		TotalAmount   float64
		TotalCount    int64
	}

	var channelAggs []channelAgg
	if err := s.db.Model(&models.Order{}).
		Select("payment_method, SUM(total_amount) as total_amount, COUNT(*) as total_count").
		Where(dashboardAppStatusesScope, appIDs, paidStatuses).
		Group("payment_method").
		Scan(&channelAggs).Error; err != nil {
		return nil, err
	}

	var todayChannelAggs []channelAgg
	if err := s.db.Model(&models.Order{}).
		Select("payment_method, SUM(total_amount) as total_amount, COUNT(*) as total_count").
		Where(dashboardPaidAtScope, appIDs, paidStatuses, todayStart, todayEnd).
		Group("payment_method").
		Scan(&todayChannelAggs).Error; err != nil {
		return nil, err
	}

	todayMap := make(map[string]channelAgg)
	for _, agg := range todayChannelAggs {
		todayMap[agg.PaymentMethod] = agg
	}

	stats := make([]ChannelStat, 0, len(channelAggs))
	for _, agg := range channelAggs {
		channelStat := ChannelStat{
			ChannelCode: agg.PaymentMethod,
			TotalAmount: agg.TotalAmount,
			TotalCount:  agg.TotalCount,
		}
		if todayAgg, ok := todayMap[agg.PaymentMethod]; ok {
			channelStat.TodayAmount = todayAgg.TotalAmount
			channelStat.TodayCount = todayAgg.TotalCount
		}
		stats = append(stats, channelStat)
	}

	return stats, nil
}
