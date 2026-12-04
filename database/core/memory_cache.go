/******************************************************************************
 *  File: database/core/memory_cache.go
 *  Description: Core database for memory cache, providing MemoryCacheItem and related types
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
	"container/list"
	"encoding/json"
	"fmt"
	"hexlm/config"
	"hexlm/internal/kit"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"
)

// MemoryCacheItem 内存缓存项
type MemoryCacheItem struct {
	Value      interface{}
	Expiration time.Time
	Key        string
}

// MemoryCache 内存缓存（带 LRU 淘汰策略）
type MemoryCache struct {
	items   map[string]*list.Element
	lruList *list.List
	mu      sync.RWMutex
	maxSize int // 最大缓存项数量
}

var memoryCache *MemoryCache

const defaultMemoryCacheCleanupInterval = time.Minute

func normalizeMemoryCacheCleanupInterval(interval time.Duration) time.Duration {
	if interval <= 0 {
		return defaultMemoryCacheCleanupInterval
	}
	return interval
}

// MemoryCachePressureStats 描述内存缓存当前压力和指定前缀占用。
type MemoryCachePressureStats struct {
	Enabled      bool
	TotalItems   int
	ExpiredItems int
	ActiveItems  int
	MaxSize      int
	UsagePercent float64
	PrefixCounts map[string]int
}

// InitMemoryCache 初始化内存缓存
func InitMemoryCache() {
	maxSize := config.GetMemoryCacheMaxSize()
	cleanupInterval := config.GetMemoryCacheCleanupInterval()
	debugLogging := config.GetLoggingLevel() == "debug"

	memoryCache = &MemoryCache{
		items:   make(map[string]*list.Element),
		lruList: list.New(),
		maxSize: maxSize,
	}

	// 启动过期清理任务。捕获初始化时的日志级别，避免后台清理任务
	// 在测试清理期间读取可能已被替换的全局配置。
	go memoryCache.cleanupExpiredItems(cleanupInterval, debugLogging)

	if debugLogging {
		kit.Logger.Info("memory cache initialized", zap.Int("max_size", maxSize), zap.Duration("cleanup_interval", cleanupInterval))
	}
}

// SetMaxSize 设置最大缓存项数量
func (mc *MemoryCache) SetMaxSize(size int) {
	mc.mu.Lock()
	defer mc.mu.Unlock()
	mc.maxSize = size
}

// evict 淘汰最久未使用的缓存项（LRU）
func (mc *MemoryCache) evict() {
	if mc.lruList.Len() == 0 {
		return
	}

	// 获取最久未使用的元素（链表头部）
	element := mc.lruList.Front()
	if element != nil {
		if item, ok := element.Value.(*MemoryCacheItem); ok {
			// 从 map 中删除
			delete(mc.items, item.Key)
		}
		// 从链表中删除
		mc.lruList.Remove(element)
	}
}

// MemoryCacheGet 从内存缓存获取数据
func MemoryCacheGet(key string, dest interface{}) error {
	if memoryCache == nil {
		return fmt.Errorf("memory cache not initialized")
	}

	memoryCache.mu.Lock()
	defer memoryCache.mu.Unlock()

	element, exists := memoryCache.items[key]
	if !exists {
		return fmt.Errorf("key not found")
	}

	item := element.Value.(*MemoryCacheItem)

	// 检查是否过期
	if time.Now().After(item.Expiration) {
		delete(memoryCache.items, key)
		memoryCache.lruList.Remove(element)
		return fmt.Errorf("key expired")
	}

	// 更新 LRU 链表（移到末尾）
	memoryCache.lruList.MoveToBack(element)

	// String values are the wire-compatible form used by the legacy cache
	// interface. Return them directly without another JSON round trip.
	if value, ok := item.Value.(string); ok {
		if target, ok := dest.(*string); ok {
			*target = value
			return nil
		}
		return json.Unmarshal([]byte(value), dest)
	}

	if data, ok := item.Value.([]byte); ok {
		return json.Unmarshal(data, dest)
	}

	// Keep reading values written by older processes that stored arbitrary Go
	// values directly in the cache.
	data, err := json.Marshal(item.Value)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, dest)
}

// MemoryCacheSet 设置内存缓存
func MemoryCacheSet(key string, value interface{}, expiration time.Duration) error {
	if memoryCache == nil {
		return fmt.Errorf("memory cache not initialized")
	}

	storedValue, err := encodeMemoryCacheValue(value)
	if err != nil {
		return err
	}

	memoryCache.mu.Lock()
	defer memoryCache.mu.Unlock()

	// 如果缓存已满，淘汰最久未使用的项
	if len(memoryCache.items) >= memoryCache.maxSize {
		memoryCache.evict()
	}

	// 检查是否已存在
	if element, exists := memoryCache.items[key]; exists {
		// 更新现有项
		item := element.Value.(*MemoryCacheItem)
		item.Value = storedValue
		item.Expiration = time.Now().Add(expiration)
		memoryCache.lruList.MoveToBack(element)
		return nil
	}

	// 添加新项
	item := &MemoryCacheItem{
		Value:      storedValue,
		Expiration: time.Now().Add(expiration),
		Key:        key,
	}
	element := memoryCache.lruList.PushBack(item)
	memoryCache.items[key] = element

	return nil
}

// encodeMemoryCacheValue keeps already-serialized strings as strings and
// stores structured values as one JSON byte slice. This avoids retaining the
// map[string]interface{} tree that the old compatibility adapter created.
func encodeMemoryCacheValue(value interface{}) (interface{}, error) {
	if stringValue, ok := value.(string); ok {
		return stringValue, nil
	}
	data, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	return data, nil
}

// MemoryCacheDelete 删除内存缓存
func MemoryCacheDelete(key string) error {
	if memoryCache == nil {
		return fmt.Errorf("memory cache not initialized")
	}

	memoryCache.mu.Lock()
	defer memoryCache.mu.Unlock()

	if element, exists := memoryCache.items[key]; exists {
		delete(memoryCache.items, key)
		memoryCache.lruList.Remove(element)
	}
	return nil
}

// MemoryCacheDeleteByPattern 根据模式删除内存缓存
func MemoryCacheDeleteByPattern(pattern string) error {
	if memoryCache == nil {
		return fmt.Errorf("memory cache not initialized")
	}

	memoryCache.mu.Lock()
	defer memoryCache.mu.Unlock()

	prefix := strings.TrimSuffix(pattern, "*")

	// 简单模式匹配（支持尾部 * 前缀匹配；无 * 时按完整前缀处理）
	for key, element := range memoryCache.items {
		if strings.HasPrefix(key, prefix) {
			delete(memoryCache.items, key)
			memoryCache.lruList.Remove(element)
		}
	}

	return nil
}

// MemoryCacheExists 检查内存缓存是否存在
func MemoryCacheExists(key string) (bool, error) {
	if memoryCache == nil {
		return false, fmt.Errorf("memory cache not initialized")
	}

	memoryCache.mu.RLock()
	defer memoryCache.mu.RUnlock()

	element, exists := memoryCache.items[key]
	if !exists {
		return false, nil
	}

	item := element.Value.(*MemoryCacheItem)

	// 检查是否过期
	if time.Now().After(item.Expiration) {
		return false, nil
	}

	return true, nil
}

// cleanupExpiredItems 清理过期的缓存项（后台任务）
func (mc *MemoryCache) cleanupExpiredItems(interval time.Duration, debugLogging bool) {
	interval = normalizeMemoryCacheCleanupInterval(interval)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for range ticker.C {
		mc.mu.Lock()
		cleanedCount := mc.cleanupExpiredItemsLocked(time.Now())
		cleanedCount += mc.evictHighUsageItemsLocked()
		mc.mu.Unlock()

		if cleanedCount > 0 && debugLogging {
			kit.Logger.Info("memory cache cleanup", zap.Int("removed", cleanedCount))
		}
	}
}

// cleanupExpiredItemsLocked removes expired entries. The caller must hold mc.mu.
func (mc *MemoryCache) cleanupExpiredItemsLocked(now time.Time) int {
	cleanedCount := 0
	for key, element := range mc.items {
		item := element.Value.(*MemoryCacheItem)
		if now.After(item.Expiration) {
			delete(mc.items, key)
			mc.lruList.Remove(element)
			cleanedCount++
		}
	}
	return cleanedCount
}

// evictHighUsageItemsLocked evicts least-recently-used entries above 80% capacity. The caller must hold mc.mu.
func (mc *MemoryCache) evictHighUsageItemsLocked() int {
	usagePercent := float64(len(mc.items)) / float64(mc.maxSize) * 100
	if usagePercent <= 80 {
		return 0
	}

	evictCount := int(float64(mc.maxSize) * 0.1)
	removedCount := 0
	for i := 0; i < evictCount && mc.lruList.Len() > 0; i++ {
		mc.evict()
		removedCount++
	}
	kit.Logger.Warn("memory cache high usage", zap.Float64("usage_percent", usagePercent), zap.Int("evicted", evictCount))
	return removedCount
}

// GetMemoryCachePressureStats 获取内存缓存容量压力，并按指定 key 前缀统计活跃项数量。
func GetMemoryCachePressureStats(prefixes ...string) MemoryCachePressureStats {
	if memoryCache != nil {
		memoryCache.mu.RLock()
		total := len(memoryCache.items)
		if total > 0 {
			now := time.Now()
			expired := 0
			prefixCounts := make(map[string]int, len(prefixes))
			for _, prefix := range prefixes {
				prefixCounts[prefix] = 0
			}
			for _, element := range memoryCache.items {
				item := element.Value.(*MemoryCacheItem)
				if now.After(item.Expiration) {
					expired++
					continue
				}
				for _, prefix := range prefixes {
					if strings.HasPrefix(item.Key, prefix) {
						prefixCounts[prefix]++
					}
				}
			}
			maxSize := memoryCache.maxSize
			memoryCache.mu.RUnlock()

			usagePercent := 0.0
			if maxSize > 0 {
				usagePercent = float64(total) / float64(maxSize) * 100
			}
			return MemoryCachePressureStats{
				Enabled:      true,
				TotalItems:   total,
				ExpiredItems: expired,
				ActiveItems:  total - expired,
				MaxSize:      maxSize,
				UsagePercent: usagePercent,
				PrefixCounts: prefixCounts,
			}
		}
		memoryCache.mu.RUnlock()
	}

	// Production memory-mode traffic writes through kit.Shared().Memory(); expose its occupancy
	// when the legacy core.memoryCache is empty so capacity guardrails observe real cache load.
	if stats, ok := kit.Shared().MemoryPressureStats(prefixes...); ok {
		return MemoryCachePressureStats{
			Enabled:      true,
			TotalItems:   stats.TotalItems,
			ExpiredItems: stats.ExpiredItems,
			ActiveItems:  stats.ActiveItems,
			MaxSize:      stats.MaxSize,
			UsagePercent: stats.UsagePercent,
			PrefixCounts: stats.PrefixCounts,
		}
	}

	if memoryCache == nil {
		return MemoryCachePressureStats{Enabled: false, PrefixCounts: map[string]int{}}
	}
	memoryCache.mu.RLock()
	maxSize := memoryCache.maxSize
	memoryCache.mu.RUnlock()
	prefixCounts := make(map[string]int, len(prefixes))
	for _, prefix := range prefixes {
		prefixCounts[prefix] = 0
	}
	return MemoryCachePressureStats{
		Enabled:      true,
		MaxSize:      maxSize,
		PrefixCounts: prefixCounts,
	}
}
