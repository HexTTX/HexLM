/******************************************************************************
 *  File: database/core/load_monitor.go
 *  Description: Core database for monitoring, providing LoadLevel and related types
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

package core

import (
	"context"
	"math"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"hexlm/config"
	"hexlm/internal/kit"
)

// ========== 负载级别定义 ==========

type LoadLevel int

const (
	LoadLevelLow      LoadLevel = iota // 低负载
	LoadLevelMedium                    // 中负载
	LoadLevelHigh                      // 高负载
	LoadLevelCritical                  // 危险负载
)

func (l LoadLevel) String() string {
	switch l {
	case LoadLevelLow:
		return "low"
	case LoadLevelMedium:
		return "medium"
	case LoadLevelHigh:
		return "high"
	case LoadLevelCritical:
		return "critical"
	default:
		return "unknown"
	}
}

// ========== 负载监控器 ==========

// LoadMonitor 服务器负载监控器
type LoadMonitor struct {
	mu sync.RWMutex

	// 当前负载指标
	activeRequests   int64 // 当前活跃请求数
	onlineSessions   int64 // 在线会话数
	requestsPerSec   int64 // 每秒请求数
	avgResponseTime  int64 // 平均响应时间 (毫秒)
	memoryUsageBytes int64 // 内存使用量

	// 阈值配置
	config LoadMonitorConfig

	// 历史数据（用于计算趋势）
	requestHistory  []int64 // 最近 N 秒的请求数
	historyIndex    int
	historySize     int
	lastCalculation time.Time

	// 当前负载级别
	currentLevel LoadLevel
}

// LoadMonitorConfig 负载监控配置
type LoadMonitorConfig struct {
	// 活跃请求数阈值
	MediumRequestThreshold   int64 // 中负载阈值
	HighRequestThreshold     int64 // 高负载阈值
	CriticalRequestThreshold int64 // 危险阈值

	// 在线会话数阈值
	MediumSessionThreshold   int64
	HighSessionThreshold     int64
	CriticalSessionThreshold int64

	// 内存使用阈值 (字节)
	MediumMemoryThreshold   int64
	HighMemoryThreshold     int64
	CriticalMemoryThreshold int64

	// 检测间隔
	CheckInterval time.Duration
}

const defaultLoadMonitorCheckInterval = 5 * time.Second

func normalizeLoadMonitorCheckInterval(interval time.Duration) time.Duration {
	if interval <= 0 {
		return defaultLoadMonitorCheckInterval
	}
	return interval
}

// DefaultLoadMonitorConfig 默认配置
func DefaultLoadMonitorConfig() LoadMonitorConfig {
	return LoadMonitorConfig{
		MediumRequestThreshold:   100,
		HighRequestThreshold:     500,
		CriticalRequestThreshold: 1000,

		MediumSessionThreshold:   1000,
		HighSessionThreshold:     5000,
		CriticalSessionThreshold: 10000,

		MediumMemoryThreshold:   512 * 1024 * 1024,  // 512MB
		HighMemoryThreshold:     1024 * 1024 * 1024, // 1GB
		CriticalMemoryThreshold: 2048 * 1024 * 1024, // 2GB

		CheckInterval: defaultLoadMonitorCheckInterval,
	}
}

// 全局负载监控器实例
var globalLoadMonitor *LoadMonitor
var loadMonitorOnce sync.Once

// GetLoadMonitor 获取全局负载监控器
func GetLoadMonitor() *LoadMonitor {
	loadMonitorOnce.Do(func() {
		globalLoadMonitor = NewLoadMonitor(DefaultLoadMonitorConfig())
	})
	return globalLoadMonitor
}

// NewLoadMonitor 创建负载监控器
func NewLoadMonitor(config LoadMonitorConfig) *LoadMonitor {
	config.CheckInterval = normalizeLoadMonitorCheckInterval(config.CheckInterval)
	m := &LoadMonitor{
		config:       config,
		historySize:  60, // 保留最近 60 秒的历史
		currentLevel: LoadLevelLow,
	}
	m.requestHistory = make([]int64, m.historySize)
	return m
}

// ========== 指标更新方法 ==========

// IncrementActiveRequests 增加活跃请求数
func (m *LoadMonitor) IncrementActiveRequests() {
	atomic.AddInt64(&m.activeRequests, 1)
}

// DecrementActiveRequests 减少活跃请求数
func (m *LoadMonitor) DecrementActiveRequests() {
	atomic.AddInt64(&m.activeRequests, -1)
}

// RecordRequest 记录一次请求（用于计算 RPS）
func (m *LoadMonitor) RecordRequest() {
	atomic.AddInt64(&m.requestsPerSec, 1)
}

// SetOnlineSessions 设置在线会话数
func (m *LoadMonitor) SetOnlineSessions(count int64) {
	atomic.StoreInt64(&m.onlineSessions, count)
}

// RecordResponseTime 记录响应时间
func (m *LoadMonitor) RecordResponseTime(ms int64) {
	// 简单的移动平均
	current := atomic.LoadInt64(&m.avgResponseTime)
	newAvg := (current*9 + ms) / 10
	atomic.StoreInt64(&m.avgResponseTime, newAvg)
}

// ========== 负载计算 ==========

// Calculate 计算当前负载级别
func (m *LoadMonitor) Calculate() {
	m.mu.Lock()
	defer m.mu.Unlock()

	// 更新内存使用
	var memStats runtime.MemStats
	runtime.ReadMemStats(&memStats)
	m.memoryUsageBytes = saturatingUint64ToInt64(memStats.Alloc)

	// 更新请求历史
	rps := atomic.SwapInt64(&m.requestsPerSec, 0)
	m.requestHistory[m.historyIndex] = rps
	m.historyIndex = (m.historyIndex + 1) % m.historySize

	// 计算负载级别
	activeReqs := atomic.LoadInt64(&m.activeRequests)
	sessions := atomic.LoadInt64(&m.onlineSessions)
	memory := m.memoryUsageBytes

	// 根据多个指标综合判断负载级别
	level := LoadLevelLow

	// 检查活跃请求数
	if activeReqs >= m.config.CriticalRequestThreshold {
		level = LoadLevelCritical
	} else if activeReqs >= m.config.HighRequestThreshold {
		if level < LoadLevelHigh {
			level = LoadLevelHigh
		}
	} else if activeReqs >= m.config.MediumRequestThreshold {
		if level < LoadLevelMedium {
			level = LoadLevelMedium
		}
	}

	// 检查会话数
	if sessions >= m.config.CriticalSessionThreshold {
		level = LoadLevelCritical
	} else if sessions >= m.config.HighSessionThreshold {
		if level < LoadLevelHigh {
			level = LoadLevelHigh
		}
	} else if sessions >= m.config.MediumSessionThreshold {
		if level < LoadLevelMedium {
			level = LoadLevelMedium
		}
	}

	// 检查内存使用
	if memory >= m.config.CriticalMemoryThreshold {
		level = LoadLevelCritical
	} else if memory >= m.config.HighMemoryThreshold {
		if level < LoadLevelHigh {
			level = LoadLevelHigh
		}
	} else if memory >= m.config.MediumMemoryThreshold {
		if level < LoadLevelMedium {
			level = LoadLevelMedium
		}
	}

	m.currentLevel = level
	m.lastCalculation = time.Now()
}

func saturatingUint64ToInt64(value uint64) int64 {
	if value > math.MaxInt64 {
		return math.MaxInt64
	}
	return int64(value)
}

// GetLoadLevel 获取当前负载级别
func (m *LoadMonitor) GetLoadLevel() LoadLevel {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.currentLevel
}

// GetStats 获取负载统计
func (m *LoadMonitor) GetStats() LoadStats {
	m.mu.RLock()
	defer m.mu.RUnlock()

	// 计算平均 RPS
	var totalRPS int64
	for _, rps := range m.requestHistory {
		totalRPS += rps
	}
	avgRPS := totalRPS / int64(m.historySize)

	return LoadStats{
		Level:           m.currentLevel,
		ActiveRequests:  atomic.LoadInt64(&m.activeRequests),
		OnlineSessions:  atomic.LoadInt64(&m.onlineSessions),
		AvgRPS:          avgRPS,
		AvgResponseTime: atomic.LoadInt64(&m.avgResponseTime),
		MemoryUsageMB:   m.memoryUsageBytes / (1024 * 1024),
		LastCalculation: m.lastCalculation,
	}
}

// LoadStats 负载统计信息
type LoadStats struct {
	Level           LoadLevel `json:"level"`
	LevelStr        string    `json:"level_str"`
	ActiveRequests  int64     `json:"active_requests"`
	OnlineSessions  int64     `json:"online_sessions"`
	AvgRPS          int64     `json:"avg_rps"`
	AvgResponseTime int64     `json:"avg_response_time_ms"`
	MemoryUsageMB   int64     `json:"memory_usage_mb"`
	LastCalculation time.Time `json:"last_calculation"`
}

// ========== 自适应心跳管理器 ==========

// HeartbeatManager 自适应心跳管理器
type HeartbeatManager struct {
	mu sync.RWMutex

	// 每个应用的动态心跳间隔
	appIntervals map[uint]int // app_id -> 当前心跳间隔（秒）

	// 基准心跳间隔（从 App 配置读取）
	baseIntervals map[uint]int // app_id -> 基准间隔

	// 配置
	config HeartbeatConfig
}

// HeartbeatConfig 心跳配置
type HeartbeatConfig struct {
	MinInterval   int     // 最小心跳间隔（秒）
	MaxInterval   int     // 最大心跳间隔（秒）
	MediumRatio   float64 // 中负载时的倍率
	HighRatio     float64 // 高负载时的倍率
	CriticalRatio float64 // 危险负载时的倍率
}

// DefaultHeartbeatConfig 默认心跳配置
func DefaultHeartbeatConfig() HeartbeatConfig {
	return HeartbeatConfig{
		MinInterval:   30,  // 最小 30 秒
		MaxInterval:   300, // 最大 5 分钟
		MediumRatio:   1.5, // 中负载 1.5 倍
		HighRatio:     2.0, // 高负载 2 倍
		CriticalRatio: 3.0, // 危险负载 3 倍
	}
}

// 全局心跳管理器
var globalHeartbeatManager *HeartbeatManager
var heartbeatManagerOnce sync.Once

// GetHeartbeatManager 获取全局心跳管理器
func GetHeartbeatManager() *HeartbeatManager {
	heartbeatManagerOnce.Do(func() {
		globalHeartbeatManager = NewHeartbeatManager(DefaultHeartbeatConfig())
	})
	return globalHeartbeatManager
}

// NewHeartbeatManager 创建心跳管理器
func NewHeartbeatManager(config HeartbeatConfig) *HeartbeatManager {
	return &HeartbeatManager{
		appIntervals:  make(map[uint]int),
		baseIntervals: make(map[uint]int),
		config:        config,
	}
}

// AppHeartbeatConfig 应用级心跳配置
type AppHeartbeatConfig struct {
	BaseInterval    int  // 基准心跳间隔
	AdaptiveEnabled bool // 是否启用自适应
	MinInterval     int  // 最小间隔
	MaxInterval     int  // 最大间隔
}

// GetDynamicIntervalWithConfig 使用应用级配置获取动态心跳间隔
func (m *HeartbeatManager) GetDynamicIntervalWithConfig(baseInterval int, adaptiveEnabled bool, minInterval, maxInterval int) int {
	// 如果未启用自适应心跳，直接返回基准间隔
	if !adaptiveEnabled {
		return baseInterval
	}

	loadLevel := GetLoadMonitor().GetLoadLevel()

	m.mu.RLock()
	defer m.mu.RUnlock()

	// 使用传入的基准间隔
	base := baseInterval
	if base <= 0 {
		base = 60 // 默认 60 秒
	}

	// 使用应用级或全局阈值
	minInt := minInterval
	maxInt := maxInterval
	if minInt <= 0 {
		minInt = m.config.MinInterval
	}
	if maxInt <= 0 {
		maxInt = m.config.MaxInterval
	}

	// 根据负载级别计算动态间隔
	var ratio float64
	switch loadLevel {
	case LoadLevelLow:
		ratio = 1.0
	case LoadLevelMedium:
		ratio = m.config.MediumRatio
	case LoadLevelHigh:
		ratio = m.config.HighRatio
	case LoadLevelCritical:
		ratio = m.config.CriticalRatio
	default:
		ratio = 1.0
	}

	interval := int(float64(base) * ratio)

	// 限制在应用配置的范围内
	if interval < minInt {
		interval = minInt
	}
	if interval > maxInt {
		interval = maxInt
	}

	return interval
}

// GetLoadRatio 获取当前负载对应的倍率
func (m *HeartbeatManager) GetLoadRatio() float64 {
	loadLevel := GetLoadMonitor().GetLoadLevel()

	m.mu.RLock()
	defer m.mu.RUnlock()

	switch loadLevel {
	case LoadLevelLow:
		return 1.0
	case LoadLevelMedium:
		return m.config.MediumRatio
	case LoadLevelHigh:
		return m.config.HighRatio
	case LoadLevelCritical:
		return m.config.CriticalRatio
	default:
		return 1.0
	}
}

// UpdateAllIntervals 根据当前负载更新所有应用的心跳间隔
func (m *HeartbeatManager) UpdateAllIntervals() {
	loadLevel := GetLoadMonitor().GetLoadLevel()

	m.mu.Lock()
	defer m.mu.Unlock()

	var ratio float64
	switch loadLevel {
	case LoadLevelLow:
		ratio = 1.0
	case LoadLevelMedium:
		ratio = m.config.MediumRatio
	case LoadLevelHigh:
		ratio = m.config.HighRatio
	case LoadLevelCritical:
		ratio = m.config.CriticalRatio
	default:
		ratio = 1.0
	}

	for appID, base := range m.baseIntervals {
		interval := int(float64(base) * ratio)
		if interval < m.config.MinInterval {
			interval = m.config.MinInterval
		}
		if interval > m.config.MaxInterval {
			interval = m.config.MaxInterval
		}
		m.appIntervals[appID] = interval
	}
}

// ========== 后台任务 ==========

type taskControl struct {
	stop     chan struct{}
	done     chan struct{}
	stopOnce sync.Once
}

var (
	loadMonitorTaskMu  sync.Mutex
	loadMonitorTask    *taskControl
	sessionCountTaskMu sync.Mutex
	sessionCountTask   *taskControl
)

// StartLoadMonitorTask 启动负载监控后台任务
func StartLoadMonitorTask() {
	loadMonitorTaskMu.Lock()
	if loadMonitorTask != nil {
		loadMonitorTaskMu.Unlock()
		return
	}
	task := &taskControl{stop: make(chan struct{}), done: make(chan struct{})}
	loadMonitorTask = task
	loadMonitorTaskMu.Unlock()

	monitor := GetLoadMonitor()
	hbManager := GetHeartbeatManager()

	go func() {
		defer close(task.done)
		ticker := time.NewTicker(normalizeLoadMonitorCheckInterval(monitor.config.CheckInterval))
		defer ticker.Stop()

		for {
			select {
			case <-task.stop:
				return
			case <-ticker.C:
				select {
				case <-task.stop:
					return
				default:
				}
				// 计算负载
				monitor.Calculate()

				// 更新心跳间隔
				hbManager.UpdateAllIntervals()
			}
		}
	}()
}

func StopLoadMonitorTask() {
	loadMonitorTaskMu.Lock()
	task := loadMonitorTask
	loadMonitorTaskMu.Unlock()
	if task != nil {
		task.stopOnce.Do(func() { close(task.stop) })
	}
}

func WaitLoadMonitorTask(ctx context.Context) error {
	loadMonitorTaskMu.Lock()
	task := loadMonitorTask
	loadMonitorTaskMu.Unlock()
	if task == nil {
		return nil
	}
	select {
	case <-task.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// StartSessionCountTask 启动会话计数任务
func StartSessionCountTask() {
	sessionCountTaskMu.Lock()
	if sessionCountTask != nil {
		sessionCountTaskMu.Unlock()
		return
	}
	task := &taskControl{stop: make(chan struct{}), done: make(chan struct{})}
	sessionCountTask = task
	sessionCountTaskMu.Unlock()

	go func() {
		defer close(task.done)
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()

		for {
			select {
			case <-task.stop:
				return
			case <-ticker.C:
				select {
				case <-task.stop:
					return
				default:
				}
				now := time.Now()
				if _, err := ExpireStaleOnlineSessions(DB, config.GetDatabaseType(), now); err != nil {
					kit.SugaredLogger.Warnf("expire stale sessions failed: %v", err)
					continue
				}
				count, err := CountLiveOnlineSessions(DB, config.GetDatabaseType(), now)
				if err != nil {
					kit.SugaredLogger.Warnf("count live sessions failed: %v", err)
					continue
				}

				GetLoadMonitor().SetOnlineSessions(count)
			}
		}
	}()
}

func StopSessionCountTask() {
	sessionCountTaskMu.Lock()
	task := sessionCountTask
	sessionCountTaskMu.Unlock()
	if task != nil {
		task.stopOnce.Do(func() { close(task.stop) })
	}
}

func WaitSessionCountTask(ctx context.Context) error {
	sessionCountTaskMu.Lock()
	task := sessionCountTask
	sessionCountTaskMu.Unlock()
	if task == nil {
		return nil
	}
	select {
	case <-task.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
