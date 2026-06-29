package services

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"hexlm/database/models"

	"gorm.io/gorm"
)

// 支付限额相关错误
var (
	ErrAmountTooSmall        = errors.New("支付金额低于最小限额")
	ErrAmountTooLarge        = errors.New("支付金额超过单笔限额")
	ErrDailyLimitExceeded    = errors.New("已超过每日支付限额")
	ErrChannelLimitExceeded  = errors.New("支付渠道已达每日限额")
	ErrPlatformLimitExceeded = errors.New("平台已达每日限额")
	ErrPaymentChannelMissing = errors.New("支付渠道不存在或未启用")
	ErrPaymentChannelInvalid = errors.New("支付渠道限额配置无效")
)

// PaymentLimitConfig 限额配置
type PaymentLimitConfig struct {
	// 单笔限额
	MinAmount float64 `json:"min_amount"` // 最小金额
	MaxAmount float64 `json:"max_amount"` // 最大金额 (0 表示不限)

	// 用户每日限额
	UserDailyLimit float64 `json:"user_daily_limit"` // 用户每日限额 (0 表示不限)

	// 渠道每日限额
	ChannelDailyLimit float64 `json:"channel_daily_limit"` // 渠道每日限额 (0 表示不限)

	// 平台每日限额
	PlatformDailyLimit float64 `json:"platform_daily_limit"` // 平台每日限额 (0 表示不限)
}

// DefaultPaymentLimitConfig 默认限额配置
var DefaultPaymentLimitConfig = PaymentLimitConfig{
	MinAmount:          1,      // 最小 1 元
	MaxAmount:          50000,  // 最大 50000 元
	UserDailyLimit:     100000, // 用户每日 10 万元
	ChannelDailyLimit:  500000, // 渠道每日 50 万元
	PlatformDailyLimit: 0,      // 平台不限
}

// PaymentLimitService 支付限额服务
type PaymentLimitService struct {
	config PaymentLimitConfig
	db     *gorm.DB
}

// NewPaymentLimitService 创建限额服务
func NewPaymentLimitService(config PaymentLimitConfig, db ...*gorm.DB) *PaymentLimitService {
	return &PaymentLimitService{config: config, db: selectServiceDB(db...)}
}

// CheckLimit 检查支付限额
// 返回 nil 表示通过，否则返回具体错误
func (s *PaymentLimitService) CheckLimit(userID, channelCode string, amount float64) error {
	channel, err := s.getActivePaymentChannelByCode(channelCode)
	if err != nil {
		return err
	}
	return s.CheckLimitForChannel(userID, channel, amount)
}

// CheckLimitForChannel 按指定渠道检查支付限额。
func (s *PaymentLimitService) CheckLimitForChannel(userID string, channel *models.PaymentChannel, amount float64) error {
	return s.CheckLimitForChannelAndBuyer(userID, "", channel, amount)
}

// CheckLimitForChannelAndBuyer 按指定渠道检查支付限额，buyerUsername 用于公开商城无 user_id 的订单。
func (s *PaymentLimitService) CheckLimitForChannelAndBuyer(userID, buyerUsername string, channel *models.PaymentChannel, amount float64) error {
	if channel == nil || channel.Status != models.PaymentChannelStatusActive {
		return ErrPaymentChannelMissing
	}

	// 1. 检查单笔限额
	minAmount := s.channelMinAmount(channel)
	if amount < minAmount {
		return ErrAmountTooSmall
	}
	maxAmount := s.channelMaxAmount(channel)
	if maxAmount > 0 && amount > maxAmount {
		return ErrAmountTooLarge
	}

	// 2. 检查用户每日限额
	if (userID != "" || buyerUsername != "") && s.config.UserDailyLimit > 0 {
		userDaily, err := s.getBuyerDailyAmount(userID, buyerUsername)
		if err != nil {
			return err
		}
		if userDaily+amount > s.config.UserDailyLimit {
			return ErrDailyLimitExceeded
		}
	}

	// 3. 检查渠道每日限额
	channelDailyLimit, err := s.parseChannelDailyLimit(channel)
	if err != nil {
		return err
	}
	if channelDailyLimit > 0 {
		channelDaily, err := s.getChannelDailyAmount(channel.Code)
		if err != nil {
			return err
		}
		if channelDaily+amount > channelDailyLimit {
			return ErrChannelLimitExceeded
		}
	}

	// 4. 检查平台每日限额
	if s.config.PlatformDailyLimit > 0 {
		platformDaily, err := s.getPlatformDailyAmount()
		if err != nil {
			return err
		}
		if platformDaily+amount > s.config.PlatformDailyLimit {
			return ErrPlatformLimitExceeded
		}
	}

	return nil
}

func (s *PaymentLimitService) channelMinAmount(channel *models.PaymentChannel) float64 {
	if channel.MinAmount > 0 {
		return channel.MinAmount
	}
	return s.config.MinAmount
}

func (s *PaymentLimitService) channelMaxAmount(channel *models.PaymentChannel) float64 {
	if channel.MaxAmount > 0 {
		return channel.MaxAmount
	}
	return s.config.MaxAmount
}

func (s *PaymentLimitService) getActivePaymentChannelByCode(channelCode string) (*models.PaymentChannel, error) {
	var channel models.PaymentChannel
	if err := s.db.Where("code = ? AND status = ?", channelCode, models.PaymentChannelStatusActive).
		Order("sort_order ASC, created_at DESC").
		First(&channel).Error; err != nil {
		return nil, ErrPaymentChannelMissing
	}
	return &channel, nil
}

func (s *PaymentLimitService) parseChannelDailyLimit(channel *models.PaymentChannel) (float64, error) {
	if channel.Config == "" {
		return s.config.ChannelDailyLimit, nil
	}

	var config map[string]interface{}
	if err := json.Unmarshal([]byte(channel.Config), &config); err != nil {
		return 0, fmt.Errorf("%w: channel_daily_limit", ErrPaymentChannelInvalid)
	}

	raw, ok := config["channel_daily_limit"]
	if !ok || raw == nil {
		return s.config.ChannelDailyLimit, nil
	}

	var limit float64
	switch value := raw.(type) {
	case float64:
		limit = value
	case int:
		limit = float64(value)
	case string:
		if value == "" {
			return s.config.ChannelDailyLimit, nil
		}
		parsed, err := strconv.ParseFloat(value, 64)
		if err != nil {
			return 0, fmt.Errorf("%w: channel_daily_limit", ErrPaymentChannelInvalid)
		}
		limit = parsed
	default:
		return 0, fmt.Errorf("%w: channel_daily_limit", ErrPaymentChannelInvalid)
	}

	if limit < 0 {
		return 0, fmt.Errorf("%w: channel_daily_limit", ErrPaymentChannelInvalid)
	}
	if limit == 0 {
		return s.config.ChannelDailyLimit, nil
	}
	return limit, nil
}

// getUserDailyAmount 获取用户当日已支付金额
func (s *PaymentLimitService) getUserDailyAmount(userID string) (float64, error) {
	return s.getBuyerDailyAmount(userID, "")
}

func (s *PaymentLimitService) getBuyerDailyAmount(userID, username string) (float64, error) {
	var total float64
	today := time.Now().Format("2006-01-02")
	startTime, _ := time.Parse("2006-01-02", today)
	endTime := startTime.Add(24 * time.Hour)

	query := s.db.Model(&models.Order{}).
		Where("status IN ? AND paid_at BETWEEN ? AND ?",
			[]string{models.OrderStatusPaid, models.OrderStatusDelivered, models.OrderStatusCompleted},
			startTime, endTime)
	if userID != "" && username != "" {
		query = query.Where("(user_id = ? OR username = ?)", userID, username)
	} else if userID != "" {
		query = query.Where("user_id = ?", userID)
	} else if username != "" {
		query = query.Where("username = ?", username)
	} else {
		return 0, nil
	}

	err := query.
		Select("COALESCE(SUM(total_amount), 0)").
		Scan(&total).Error

	return total, err
}

// getChannelDailyAmount 获取渠道当日已支付金额
func (s *PaymentLimitService) getChannelDailyAmount(channelCode string) (float64, error) {
	var total float64
	today := time.Now().Format("2006-01-02")
	startTime, _ := time.Parse("2006-01-02", today)
	endTime := startTime.Add(24 * time.Hour)

	err := s.db.Model(&models.Order{}).
		Where("payment_method = ? AND status IN ? AND paid_at BETWEEN ? AND ?",
			channelCode,
			[]string{models.OrderStatusPaid, models.OrderStatusDelivered, models.OrderStatusCompleted},
			startTime, endTime).
		Select("COALESCE(SUM(total_amount), 0)").
		Scan(&total).Error

	return total, err
}

// getPlatformDailyAmount 获取平台当日已支付金额
func (s *PaymentLimitService) getPlatformDailyAmount() (float64, error) {
	var total float64
	today := time.Now().Format("2006-01-02")
	startTime, _ := time.Parse("2006-01-02", today)
	endTime := startTime.Add(24 * time.Hour)

	err := s.db.Model(&models.Order{}).
		Where("status IN ? AND paid_at BETWEEN ? AND ?",
			[]string{models.OrderStatusPaid, models.OrderStatusDelivered, models.OrderStatusCompleted},
			startTime, endTime).
		Select("COALESCE(SUM(total_amount), 0)").
		Scan(&total).Error

	return total, err
}

// GetUserDailyStats 获取用户当日支付统计
func (s *PaymentLimitService) GetUserDailyStats(userID string) (count int, amount float64, err error) {
	today := time.Now().Format("2006-01-02")
	startTime, _ := time.Parse("2006-01-02", today)
	endTime := startTime.Add(24 * time.Hour)

	var stats struct {
		Count  int
		Amount float64
	}

	err = s.db.Model(&models.Order{}).
		Where("user_id = ? AND status IN ? AND paid_at BETWEEN ? AND ?",
			userID,
			[]string{models.OrderStatusPaid, models.OrderStatusDelivered, models.OrderStatusCompleted},
			startTime, endTime).
		Select("COUNT(*) as count, COALESCE(SUM(total_amount), 0) as amount").
		Scan(&stats).Error

	return stats.Count, stats.Amount, err
}

// GetLimitInfo 获取限额信息（用于前端展示）
func (s *PaymentLimitService) GetLimitInfo(userID, channelCode string) map[string]interface{} {
	channel, channelErr := s.getActivePaymentChannelByCode(channelCode)
	minAmount := s.config.MinAmount
	maxAmount := s.config.MaxAmount
	if channelErr == nil {
		minAmount = s.channelMinAmount(channel)
		maxAmount = s.channelMaxAmount(channel)
	}
	info := map[string]interface{}{
		"min_amount": minAmount,
		"max_amount": maxAmount,
	}

	// 用户当日已支付
	if s.config.UserDailyLimit > 0 {
		userDaily, _ := s.getUserDailyAmount(userID)
		info["user_daily_used"] = userDaily
		info["user_daily_limit"] = s.config.UserDailyLimit
		info["user_daily_remaining"] = max(0, s.config.UserDailyLimit-userDaily)
	}

	// 渠道当日已支付
	channelDailyLimit, _ := s.getChannelDailyLimit(channelCode)
	if channelDailyLimit > 0 {
		channelDaily, _ := s.getChannelDailyAmount(channelCode)
		info["channel_daily_used"] = channelDaily
		info["channel_daily_limit"] = channelDailyLimit
		info["channel_daily_remaining"] = max(0, channelDailyLimit-channelDaily)
	}

	// 平台当日已支付
	if s.config.PlatformDailyLimit > 0 {
		platformDaily, _ := s.getPlatformDailyAmount()
		info["platform_daily_used"] = platformDaily
		info["platform_daily_limit"] = s.config.PlatformDailyLimit
		info["platform_daily_remaining"] = max(0, s.config.PlatformDailyLimit-platformDaily)
	}

	return info
}

// MethodLimitStatus 渠道限额状态
type MethodLimitStatus struct {
	DailyLimit float64 `json:"daily_limit"` // 每日限额
	Used       float64 `json:"used"`        // 已使用
	Remaining  float64 `json:"remaining"`   // 剩余
	Available  bool    `json:"available"`   // 是否可用
}

// QueryMethodLimits 批量查询渠道限额状态（优化版：单次 groupBy 查询）
func (s *PaymentLimitService) QueryMethodLimits(paymentMethods []string) (map[string]MethodLimitStatus, error) {
	result := make(map[string]MethodLimitStatus)

	if len(paymentMethods) == 0 {
		return result, nil
	}

	// 获取当日开始时间
	today := time.Now().Format("2006-01-02")
	startTime, _ := time.Parse("2006-01-02", today)

	// 单次 groupBy 查询所有渠道统计
	type methodAgg struct {
		PaymentMethod string
		TotalAmount   float64
	}

	var usageAggs []methodAgg
	err := s.db.Model(&models.Order{}).
		Select("payment_method, SUM(total_amount) as total_amount").
		Where("payment_method IN ? AND status IN ? AND paid_at >= ?",
			paymentMethods,
			[]string{models.OrderStatusPaid, models.OrderStatusDelivered, models.OrderStatusCompleted},
			startTime).
		Group("payment_method").
		Scan(&usageAggs).Error

	if err != nil {
		return nil, err
	}

	// 构建使用量映射
	usageMap := make(map[string]float64)
	for _, agg := range usageAggs {
		usageMap[agg.PaymentMethod] = agg.TotalAmount
	}

	// 构建结果
	for _, method := range paymentMethods {
		dailyLimit, err := s.getChannelDailyLimit(method)
		if err != nil {
			return nil, err
		}
		used := usageMap[method]
		var remaining float64
		if dailyLimit > 0 {
			remaining = max(0, dailyLimit-used)
		} else {
			remaining = -1 // 表示无限制
		}

		result[method] = MethodLimitStatus{
			DailyLimit: dailyLimit,
			Used:       used,
			Remaining:  remaining,
			Available:  dailyLimit == 0 || used < dailyLimit,
		}
	}

	return result, nil
}

// getChannelDailyLimit 获取渠道每日限额。
func (s *PaymentLimitService) getChannelDailyLimit(method string) (float64, error) {
	channel, err := s.getActivePaymentChannelByCode(method)
	if err != nil {
		return 0, err
	}
	return s.parseChannelDailyLimit(channel)
}

// BatchCheckLimits 批量检查多个用户的限额（优化版）
func (s *PaymentLimitService) BatchCheckLimits(userIDs []string, channelCode string) (map[string]bool, error) {
	result := make(map[string]bool)

	if len(userIDs) == 0 || s.config.UserDailyLimit <= 0 {
		for _, uid := range userIDs {
			result[uid] = true
		}
		return result, nil
	}

	// 获取当日开始时间
	today := time.Now().Format("2006-01-02")
	startTime, _ := time.Parse("2006-01-02", today)

	// 单次 groupBy 查询所有用户统计
	type userAgg struct {
		UserID      string
		TotalAmount float64
	}

	var usageAggs []userAgg
	err := s.db.Model(&models.Order{}).
		Select("user_id, SUM(total_amount) as total_amount").
		Where("user_id IN ? AND status IN ? AND paid_at >= ?",
			userIDs,
			[]string{models.OrderStatusPaid, models.OrderStatusDelivered, models.OrderStatusCompleted},
			startTime).
		Group("user_id").
		Scan(&usageAggs).Error

	if err != nil {
		return nil, err
	}

	// 构建使用量映射
	usageMap := make(map[string]float64)
	for _, agg := range usageAggs {
		usageMap[agg.UserID] = agg.TotalAmount
	}

	// 检查每个用户
	for _, uid := range userIDs {
		used := usageMap[uid]
		result[uid] = used < s.config.UserDailyLimit
	}

	return result, nil
}

// max 返回较大值
func max(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}
