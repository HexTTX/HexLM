/******************************************************************************
 *  File: internal/kit/queue/queue.go
 *  Description: queue module for queue, providing TaskStatus and related types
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

// Package queue 提供轻量级的任务队列抽象层。
//
// 核心设计：
//   - Queue 接口定义了统一的入队/消费/关闭契约。
//   - 内存驱动（MemoryQueue）使用 buffered chan + 固定 goroutine 池，
//     适合开发/测试或可容忍重启丢失的场景。
//   - SQLite 驱动（SQLiteQueue）将任务持久化到 GORM 表中，
//     进程重启后自动恢复未完成的任务，适合生产环境。
//   - 通过 config.GetQueueDriver() 动态切换："memory"（默认）或 "sqlite"。
package queue

import (
	"encoding/json"
	"time"
)

// TaskStatus 任务状态
type TaskStatus string

const (
	TaskStatusPending    TaskStatus = "pending"    // 等待处理
	TaskStatusProcessing TaskStatus = "processing" // 处理中
	TaskStatusDone       TaskStatus = "done"       // 已完成
	TaskStatusFailed     TaskStatus = "failed"     // 已失败（不再重试）
)

// Task 是队列中的最小工作单元。
type Task struct {
	ID        string          `json:"id"`         // UUID，唯一标识
	Type      string          `json:"type"`       // 任务类型，如 "send_email" / "send_sms" / "webhook"
	Payload   json.RawMessage `json:"payload"`    // 结构化的任务载荷
	MaxRetry  int             `json:"max_retry"`  // 初次执行之外的最大重试次数，0 表示只执行一次
	CreatedAt time.Time       `json:"created_at"` // 创建时间
}

// Queue 定义了统一的队列操作接口。
// 所有驱动必须实现此接口。
//
// 生命周期约定：
//   - Enqueue 可以在 Start 前调用；任务会等待 worker 启动。
//   - Start 每个实例只能成功调用一次；调用 Shutdown 后再 Start 返回错误。
//   - Shutdown 幂等，并拒绝 Shutdown 开始后的新入队请求（并发调用按状态
//     线性化）。Shutdown 等待已开始执行的 handler；内存驱动还会排空已入队
//     的 buffered task，SQLite 驱动则保留尚未执行的 pending task 供下次启动恢复。
//   - handler 的 error 表示本次执行失败。持久化驱动按 MaxRetry 重试；内存
//     驱动消费并记录错误，不具备跨重启重试能力。
type Queue interface {
	// Enqueue 将一个任务加入队列。
	// 在 SQLite 驱动中同步写入 DB；在内存驱动中写入 chan。
	Enqueue(task Task) error

	// Start 启动指定数量的 worker 协程消费队列。workers <= 0 按 1 处理。
	// nil handler 或重复/停止后的启动返回错误。
	// handler 是实际处理任务的函数，返回 error 表示处理失败（触发重试逻辑）。
	Start(workers int, handler func(Task) error) error

	// Shutdown 停止接收新任务并等待生命周期内的 worker 退出；重复调用安全。
	Shutdown() error

	// Len 返回当前队列中待处理的任务数量。
	Len() int
}

// HandlerFunc 是处理单个任务的函数签名。
// 返回 nil 表示成功；返回 error 表示失败，队列驱动根据 MaxRetry 决定是否重试。
type HandlerFunc func(Task) error
