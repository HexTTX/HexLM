/******************************************************************************
 *  File: internal/services/channel_health.go
 *  Description: Business service for health, providing HealthStatus and related types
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

package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"sync"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/kit/alert"

	"gorm.io/gorm"
)

// HealthStatus 健康状态
type HealthStatus string

const (
	HealthStatusHealthy   HealthStatus = "healthy"
	HealthStatusUnhealthy HealthStatus = "unhealthy"
	HealthStatusUnknown   HealthStatus = "unknown"
)

// ChannelHealthInfo 渠道健康信息
type ChannelHealthInfo struct {
	ChannelID   string       `json:"channel_id"`
	ChannelName string       `json:"channel_name"`
	ChannelCode string       `json:"channel_code"`
	Status      HealthStatus `json:"status"`
	Message     string       `json:"message"`
	LatencyMs   int          `json:"latency_ms"`
	LastCheck   *time.Time   `json:"last_check"`
	IsAvailable bool         `json:"is_available"` // 是否可用（status=active 且 health=healthy）
}

// ChannelHealthService 渠道健康检查服务
type ChannelHealthService struct {
	client *http.Client
	db     *gorm.DB
}

var healthService *ChannelHealthService
var healthOnce sync.Once

// NewChannelHealthService 创建渠道健康检查服务实例。允许注入 DB，便于测试；无参时使用默认 DB。
func NewChannelHealthService(db ...*gorm.DB) *ChannelHealthService {
	return &ChannelHealthService{
		client: &http.Client{Timeout: 10 * time.Second},
		db:     selectServiceDB(db...),
	}
}

// GetChannelHealthService 获取单例
func GetChannelHealthService() *ChannelHealthService {
	healthOnce.Do(func() {
		healthService = NewChannelHealthService()
	})
	return healthService
}

// CheckChannelHealth 检查单个渠道健康状态
func (s *ChannelHealthService) CheckChannelHealth(channel *models.PaymentChannel) (*ChannelHealthInfo, error) {
	info := &ChannelHealthInfo{
		ChannelID:   channel.ID,
		ChannelName: channel.Name,
		ChannelCode: channel.Code,
		Status:      HealthStatusUnknown,
		IsAvailable: false,
	}

	// 解析配置
	var config map[string]interface{}
	if channel.Config != "" {
		if err := json.Unmarshal([]byte(channel.Config), &config); err != nil {
			info.Status = HealthStatusUnhealthy
			info.Message = "配置解析失败"
			return info, s.persistChannelHealth(channel, info)
		}
	}

	// 执行健康检查
	startTime := time.Now()
	healthy, message := s.testChannelConnection(channel.Code, config)
	latency := time.Since(startTime).Milliseconds()

	info.LatencyMs = int(latency)
	info.Message = message

	if healthy {
		info.Status = HealthStatusHealthy
		info.IsAvailable = channel.Status == models.PaymentChannelStatusActive
	} else {
		info.Status = HealthStatusUnhealthy
	}

	now := time.Now()
	info.LastCheck = &now

	// 更新数据库
	updates := map[string]interface{}{
		"health_status":     string(info.Status),
		"last_health_check": now,
		"health_message":    info.Message,
		"latency_ms":        info.LatencyMs,
	}
	if err := s.db.Model(channel).Updates(updates).Error; err != nil {
		return nil, err
	}

	return info, nil
}

func (s *ChannelHealthService) persistChannelHealth(channel *models.PaymentChannel, info *ChannelHealthInfo) error {
	now := time.Now()
	info.LastCheck = &now
	return s.db.Model(channel).Updates(map[string]interface{}{
		"health_status": string(info.Status), "last_health_check": now,
		"health_message": info.Message, "latency_ms": info.LatencyMs,
	}).Error
}

// CheckAllChannels 检查所有活跃渠道
func (s *ChannelHealthService) CheckAllChannels() []ChannelHealthInfo {
	var channels []models.PaymentChannel
	if err := s.db.Where("status = ?", models.PaymentChannelStatusActive).Limit(1000).Find(&channels).Error; err != nil {
		kit.SugaredLogger.Errorf("failed to find active channels: %v", err)
		return nil
	}

	var results []ChannelHealthInfo
	for i := range channels {
		info, err := s.CheckChannelHealth(&channels[i])
		if err != nil {
			kit.SugaredLogger.Errorf("failed to persist channel health status: %v", err)
			continue
		}
		results = append(results, *info)
	}

	return results
}

// GetAvailableChannels 获取可用渠道列表（健康且活跃）
func (s *ChannelHealthService) GetAvailableChannels(userID string) ([]ChannelHealthInfo, error) {
	var channels []models.PaymentChannel
	query := s.db.Where("status = ?", models.PaymentChannelStatusActive)

	if userID != "" {
		query = query.Where("user_id = ?", userID)
	}

	if err := query.Order("sort_order ASC").Limit(1000).Find(&channels).Error; err != nil {
		return nil, err
	}

	var results []ChannelHealthInfo
	for i := range channels {
		ch := &channels[i]
		info := ChannelHealthInfo{
			ChannelID:   ch.ID,
			ChannelName: ch.Name,
			ChannelCode: ch.Code,
			Status:      HealthStatus(ch.HealthStatus),
			Message:     ch.HealthMessage,
			LatencyMs:   ch.LatencyMs,
			LastCheck:   ch.LastHealthCheck,
		}

		// 判断是否可用：状态活跃且健康
		info.IsAvailable = ch.Status == models.PaymentChannelStatusActive &&
			ch.HealthStatus == string(HealthStatusHealthy)

		results = append(results, info)
	}

	return results, nil
}

// GetChannelHealth 获取单个渠道健康信息
func (s *ChannelHealthService) GetChannelHealth(channelID string) (*ChannelHealthInfo, error) {
	var channel models.PaymentChannel
	if err := s.db.Where("id = ?", channelID).First(&channel).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("channel not found")
		}
		return nil, err
	}

	return &ChannelHealthInfo{
		ChannelID:   channel.ID,
		ChannelName: channel.Name,
		ChannelCode: channel.Code,
		Status:      HealthStatus(channel.HealthStatus),
		Message:     channel.HealthMessage,
		LatencyMs:   channel.LatencyMs,
		LastCheck:   channel.LastHealthCheck,
		IsAvailable: channel.Status == models.PaymentChannelStatusActive &&
			channel.HealthStatus == string(HealthStatusHealthy),
	}, nil
}

// testChannelConnection 测试渠道连接
func (s *ChannelHealthService) testChannelConnection(code string, config map[string]interface{}) (bool, string) {
	switch code {
	case "alipay":
		appID, _ := config["app_id"].(string)
		if appID == "" {
			return false, "缺少 app_id 配置"
		}
		resp, err := s.client.Get("https://openapi.alipay.com/gateway.do")
		if err != nil {
			return false, fmt.Sprintf("网关连接失败: %v", err)
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode == 200 {
			return true, "支付宝网关正常"
		}
		return false, fmt.Sprintf("网关响应异常: %d", resp.StatusCode)

	case "wxpay", "wechat":
		mchID, _ := config["mch_id"].(string)
		if mchID == "" {
			return false, "缺少 mch_id 配置"
		}
		resp, err := s.client.Get("https://api.mch.weixin.qq.com/")
		if err != nil {
			return false, fmt.Sprintf("网关连接失败: %v", err)
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode < 200 || resp.StatusCode >= 400 {
			return false, fmt.Sprintf("网关响应异常: %d", resp.StatusCode)
		}
		return true, "微信支付网关正常"

	case "paypal":
		clientID, _ := config["client_id"].(string)
		if clientID == "" {
			return false, "缺少 client_id 配置"
		}
		resp, err := s.client.Get("https://api.paypal.com/")
		if err != nil {
			return false, fmt.Sprintf("网关连接失败: %v", err)
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode < 200 || resp.StatusCode >= 400 {
			return false, fmt.Sprintf("网关响应异常: %d", resp.StatusCode)
		}
		return true, "PayPal 网关正常"

	case "stripe":
		apiKey, _ := config["api_key"].(string)
		if apiKey == "" {
			return false, "缺少 api_key 配置"
		}
		resp, err := s.client.Get("https://api.stripe.com/")
		if err != nil {
			return false, fmt.Sprintf("网关连接失败: %v", err)
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode < 200 || resp.StatusCode >= 400 {
			return false, fmt.Sprintf("网关响应异常: %d", resp.StatusCode)
		}
		return true, "Stripe 网关正常"

	case "card":
		return true, "卡密支付无需外部连接"

	case "balance":
		return true, "余额支付无需外部连接"

	case "manual":
		return true, "人工处理无需外部连接"

	default:
		apiURL, ok := config["api_url"].(string)
		if ok && apiURL != "" {
			if err := ValidateExternalAPIURL(apiURL); err != nil {
				return false, fmt.Sprintf("API 地址不允许访问: %v", err)
			}
			resp, err := s.client.Get(apiURL)
			if err != nil {
				return false, fmt.Sprintf("API 连接失败: %v", err)
			}
			defer func() { _ = resp.Body.Close() }()
			if resp.StatusCode >= 200 && resp.StatusCode < 400 {
				return true, "API 连接正常"
			}
			return false, fmt.Sprintf("API 响应异常: %d", resp.StatusCode)
		}
		return false, "未识别的渠道类型或缺少 API 地址"
	}
}

func ValidateExternalAPIURL(rawURL string) error {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return err
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return errors.New("仅允许 http/https")
	}
	if parsed.Hostname() == "" {
		return errors.New("缺少 host")
	}

	host := parsed.Hostname()
	if isBlockedExternalAPIHost(host) {
		return errors.New("禁止访问本地或内网地址")
	}
	return nil
}

func isBlockedExternalAPIHost(host string) bool {
	if host == "localhost" || host == "localhost.localdomain" {
		return true
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	return ip.IsLoopback() ||
		ip.IsPrivate() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() ||
		ip.IsUnspecified()
}

// StartHealthCheckScheduler 启动定时健康检查（每5分钟）
func StartHealthCheckScheduler() {
	stop := make(chan struct{})
	if !serviceSchedulerWaits.begin("health_check", func() { close(stop) }) {
		return
	}
	ticker := time.NewTicker(5 * time.Minute)
	go func() {
		defer serviceSchedulerWaits.finish("health_check")
		defer func() {
			ticker.Stop()
			if r := recover(); r != nil {
				handleHealthCheckSchedulerPanic(r)
			}
		}()

		if healthCheckSchedulerStopped(stop) {
			return
		}
		service := GetChannelHealthService()
		// 启动时先检查一次，集群中仅租约 owner 调用外部渠道。
		runInitialChannelHealthCheck(service)

		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				if healthCheckSchedulerStopped(stop) {
					return
				}
				runScheduledChannelHealthCheck(service)
			}
		}
	}()
}

func healthCheckSchedulerStopped(stop <-chan struct{}) bool {
	select {
	case <-stop:
		return true
	default:
		return false
	}
}

func runInitialChannelHealthCheck(service *ChannelHealthService) {
	runAsSchedulerLeaseOwner(service.db, "channel_health", func() {
		service.CheckAllChannels()
	})
}

func runScheduledChannelHealthCheck(service *ChannelHealthService) {
	kit.SugaredLogger.Info("starting channel health check...")
	var results []ChannelHealthInfo
	if !runAsSchedulerLeaseOwner(service.db, "channel_health", func() {
		results = service.CheckAllChannels()
	}) {
		return
	}

	healthy, unhealthy := countChannelHealthStatuses(results)
	kit.SugaredLogger.Infof("channel health check completed: %d healthy, %d unhealthy", healthy, unhealthy)
}

func countChannelHealthStatuses(results []ChannelHealthInfo) (healthy, unhealthy int) {
	for _, result := range results {
		switch result.Status {
		case HealthStatusHealthy:
			healthy++
		case HealthStatusUnhealthy:
			unhealthy++
		}
	}
	return healthy, unhealthy
}

func StopHealthCheckScheduler() {
	serviceSchedulerWaits.stop("health_check")
}

func WaitHealthCheckScheduler(ctx context.Context) error {
	return serviceSchedulerWaits.wait("health_check", ctx)
}

func handleHealthCheckSchedulerPanic(r interface{}) {
	if kit.SugaredLogger != nil {
		kit.SugaredLogger.Errorf("channel health scheduler panicked: %v", r)
	}
	alert.SendEvent("system.scheduler_panic", alert.LevelCritical,
		"scheduler_panic:channel_health",
		"channel health scheduler panic",
		fmt.Sprintf("支付渠道健康检查调度器 goroutine panic，已停止，渠道健康状态将不再自动刷新，需运维介入: %v", r),
		alert.Field{Key: "scheduler", Value: "channel_health"},
		alert.Field{Key: "panic", Value: fmt.Sprintf("%v", r)},
	)
}
