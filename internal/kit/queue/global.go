/******************************************************************************
 *  File: internal/kit/queue/global.go
 *  Description: queue module for global, exposing RegisterHandler, IsInitialized, Init
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-04
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package queue

import (
	"fmt"
	"sync"

	"gorm.io/gorm"
)

// Global 全局队列实例，启动时由 Init 初始化。
var Global Queue

// handlers 注册的任务类型处理器映射。
var handlers sync.Map

// RegisterHandler 注册指定任务类型的处理函数。
// 业务模块在 init() 或 bootstrap 阶段调用。
func RegisterHandler(taskType string, handler func(Task) error) error {
	if handler == nil {
		return fmt.Errorf("queue: nil handler for task type %q", taskType)
	}
	handlers.Store(taskType, handler)
	return nil
}

var (
	mu          sync.Mutex
	initialized bool
)

// IsInitialized 返回全局队列是否已初始化。
func IsInitialized() bool {
	mu.Lock()
	defer mu.Unlock()
	return initialized
}

// Init 根据 driver 名称初始化全局队列实例。
// - driver="memory": 创建 MemoryQueue
// - driver="sqlite": 创建 SQLiteQueue（需要 *gorm.DB）
// 其他值返回错误。
func Init(driver string, db *gorm.DB, workers, size int) error {
	mu.Lock()
	defer mu.Unlock()

	if initialized {
		return nil
	}

	switch driver {
	case "memory":
		Global = NewMemoryQueue(size)
	case "sqlite":
		if db == nil {
			return fmt.Errorf("queue: sqlite driver requires a *gorm.DB")
		}
		Global = NewSQLiteQueue(db, 0)
	default:
		return fmt.Errorf("queue: unknown driver %q (expected \"memory\" or \"sqlite\")", driver)
	}

	if err := Global.Start(workers, func(task Task) error {
		return Dispatch(task)
	}); err != nil {
		return fmt.Errorf("queue: start workers: %w", err)
	}

	initialized = true
	return nil
}

// Shutdown 关闭全局队列。
func Shutdown() error {
	mu.Lock()
	defer mu.Unlock()
	if !initialized || Global == nil {
		return nil
	}
	return Global.Shutdown()
}

// Dispatch 根据任务类型分发到对应的处理函数。
// 各业务模块通过 AddHandler 注册自己的处理器。
func Dispatch(task Task) error {
	handler, ok := handlers.Load(task.Type)
	if !ok {
		return fmt.Errorf("queue: no handler registered for task type %q", task.Type)
	}
	fn, ok := handler.(func(Task) error)
	if !ok || fn == nil {
		return fmt.Errorf("queue: invalid handler for task type %q", task.Type)
	}
	return fn(task)
}
