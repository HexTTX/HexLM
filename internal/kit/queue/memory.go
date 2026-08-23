/******************************************************************************
 *  File: internal/kit/queue/memory.go
 *  Description: queue module for memory, providing MemoryQueue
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
	"errors"
	"fmt"
	"log"
	"sync"
)

// errQueueStopped 表示队列已关闭，无法再接受新任务。
var errQueueStopped = errors.New("queue: queue is stopped")
var errQueueStarted = errors.New("queue: queue is already started")

// MemoryQueue 是一个基于 buffered chan 的内存队列驱动。
//   - 轻量、零依赖
//   - 进程退出后所有任务丢失
//   - 适合开发/测试或可容忍重启丢失的生产场景
type MemoryQueue struct {
	ch      chan Task
	stopCh  chan struct{}
	mu      sync.Mutex
	started bool
	stopped bool
	wg      sync.WaitGroup
}

// NewMemoryQueue 创建一个容量为 size 的内存队列。
// size 为缓冲区大小，超过此值 Enqueue 会阻塞。
func NewMemoryQueue(size int) *MemoryQueue {
	if size <= 0 {
		size = 100
	}
	return &MemoryQueue{
		ch:     make(chan Task, size),
		stopCh: make(chan struct{}),
	}
}

// Enqueue 将任务加入内存队列。
// 如果队列已关闭，返回 errQueueStopped。
func (q *MemoryQueue) Enqueue(task Task) error {
	q.mu.Lock()
	stopped := q.stopped
	q.mu.Unlock()
	if stopped {
		return errQueueStopped
	}
	select {
	case q.ch <- task:
		return nil
	case <-q.stopCh:
		return errQueueStopped
	}
}

// Start 启动 n 个 worker goroutine 消费队列。
// 每个 worker 从 chan 中取出任务并调用 handler 处理。
// handler 返回 nil 表示成功；返回 error 时只记录日志，不做重试（内存队列无持久化能力）。
func (q *MemoryQueue) Start(n int, handler func(Task) error) error {
	if handler == nil {
		return fmt.Errorf("queue: nil handler")
	}
	if n <= 0 {
		n = 1
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.stopped {
		return errQueueStopped
	}
	if q.started {
		return errQueueStarted
	}
	q.started = true
	for i := 0; i < n; i++ {
		q.wg.Add(1)
		go q.worker(handler)
	}
	return nil
}

func (q *MemoryQueue) worker(handler func(Task) error) {
	defer q.wg.Done()
	for {
		select {
		case task, ok := <-q.ch:
			if !ok {
				return
			}
			q.handle(handler, task)
		case <-q.stopCh:
			q.drain(handler)
			return
		}
	}
}

func (q *MemoryQueue) drain(handler func(Task) error) {
	for {
		select {
		case task := <-q.ch:
			q.handle(handler, task)
		default:
			return
		}
	}
}

func (q *MemoryQueue) handle(handler func(Task) error, task Task) {
	defer func() {
		if recovered := recover(); recovered != nil {
			log.Printf("[queue] task handler panic: %v", recovered)
		}
	}()
	if err := handler(task); err != nil {
		log.Printf("[queue] task handler failed: %v", err)
	}
}

// Shutdown 优雅关闭队列：
//   - 停止接受新任务
//   - 等待所有 worker 完成当前任务
//   - 关闭内部 chan
func (q *MemoryQueue) Shutdown() error {
	q.mu.Lock()
	if !q.stopped {
		q.stopped = true
		close(q.stopCh)
	}
	q.mu.Unlock()
	q.wg.Wait()
	return nil
}

// Len 返回当前队列中待处理的任务数量。
func (q *MemoryQueue) Len() int {
	return len(q.ch)
}
