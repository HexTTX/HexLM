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

// InitMemoryCache 初始化内存缓存
func InitMemoryCache() {
	maxSize := config.GetMemoryCacheMaxSize()
	cleanupInterval := config.GetMemoryCacheCleanupInterval()

	memoryCache = &MemoryCache{
		items:   make(map[string]*list.Element),
		lruList: list.New(),
		maxSize: maxSize,
	}

	// 启动过期清理任务
	go memoryCache.cleanupExpiredItems(cleanupInterval)

	if config.GetLoggingLevel() == "debug" {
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

	// 反序列化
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
		item.Value = value
		item.Expiration = time.Now().Add(expiration)
		memoryCache.lruList.MoveToBack(element)
		return nil
	}

	// 添加新项
	item := &MemoryCacheItem{
		Value:      value,
		Expiration: time.Now().Add(expiration),
		Key:        key,
	}
	element := memoryCache.lruList.PushBack(item)
	memoryCache.items[key] = element

	return nil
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
func (mc *MemoryCache) cleanupExpiredItems(interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for range ticker.C {
		mc.mu.Lock()
		now := time.Now()
		cleanedCount := 0

		// 清理过期项
		for key, element := range mc.items {
			item := element.Value.(*MemoryCacheItem)
			if now.After(item.Expiration) {
				delete(mc.items, key)
				mc.lruList.Remove(element)
				cleanedCount++
			}
		}

		// 如果缓存使用率超过 80%，额外淘汰最久未使用的项
		usagePercent := float64(len(mc.items)) / float64(mc.maxSize) * 100
		if usagePercent > 80 {
			// 淘汰 10% 的最久未使用的项
			evictCount := int(float64(mc.maxSize) * 0.1)
			for i := 0; i < evictCount && mc.lruList.Len() > 0; i++ {
				mc.evict()
				cleanedCount++
			}
			kit.Logger.Warn("memory cache high usage", zap.Float64("usage_percent", usagePercent), zap.Int("evicted", evictCount))
		}

		mc.mu.Unlock()

		if cleanedCount > 0 {
			if config.GetLoggingLevel() == "debug" {
				kit.Logger.Info("memory cache cleanup", zap.Int("removed", cleanedCount))
			}
		}
	}
}

// GetMemoryCacheStats 获取内存缓存统计信息
func GetMemoryCacheStats() map[string]interface{} {
	if memoryCache == nil {
		return map[string]interface{}{
			"enabled": false,
		}
	}

	memoryCache.mu.RLock()
	defer memoryCache.mu.RUnlock()

	now := time.Now()
	total := len(memoryCache.items)
	expired := 0
	for _, element := range memoryCache.items {
		item := element.Value.(*MemoryCacheItem)
		if now.After(item.Expiration) {
			expired++
		}
	}

	return map[string]interface{}{
		"enabled":       true,
		"total_items":   total,
		"expired_items": expired,
		"active_items":  total - expired,
		"max_size":      memoryCache.maxSize,
		"usage_percent": float64(total) / float64(memoryCache.maxSize) * 100,
	}
}
