/******************************************************************************
 *  File: internal/kit/alert/alert.go
 *  Description: alert module for alert, providing Level and related types
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-06-15
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

// Package alert 提供运维告警通知能力。
//
// 设计目标：
//   - 让核心链路的"静默故障"（退款耗尽、支付发货失败、调度器 panic）能主动通知运维。
//   - 不阻塞业务：发送异步 + 超时；失败只记日志。
//   - 降级安全：未配置 webhook 时 Send 只记日志，对现有部署零破坏。
//   - 防抖：同一 alert key 在窗口期内只通知一次，避免故障风暴刷屏。
package alert

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"hexlm/internal/kit"
	"hexlm/internal/kit/queue"

	"go.uber.org/zap"
)

// Level 告警级别
type Level string

const (
	LevelCritical    Level = "critical" // 资金/数据安全、服务停摆，需立即介入
	LevelWarning     Level = "warning"  // 需关注但非立即致命
	defaultEventType       = "system.alert"
	maxDedupEntries        = 4096
)

// Field 告警附加字段（如 order_no、refund_id、scheduler_name）
type Field struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// Payload 发送到 webhook 的 JSON 结构。
// 采用通用扁平结构，兼容钉钉/飞书/企业微信的自定义机器人（按 text/json 解析）。
type Payload struct {
	EventType string  `json:"event_type,omitempty"`
	Level     Level   `json:"level"`
	Title     string  `json:"title"`
	Message   string  `json:"message"`
	Fields    []Field `json:"fields,omitempty"`
	Timestamp string  `json:"timestamp"`
	Source    string  `json:"source"`
}

type OutboxEvent struct {
	Type      string            `json:"type"`
	Level     string            `json:"level"`
	Title     string            `json:"title"`
	Message   string            `json:"message"`
	Fields    map[string]string `json:"fields,omitempty"`
	Timestamp time.Time         `json:"timestamp"`
	Source    string            `json:"source"`
}

type Outbox interface {
	Enqueue(event OutboxEvent) error
}

// Config 告警通道配置，由 bootstrap 从 config 注入。
type Config struct {
	Enabled     bool          // 总开关，false 时 Send 只记日志
	WebhookURL  string        // 目标 webhook，空时同 Enabled=false
	Source      string        // 告警来源标识（如服务名/主机名）
	DedupWindow time.Duration // 防抖窗口，同 key 内只发一次
	SendTimeout time.Duration // 单次 HTTP 发送超时
}

// Sender 抽象发送动作，便于测试注入 mock。
type Sender interface {
	Send(payload Payload) error
}

// webhookSender 生产实现：HTTP POST JSON。
type webhookSender struct {
	url    string
	source string
	client *http.Client
}

func (w *webhookSender) Send(payload Payload) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal payload: %w", err)
	}
	req, err := http.NewRequest(http.MethodPost, w.url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := w.client.Do(req)
	if err != nil {
		return fmt.Errorf("send webhook: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("webhook returned status %d", resp.StatusCode)
	}
	return nil
}

// noopSender 测试/降级用：什么都不发。
type noopSender struct{}

func (noopSender) Send(Payload) error { return nil }

var (
	mu              sync.Mutex
	current         Sender = noopSender{}
	cfg             Config
	dedup           = map[string]time.Time{} // key -> 上次发送时间
	lastDedupPrune  time.Time
	configured      bool
	outbox          Outbox
	asyncDeliveries sync.WaitGroup
	asyncMu         sync.Mutex
)

// Configure 初始化告警通道。由 bootstrap 在启动期调用一次。
// 未调用或 Enabled=false 时，Send 自动降级为只记日志。
func Configure(c Config) {
	mu.Lock()
	defer mu.Unlock()

	// 填充默认值
	if c.DedupWindow <= 0 {
		c.DedupWindow = 15 * time.Minute
	}
	if c.SendTimeout <= 0 {
		c.SendTimeout = 5 * time.Second
	}
	if c.Source == "" {
		c.Source = "hexlm"
	}

	cfg = c
	configured = true

	if c.Enabled && c.WebhookURL != "" {
		current = &webhookSender{
			url:    c.WebhookURL,
			source: c.Source,
			client: &http.Client{Timeout: c.SendTimeout},
		}
		logInfo("alert channel configured",
			zap.String("webhook", maskedURL(c.WebhookURL)),
			zap.String("dedup_window", c.DedupWindow.String()),
		)
	} else {
		current = noopSender{}
		logInfo("alert channel disabled (webhook not configured)")
	}
}

// IsEnabled 返回告警通道是否真正启用（配置了 webhook）。
func IsEnabled() bool {
	mu.Lock()
	defer mu.Unlock()
	return cfg.Enabled && cfg.WebhookURL != ""
}

func ConfigureOutbox(next Outbox) {
	mu.Lock()
	defer mu.Unlock()
	outbox = next
}

// Send 发送一条告警。绝不阻塞业务主路径：
//   - 异步 goroutine 执行实际 HTTP 发送
//   - 同 key 在 DedupWindow 内只发一次（防抖）
//   - 发送失败只记日志，不返回 error
//   - 未配置时只记 kit.Logger.Warn，不 panic
//
// alertKey 是防抖键，应为"故障类型 + 业务标识"，如 "refund_exhausted:RF-123"。
func Send(level Level, alertKey, title, message string, fields ...Field) {
	SendEvent(defaultEventType, level, alertKey, title, message, fields...)
}

// SendEvent 发送指定事件类型的告警。eventType 为空时降级为 system.alert。
func SendEvent(eventType string, level Level, alertKey, title, message string, fields ...Field) {
	if eventType == "" {
		eventType = defaultEventType
	}
	mu.Lock()
	sender := current
	outboxSender := outbox
	c := cfg
	var dedupReservation time.Time
	if c.DedupWindow <= 0 {
		c.DedupWindow = 15 * time.Minute
	}
	if c.Source == "" {
		c.Source = "hexlm"
	}
	enabled := configured && c.Enabled && c.WebhookURL != ""
	outboxEnabled := outboxSender != nil

	// 防抖检查：窗口内同 key 只发一次
	if enabled || outboxEnabled {
		now := time.Now()
		if last, ok := dedup[alertKey]; ok {
			if now.Sub(last) < c.DedupWindow {
				mu.Unlock()
				// 窗口内重复，静默跳过（这是预期行为，不打日志避免刷屏）
				return
			}
		}
		pruneDedupLocked(now, c.DedupWindow, alertKey)
		dedupReservation = now
		dedup[alertKey] = dedupReservation
	}
	mu.Unlock()

	payload := Payload{
		EventType: eventType,
		Level:     level,
		Title:     title,
		Message:   message,
		Fields:    fields,
		Timestamp: time.Now().Format(time.RFC3339),
		Source:    c.Source,
	}
	outboxEvent := OutboxEvent{
		Type:      eventType,
		Level:     string(level),
		Title:     title,
		Message:   message,
		Fields:    alertFieldsToMap(fields),
		Timestamp: time.Now(),
		Source:    c.Source,
	}

	if !enabled {
		// 降级：未配置 webhook，只记日志
		logFallback(level, title, message, fields)
	} else {
		dispatchAlertPayload(eventType, alertKey, title, payload, sender)
	}

	if outboxEnabled {
		dispatchOutboxEvent(outboxSender, outboxEvent, alertKey, title, dedupReservation)
	}
}

func dispatchAlertPayload(eventType, alertKey, title string, payload Payload, sender Sender) {
	if queue.IsInitialized() {
		payloadBytes, err := json.Marshal(payload)
		if err == nil {
			// Always enqueue under defaultEventType so every custom alert eventType routes to
			// the handler registered by RegisterQueueHandler; the specific eventType travels in Payload.
			if err := queue.Global.Enqueue(queue.Task{Type: defaultEventType, Payload: payloadBytes, MaxRetry: 2}); err == nil {
				return
			}
		}
	}
	runAsyncDelivery(func() {
		if err := sender.Send(payload); err != nil {
			logError("alert send failed", zap.String("alert_key", alertKey), zap.String("title", title), zap.String("event_type", eventType), zap.String("error", err.Error()))
		}
	})
}

func dispatchOutboxEvent(sender Outbox, event OutboxEvent, alertKey, title string, reservation time.Time) {
	runAsyncDelivery(func() {
		if err := sender.Enqueue(event); err != nil {
			mu.Lock()
			if last, ok := dedup[alertKey]; ok && last.Equal(reservation) {
				delete(dedup, alertKey)
			}
			mu.Unlock()
			logError("alert outbox enqueue failed", zap.String("alert_key", alertKey), zap.String("title", title), zap.String("error", err.Error()))
		}
	})
}

func runAsyncDelivery(delivery func()) {
	asyncMu.Lock()
	asyncDeliveries.Add(1)
	asyncMu.Unlock()
	go func() {
		defer asyncDeliveries.Done()
		delivery()
	}()
}

// WaitForAsyncDeliveriesForTest waits for direct async alert deliveries.
// It is used by package tests before they replace shared test dependencies.
func WaitForAsyncDeliveriesForTest() {
	asyncMu.Lock()
	defer asyncMu.Unlock()
	asyncDeliveries.Wait()
}

func pruneDedupLocked(now time.Time, window time.Duration, incomingKey string) {
	if _, exists := dedup[incomingKey]; !exists && len(dedup) < maxDedupEntries {
		if lastDedupPrune.IsZero() {
			lastDedupPrune = now
			return
		}
		if now.Sub(lastDedupPrune) < window {
			return
		}
	}

	for key, ts := range dedup {
		if now.Sub(ts) >= window {
			delete(dedup, key)
		}
	}
	lastDedupPrune = now

	if _, exists := dedup[incomingKey]; exists || len(dedup) < maxDedupEntries {
		return
	}

	// Evict the oldest batch so high-cardinality floods (e.g. rotating source IPs) stay bounded
	// without scanning the map on every subsequent insert.
	type entry struct {
		key string
		ts  time.Time
	}
	entries := make([]entry, 0, len(dedup))
	for key, ts := range dedup {
		entries = append(entries, entry{key: key, ts: ts})
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].ts.Before(entries[j].ts)
	})
	evictCount := len(dedup) - maxDedupEntries + max(maxDedupEntries/8, 1)
	if evictCount > len(entries) {
		evictCount = len(entries)
	}
	for i := 0; i < evictCount; i++ {
		delete(dedup, entries[i].key)
	}
}

func alertFieldsToMap(fields []Field) map[string]string {
	if len(fields) == 0 {
		return nil
	}
	out := make(map[string]string, len(fields))
	for _, field := range fields {
		out[field.Key] = field.Value
	}
	return out
}

// ResetForTest 重置内部状态，仅供测试用。
func ResetForTest() {
	mu.Lock()
	defer mu.Unlock()
	current = noopSender{}
	cfg = Config{}
	dedup = map[string]time.Time{}
	lastDedupPrune = time.Time{}
	configured = false
	outbox = nil
}

// SetSenderForTest 注入 mock sender，仅供测试用。返回还原函数。
func SetSenderForTest(s Sender) func() {
	mu.Lock()
	old := current
	wasConfigured := configured
	oldCfg := cfg
	current = s
	configured = true
	cfg = Config{Enabled: true, WebhookURL: "test://injected", DedupWindow: 15 * time.Minute}
	mu.Unlock()
	return func() {
		mu.Lock()
		current = old
		configured = wasConfigured
		cfg = oldCfg
		mu.Unlock()
	}
}

func SetOutboxForTest(next Outbox) func() {
	mu.Lock()
	old := outbox
	outbox = next
	mu.Unlock()
	return func() {
		mu.Lock()
		outbox = old
		mu.Unlock()
	}
}

func logInfo(msg string, fields ...zap.Field) {
	if kit.Logger == nil {
		return
	}
	kit.Logger.Info(msg, fields...)
}

func logError(msg string, fields ...zap.Field) {
	if kit.Logger == nil {
		return
	}
	kit.Logger.Error(msg, fields...)
}

func logFallback(level Level, title, message string, fields []Field) {
	// 避免在 kit.Logger 未初始化时（极早期）panic
	if kit.Logger == nil {
		return
	}
	zfields := []zap.Field{
		zap.String("level", string(level)),
		zap.String("title", title),
	}
	for _, f := range fields {
		zfields = append(zfields, zap.String(f.Key, f.Value))
	}
	kit.Logger.Warn("alert (no webhook configured, logged only): "+message, zfields...)
}

// maskedURL 日志中只显示 webhook 的 host，不暴露完整 URL（可能含 secret token）。
func maskedURL(raw string) string {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "[redacted]"
	}
	base := parsed.Scheme + "://" + parsed.Host
	if parsed.Path != "" && parsed.Path != "/" {
		return base + "/...(redacted)"
	}
	return base
}

// RegisterQueueHandler 注册队列处理器，使 alert 通过全局队列派发。
// 由 bootstrap.InitQueue 在全局队列初始化后调用。
func RegisterQueueHandler() error {
	return queue.RegisterHandler(defaultEventType, func(task queue.Task) error {
		var payload Payload
		if len(task.Payload) > 0 {
			if err := json.Unmarshal(task.Payload, &payload); err != nil {
				return fmt.Errorf("unmarshal alert payload: %w", err)
			}
		}
		mu.Lock()
		sender := current
		mu.Unlock()
		return sender.Send(payload)
	})
}
