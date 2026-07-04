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
	MaxRetry  int             `json:"max_retry"`  // 最大重试次数，0 表示不重试
	CreatedAt time.Time       `json:"created_at"` // 创建时间
}

// Queue 定义了统一的队列操作接口。
// 所有驱动必须实现此接口。
type Queue interface {
	// Enqueue 将一个任务加入队列。
	// 在 SQLite 驱动中同步写入 DB；在内存驱动中写入 chan。
	Enqueue(task Task) error

	// Start 启动指定数量的 worker 协程消费队列。
	// handler 是实际处理任务的函数，返回 error 表示处理失败（触发重试逻辑）。
	Start(workers int, handler func(Task) error) error

	// Shutdown 优雅关闭队列：等待所有 worker 处理完当前任务后退出。
	Shutdown() error

	// Len 返回当前队列中待处理的任务数量。
	Len() int
}

// HandlerFunc 是处理单个任务的函数签名。
// 返回 nil 表示成功；返回 error 表示失败，队列驱动根据 MaxRetry 决定是否重试。
type HandlerFunc func(Task) error
