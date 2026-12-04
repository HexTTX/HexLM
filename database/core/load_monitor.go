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
	"runtime/metrics"
	"sync"
	"sync/atomic"
	"time"

	"hexlm/internal/termsession"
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

	// Read live heap bytes via runtime/metrics to avoid the STW pause of runtime.ReadMemStats.
	m.memoryUsageBytes = saturatingUint64ToInt64(readLiveHeapBytes())

	// 更新请求历史
	rps := atomic.SwapInt64(&m.requestsPerSec, 0)
	m.requestHistory[m.historyIndex] = rps
	m.historyIndex = (m.historyIndex + 1) % m.historySize

	// 计算负载级别
	activeReqs := atomic.LoadInt64(&m.activeRequests)
	sessions := atomic.LoadInt64(&m.onlineSessions)
	memory := m.memoryUsageBytes

	level := LoadLevelLow
	level = maxLoadLevel(level, metricLoadLevel(activeReqs, m.config.MediumRequestThreshold, m.config.HighRequestThreshold, m.config.CriticalRequestThreshold))
	level = maxLoadLevel(level, metricLoadLevel(sessions, m.config.MediumSessionThreshold, m.config.HighSessionThreshold, m.config.CriticalSessionThreshold))
	level = maxLoadLevel(level, metricLoadLevel(memory, m.config.MediumMemoryThreshold, m.config.HighMemoryThreshold, m.config.CriticalMemoryThreshold))

	m.currentLevel = level
	m.lastCalculation = time.Now()
}

func metricLoadLevel(value, medium, high, critical int64) LoadLevel {
	switch {
	case value >= critical:
		return LoadLevelCritical
	case value >= high:
		return LoadLevelHigh
	case value >= medium:
		return LoadLevelMedium
	default:
		return LoadLevelLow
	}
}

func maxLoadLevel(current, candidate LoadLevel) LoadLevel {
	if candidate > current {
		return candidate
	}
	return current
}

func readLiveHeapBytes() uint64 {
	samples := [1]metrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}}
	metrics.Read(samples[:])
	if samples[0].Value.Kind() == metrics.KindUint64 {
		return samples[0].Value.Uint64()
	}
	return 0
}

func saturatingUint64ToInt64(value uint64) int64 {
	if value > math.MaxInt64 {
		return math.MaxInt64
	}
	return int64(value)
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

// StartSessionCountTask sweeps expired terminal sessions and records the online count every 30
// seconds.
//
// Lifecycle: Runs until StopSessionCountTask closes its stop channel.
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
				termsession.Default().Sweep(now)
				GetLoadMonitor().SetOnlineSessions(CountOnlineTerminalSessions(now))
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
