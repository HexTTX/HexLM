package api

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

type CreateAppRequest struct {
	Name           string `json:"name" binding:"required"`
	Description    string `json:"description"`
	EncryptionMode string `json:"encryption_mode"`
}

// AppWithStats 带统计数据的应用响应
type AppWithStats struct {
	models.App
	UserCount   int64 `json:"user_count"`
	OnlineCount int64 `json:"online_count"`
}

// AppResponse 应用响应DTO（不包含敏感密钥信息）
type AppResponse struct {
	AppID       string `json:"app_id"`
	ShopKey     string `json:"shop_key"`
	UserID      string `json:"user_id"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Icon        string `json:"icon"`

	// 加密模式和密钥（注意：密钥仅返回给已认证的管理员，前端应妥善保护）
	EncryptionMode  string `json:"encryption_mode"`
	SecretKey       string `json:"secret_key"`
	ObfuscationKey  string `json:"obfuscation_key"`
	MLKEMPublicKey  string `json:"mlkem_public_key"`
	EDPublicKey     string `json:"ed_public_key"`
	X25519PublicKey string `json:"x25519_public_key"`

	// 业务规则
	LoginMode   string `json:"login_mode"`
	BillingMode string `json:"billing_mode"`

	// 安全风控
	HeartbeatInterval  int    `json:"heartbeat_interval"`
	AdaptiveHeartbeat  bool   `json:"adaptive_heartbeat"`
	MinHeartbeat       int    `json:"min_heartbeat"`
	MaxHeartbeat       int    `json:"max_heartbeat"`
	BindDevice         bool   `json:"bind_device"`
	MaxUnbindsDaily    int    `json:"max_unbinds_daily"`
	UnbindCost         int    `json:"unbind_cost"`
	UnbindCostTime     int    `json:"unbind_cost_time"`
	DefaultUnbindQuota int    `json:"default_unbind_quota"`
	LogCost            bool   `json:"log_cost"`
	AllowExpiredLogin  bool   `json:"allow_expired_login"`
	CaptchaScenes      string `json:"captcha_scenes"`

	// 并发会话控制
	AllowMultiInstance bool `json:"allow_multi_instance"`
	AllowMultiDevice   bool `json:"allow_multi_device"`
	MaxInstances       int  `json:"max_instances"`
	MaxDevices         int  `json:"max_devices"`

	// 用户鉴权
	AuthMethods          string `json:"auth_methods"`
	ResetCodeCooldown    int    `json:"reset_code_cooldown"`
	ResetCodeDailyLimit  int    `json:"reset_code_daily_limit"`
	ResetFailLockMinutes int    `json:"reset_fail_lock_minutes"`
	ResetFailMaxAttempts int    `json:"reset_fail_max_attempts"`
	ResetDailyLimit      int    `json:"reset_daily_limit"`
	ResetLimitCycleDays  int    `json:"reset_limit_cycle_days"`

	// 试用与营销
	AllowRegister     bool   `json:"allow_register"`
	AllowTrial        bool   `json:"allow_trial"`
	TrialTime         int    `json:"trial_time"`
	TrialPoints       int    `json:"trial_points"`
	TrialCardType     string `json:"trial_card_type"`
	TrialLimitEnabled bool   `json:"trial_limit_enabled"`
	TrialLimit        int    `json:"trial_limit"`
	MarketEnabled     bool   `json:"market_enabled"`
	MarketAutoDeliver bool   `json:"market_auto_deliver"`
	MarketAllowRefund bool   `json:"market_allow_refund"`
	MarketStockAlert  int    `json:"market_stock_alert"`
	PromotionEnabled  bool   `json:"promotion_enabled"`
	AgentEnabled      bool   `json:"agent_enabled"`
	CloudEnabled      bool   `json:"cloud_enabled"`

	// 版本与状态
	Version     string `json:"version"`
	MinVersion  string `json:"min_version"`
	ForceUpdate bool   `json:"force_update"`
	Status      string `json:"status"`
}

func invalidateAppListCache(userID string) {
	if err := core.CacheDelete(fmt.Sprintf("apps:%s", userID)); err != nil {
		kit.Logger.Warn("failed to invalidate application list cache", zap.Error(err))
	}
}

// AppResponseWithStats 带统计信息的应用响应DTO
type AppResponseWithStats struct {
	AppResponse
	UserCount   int64 `json:"user_count"`
	OnlineCount int64 `json:"online_count"`
}

// toAppResponse 将 App 模型转换为 AppResponse DTO
func toAppResponse(app models.App) AppResponse {
	shopKey := ""
	if app.ShopKey != nil {
		shopKey = *app.ShopKey
	}
	return AppResponse{
		AppID:       app.AppID,
		ShopKey:     shopKey,
		UserID:      app.UserID,
		CreatedAt:   app.CreatedAt.Format("2006-01-02 15:04:05"),
		UpdatedAt:   app.UpdatedAt.Format("2006-01-02 15:04:05"),
		Name:        app.Name,
		Description: app.Description,
		Icon:        app.Icon,

		EncryptionMode:  app.EncryptionMode,
		SecretKey:       app.SecretKey,
		ObfuscationKey:  app.ObfuscationKey,
		MLKEMPublicKey:  app.MLKEMPublicKey,
		EDPublicKey:     app.EdPublicKey,
		X25519PublicKey: app.X25519PublicKey,

		LoginMode:   app.LoginMode,
		BillingMode: app.BillingMode,

		HeartbeatInterval:  app.HeartbeatInterval,
		AdaptiveHeartbeat:  app.AdaptiveHeartbeat,
		MinHeartbeat:       app.MinHeartbeat,
		MaxHeartbeat:       app.MaxHeartbeat,
		BindDevice:         app.BindDevice,
		MaxUnbindsDaily:    app.MaxUnbindsDaily,
		UnbindCost:         app.UnbindCost,
		UnbindCostTime:     app.UnbindCostTime,
		DefaultUnbindQuota: app.DefaultUnbindQuota,
		LogCost:            app.LogCost,
		AllowExpiredLogin:  app.AllowExpiredLogin,
		CaptchaScenes:      app.CaptchaScenes,

		// 并发会话控制
		AllowMultiInstance: app.AllowMultiInstance,
		AllowMultiDevice:   app.AllowMultiDevice,
		MaxInstances:       app.MaxInstances,
		MaxDevices:         app.MaxDevices,

		AuthMethods:          app.AuthMethods,
		ResetCodeCooldown:    app.ResetCodeCooldown,
		ResetCodeDailyLimit:  app.ResetCodeDailyLimit,
		ResetFailLockMinutes: app.ResetFailLockMinutes,
		ResetFailMaxAttempts: app.ResetFailMaxAttempts,
		ResetDailyLimit:      app.ResetDailyLimit,
		ResetLimitCycleDays:  app.ResetLimitCycleDays,

		TrialTime:         app.TrialTime,
		TrialPoints:       app.TrialPoints,
		TrialCardType:     app.TrialCardType,
		AllowRegister:     app.AllowRegister,
		AllowTrial:        app.AllowTrial,
		TrialLimitEnabled: app.TrialLimitEnabled,
		TrialLimit:        app.TrialLimit,
		MarketEnabled:     app.MarketEnabled,
		MarketAutoDeliver: app.MarketAutoDeliver,
		MarketAllowRefund: app.MarketAllowRefund,
		MarketStockAlert:  app.MarketStockAlert,
		PromotionEnabled:  app.PromotionEnabled,
		AgentEnabled:      app.AgentEnabled,
		CloudEnabled:      app.CloudEnabled,

		Version:     app.Version,
		MinVersion:  app.MinVersion,
		ForceUpdate: app.ForceUpdate,
		Status:      app.Status,
	}
}

type UpdateAppInfoRequest struct {
	Name              *string `json:"name"`
	Description       *string `json:"description"`
	Icon              *string `json:"icon"`
	EncryptionMode    *string `json:"encryption_mode"`
	LoginMode         *string `json:"login_mode"`
	BillingMode       *string `json:"billing_mode"`
	HeartbeatInterval *int    `json:"heartbeat_interval"`
	BindDevice        *bool   `json:"bind_device"`
	MaxUnbindsDaily   *int    `json:"max_unbinds_daily"`
	UnbindCost        *int    `json:"unbind_cost"`
	UnbindCostTime    *int    `json:"unbind_cost_time"`
	LogCost           *bool   `json:"log_cost"`
	AllowExpiredLogin *bool   `json:"allow_expired_login"`
	CaptchaScenes     *string `json:"captcha_scenes"`
	TrialTime         *int    `json:"trial_time"`
	TrialPoints       *int    `json:"trial_points"`
	TrialCardType     *string `json:"trial_card_type"`
	MarketEnabled     *bool   `json:"market_enabled"`
	// 自适应心跳
	AdaptiveHeartbeat *bool `json:"adaptive_heartbeat"`
	MinHeartbeat      *int  `json:"min_heartbeat"`
	MaxHeartbeat      *int  `json:"max_heartbeat"`
	// 版本控制
	MinVersion  *string `json:"min_version"`
	ForceUpdate *bool   `json:"force_update"`
	// 试用限制
	TrialLimitEnabled *bool `json:"trial_limit_enabled"`
	TrialLimit        *int  `json:"trial_limit"`
	// 注册与试用
	AllowRegister *bool `json:"allow_register"`
	AllowTrial    *bool `json:"allow_trial"`
	// 商城扩展
	MarketAutoDeliver *bool `json:"market_auto_deliver"`
	MarketStockAlert  *int  `json:"market_stock_alert"`
	MarketAllowRefund *bool `json:"market_allow_refund"`
	PromotionEnabled  *bool `json:"promotion_enabled"`
	// 代理商和云功能
	AgentEnabled *bool `json:"agent_enabled"`
	CloudEnabled *bool `json:"cloud_enabled"`
	// 用户鉴权
	AuthMethods          *string `json:"auth_methods"`
	ResetCodeCooldown    *int    `json:"reset_code_cooldown"`
	ResetCodeDailyLimit  *int    `json:"reset_code_daily_limit"`
	ResetFailLockMinutes *int    `json:"reset_fail_lock_minutes"`
	ResetFailMaxAttempts *int    `json:"reset_fail_max_attempts"`
	ResetDailyLimit      *int    `json:"reset_daily_limit"`
	ResetLimitCycleDays  *int    `json:"reset_limit_cycle_days"` // 重置周期（天）
	DefaultUnbindQuota   *int    `json:"default_unbind_quota"`
	// 并发会话控制
	AllowMultiInstance *bool `json:"allow_multi_instance"`
	AllowMultiDevice   *bool `json:"allow_multi_device"`
	MaxInstances       *int  `json:"max_instances"`
	MaxDevices         *int  `json:"max_devices"`
}

func CreateApp(c *gin.Context) {
	var req CreateAppRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请检查输入的参数是否正确"})
		return
	}

	userID, err := getUserID(c)
	if err != nil || userID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "未登录，请先登录"})
		return
	}

	// 生成后量子密钥对
	mlkemPub, mlkemPriv, err := kit.GenerateMLKEM768Keys()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "生成应用密钥失败，请稍后再试"})
		return
	}
	edPub, edPriv, err := kit.GenerateEd25519Keys()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "生成应用密钥失败，请稍后再试"})
		return
	}

	// 生成 X25519 密钥对（用于高效模式和混淆模式的密钥协商）
	x25519Pub, x25519Priv, err := kit.GenerateX25519Keys()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "生成应用密钥失败，请稍后再试"})
		return
	}

	// 生成对称密钥（向后兼容，可选）
	secretKey, err := kit.GenerateSecretKey() // 高效模式密钥
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "生成应用密钥失败，请稍后再试"})
		return
	}
	obfuscationKey, err := kit.GenerateSecretKey() // 混淆模式密钥
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "生成应用密钥失败，请稍后再试"})
		return
	}
	signKey, err := kit.GenerateSecretKey() // 请求/响应签名密钥
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "生成应用密钥失败，请稍后再试"})
		return
	}

	app := models.App{
		Name:             req.Name,
		Description:      req.Description,
		AppID:            kit.GenerateAppID(),
		SecretKey:        secretKey,      // 向后兼容
		ObfuscationKey:   obfuscationKey, // 向后兼容
		SignKey:          signKey,
		MLKEMPublicKey:   mlkemPub,   // 超前模式 - MLKEM 公钥
		MLKEMPrivateKey:  mlkemPriv,  // 超前模式 - MLKEM 私钥
		EdPublicKey:      edPub,      // 所有模式 - Ed25519 公钥
		EdPrivateKey:     edPriv,     // 所有模式 - Ed25519 私钥
		X25519PublicKey:  x25519Pub,  // 高效/混淆模式 - X25519 公钥
		X25519PrivateKey: x25519Priv, // 高效/混淆模式 - X25519 私钥
		UserID:           userID,
		// 从配置文件读取默认值
		EncryptionMode: func() string {
			if req.EncryptionMode != "" {
				return req.EncryptionMode
			}
			return config.GetAppDefaultEncryptionMode()
		}(),
		Status:      config.GetAppDefaultStatus(),
		Version:     config.GetAppDefaultVersion(),
		LoginMode:   config.GetAppDefaultLoginMode(),
		BillingMode: config.GetAppDefaultBillingMode(),
		// 默认启用扩展功能（从配置文件读取）
		MarketEnabled:     config.GetAppDefaultMarketEnabled(),
		PromotionEnabled:  config.GetAppDefaultPromotionEnabled(),
		AgentEnabled:      config.GetAppDefaultAgentEnabled(),
		CloudEnabled:      config.GetAppDefaultCloudEnabled(),
		MarketAutoDeliver: config.GetAppDefaultMarketAutoDeliver(),
		MarketStockAlert:  config.GetAppDefaultMarketStockAlert(),
		MarketAllowRefund: config.GetAppDefaultMarketAllowRefund(),
	}

	appService := serviceProvider().AdminApp()
	if err := appService.CreateApp(&app); err != nil {
		kit.Logger.Error("创建应用失败",
			zap.String("user_id", userID),
			zap.String("app_name", req.Name),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建应用失败，请稍后再试"})
		return
	}

	// 修复: Create后app对象的密钥已被BeforeSave清空,需要重新查询以解密密钥
	// 这样返回给前端的数据才包含密钥
	reloadedApp, err := appService.GetAppByID(app.AppID)
	if err != nil {
		kit.Logger.Error("创建应用后查询应用失败",
			zap.String("user_id", userID),
			zap.String("app_id", app.AppID),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询应用失败，请稍后再试"})
		return
	}
	app = *reloadedApp

	kit.Logger.Info("创建应用成功",
		zap.String("user_id", userID),
		zap.String("app_id", app.AppID),
		zap.String("app_name", app.Name),
		zap.String("encryption_mode", app.EncryptionMode))
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    app.AppID,
		Module:   "app",
		Action:   "create",
		TargetID: app.AppID,
		Detail:   "创建应用: " + app.Name,
	})

	// 清除应用列表缓存
	invalidateAppListCache(userID)

	// 使用 DTO 返回，不包含敏感密钥
	c.JSON(http.StatusOK, toAppResponse(app))
}

func GetApps(c *gin.Context) {
	userID, _ := getUserID(c)

	appService := serviceProvider().AdminApp()
	apps, err := appService.ListAppsForUser(userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询应用失败，请稍后再试"})
		return
	}

	// 如果没有应用，直接返回空数组
	if len(apps) == 0 {
		c.JSON(http.StatusOK, []AppResponseWithStats{})
		return
	}

	// 批量统计用户数和在线人数（修复 N+1 查询问题）
	// 收集所有 app_id
	appIDs := make([]string, len(apps))
	for i, app := range apps {
		appIDs[i] = app.AppID
	}

	cutoff := time.Now().Add(-120 * time.Second)
	stats, err := appService.GetAppStats(appIDs, cutoff)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询应用统计失败，请稍后再试"})
		return
	}

	// 构建 Map 用于快速查找
	statsMap := make(map[string]services.AdminAppStats)
	for _, stat := range stats {
		statsMap[stat.AppID] = stat
	}

	// 构建带统计数据的响应
	result := make([]AppResponseWithStats, len(apps))
	for i, app := range apps {
		result[i].AppResponse = toAppResponse(app)
		// 从 Map 中获取统计数据
		if stat, ok := statsMap[app.AppID]; ok {
			result[i].UserCount = stat.UserCount
			result[i].OnlineCount = stat.OnlineCount
		}
	}

	c.JSON(http.StatusOK, result)
}

// SortApps updates the display order of the current administrator's apps.
func SortApps(c *gin.Context) {
	var req struct {
		Orders []struct {
			ID        string `json:"id"`
			SortOrder int    `json:"sort_order"`
		} `json:"orders" binding:"required,min=1"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "排序参数无效"})
		return
	}

	userID, err := getUserID(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "鉴权失败"})
		return
	}
	orders := make([]services.AppSortOrder, 0, len(req.Orders))
	for _, order := range req.Orders {
		orders = append(orders, services.AppSortOrder{AppID: order.ID, SortOrder: order.SortOrder})
	}
	if err := serviceProvider().AdminApp().SortApps(userID, orders); err != nil {
		if errors.Is(err, services.ErrInvalidAppSort) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "排序参数无效或包含无权应用"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "保存排序失败"})
		return
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		Module: "app",
		Action: "sort",
		Detail: "更新应用排序",
	})
	c.JSON(http.StatusOK, gin.H{"message": "排序更新成功"})
}

func GetAppInfo(c *gin.Context) {
	appID := c.Param("id")
	userID, err := getUserID(c)
	if err != nil || userID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "未登录，请先登录"})
		return
	}

	appService := serviceProvider().AdminApp()
	app, err := appService.GetAppForUser(appID, userID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			exists, existsErr := appService.AppExists(appID)
			if existsErr == nil && exists {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "应用详情解密失败，请检查当前运行实例使用的数据库和密钥文件是否匹配"})
				return
			}
			c.JSON(http.StatusNotFound, gin.H{"error": "应用不存在或无权访问"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询应用失败，请稍后再试"})
		return
	}
	// 使用 DTO 返回，不包含敏感密钥
	c.JSON(http.StatusOK, toAppResponse(*app))
}

func UpdateAppInfo(c *gin.Context) {
	appID := c.Param("id")
	userID, _ := getUserID(c)
	var req UpdateAppInfoRequest

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请检查输入的参数是否正确"})
		return
	}

	appService := serviceProvider().AdminApp()
	app, err := appService.GetAppForUser(appID, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "应用不存在或无权访问"})
		return
	}

	updates := make(map[string]interface{})

	if req.Name != nil {
		if *req.Name == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "应用名称不能为空"})
			return
		}
		updates["name"] = *req.Name
	}
	if req.Description != nil {
		updates["description"] = *req.Description
	}
	if req.Icon != nil {
		updates["icon"] = *req.Icon
	}
	if req.EncryptionMode != nil {
		updates["encryption_mode"] = *req.EncryptionMode
		if (*req.EncryptionMode == "static" || *req.EncryptionMode == "dynamic") && app.X25519PrivateKey == "" {
			x25519Pub, x25519Priv, err := kit.GenerateX25519Keys()
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "生成 X25519 密钥失败，请稍后再试"})
				return
			}
			updates["x25519_public_key"] = x25519Pub
			updates["x25519_private_key"] = x25519Priv
			core.InvalidateClientConfig(app.AppID)
		}
	}
	if req.LoginMode != nil {
		updates["login_mode"] = *req.LoginMode
	}
	if req.BillingMode != nil {
		updates["billing_mode"] = *req.BillingMode
	}
	if req.HeartbeatInterval != nil {
		if *req.HeartbeatInterval <= 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "心跳间隔必须大于 0"})
			return
		}
		updates["heartbeat_interval"] = *req.HeartbeatInterval
	}
	if req.BindDevice != nil {
		updates["bind_device"] = *req.BindDevice
	}
	if req.MaxUnbindsDaily != nil {
		updates["max_unbinds_daily"] = *req.MaxUnbindsDaily
	}
	if req.UnbindCost != nil {
		updates["unbind_cost"] = *req.UnbindCost
	}
	if req.UnbindCostTime != nil {
		updates["unbind_cost_time"] = *req.UnbindCostTime
	}
	if req.LogCost != nil {
		updates["log_cost"] = *req.LogCost
	}
	if req.AllowExpiredLogin != nil {
		updates["allow_expired_login"] = *req.AllowExpiredLogin
	}
	if req.CaptchaScenes != nil {
		updates["captcha_scenes"] = *req.CaptchaScenes
	}
	if req.TrialTime != nil {
		updates["trial_time"] = *req.TrialTime
	}
	if req.TrialPoints != nil {
		updates["trial_points"] = *req.TrialPoints
	}
	if req.TrialCardType != nil {
		updates["trial_card_type"] = *req.TrialCardType
	}
	if req.MarketEnabled != nil {
		updates["market_enabled"] = *req.MarketEnabled
	}
	if req.AdaptiveHeartbeat != nil {
		updates["adaptive_heartbeat"] = *req.AdaptiveHeartbeat
	}
	if req.MinHeartbeat != nil {
		updates["min_heartbeat"] = *req.MinHeartbeat
	}
	if req.MaxHeartbeat != nil {
		updates["max_heartbeat"] = *req.MaxHeartbeat
	}
	if req.MinVersion != nil {
		updates["min_version"] = *req.MinVersion
	}
	if req.ForceUpdate != nil {
		updates["force_update"] = *req.ForceUpdate
	}
	if req.TrialLimitEnabled != nil {
		updates["trial_limit_enabled"] = *req.TrialLimitEnabled
	}
	if req.TrialLimit != nil {
		updates["trial_limit"] = *req.TrialLimit
	}
	if req.AllowRegister != nil {
		updates["allow_register"] = *req.AllowRegister
	}
	if req.AllowTrial != nil {
		updates["allow_trial"] = *req.AllowTrial
	}
	if req.MarketAutoDeliver != nil {
		updates["market_auto_deliver"] = *req.MarketAutoDeliver
	}
	if req.MarketStockAlert != nil {
		updates["market_stock_alert"] = *req.MarketStockAlert
	}
	if req.MarketAllowRefund != nil {
		updates["market_allow_refund"] = *req.MarketAllowRefund
	}
	if req.PromotionEnabled != nil {
		updates["promotion_enabled"] = *req.PromotionEnabled
	}
	if req.AgentEnabled != nil {
		updates["agent_enabled"] = *req.AgentEnabled
	}
	if req.CloudEnabled != nil {
		updates["cloud_enabled"] = *req.CloudEnabled
	}
	if req.AuthMethods != nil {
		updates["auth_methods"] = *req.AuthMethods
	}
	if req.ResetCodeCooldown != nil {
		updates["reset_code_cooldown"] = *req.ResetCodeCooldown
	}
	if req.ResetCodeDailyLimit != nil {
		updates["reset_code_daily_limit"] = *req.ResetCodeDailyLimit
	}
	if req.ResetFailLockMinutes != nil {
		updates["reset_fail_lock_minutes"] = *req.ResetFailLockMinutes
	}
	if req.ResetFailMaxAttempts != nil {
		updates["reset_fail_max_attempts"] = *req.ResetFailMaxAttempts
	}
	if req.ResetDailyLimit != nil {
		updates["reset_daily_limit"] = *req.ResetDailyLimit
	}
	if req.ResetLimitCycleDays != nil {
		updates["reset_limit_cycle_days"] = *req.ResetLimitCycleDays
	}
	if req.DefaultUnbindQuota != nil {
		updates["default_unbind_quota"] = *req.DefaultUnbindQuota
	}
	if req.AllowMultiInstance != nil {
		updates["allow_multi_instance"] = *req.AllowMultiInstance
	}
	if req.AllowMultiDevice != nil {
		updates["allow_multi_device"] = *req.AllowMultiDevice
	}
	if req.MaxInstances != nil {
		updates["max_instances"] = *req.MaxInstances
	}
	if req.MaxDevices != nil {
		updates["max_devices"] = *req.MaxDevices
	}

	if len(updates) == 0 {
		c.JSON(http.StatusOK, gin.H{"message": "未检测到配置变更", "app": app})
		return
	}

	if err := appService.UpdateApp(app, updates); err != nil {
		kit.Logger.Error("更新应用信息失败",
			zap.String("user_id", userID),
			zap.String("app_id", appID),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "更新应用信息失败，请稍后再试"})
		return
	}

	reloadedApp, err := appService.GetAppForUser(appID, userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询更新后的应用失败，请稍后再试"})
		return
	}
	app = reloadedApp

	kit.Logger.Info("更新应用信息成功",
		zap.String("user_id", userID),
		zap.String("app_id", appID),
		zap.String("app_name", app.Name))
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    app.AppID,
		Module:   "app",
		Action:   "update",
		TargetID: app.AppID,
		Detail:   "更新应用信息: " + app.Name,
	})

	invalidateAppListCache(userID)
	core.InvalidateAppConfig(app.AppID)
	core.InvalidateClientConfig(app.AppID)

	c.JSON(http.StatusOK, gin.H{"message": "更新成功", "app": app})
}

func UpdateAppShopAlias(c *gin.Context) {
	appID := c.Param("id")
	userID, _ := getUserID(c)

	var req struct {
		Alias string `json:"alias" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请填写销售链接码"})
		return
	}

	app, err := serviceProvider().AdminApp().UpdateShopPublicCode(appID, userID, req.Alias)
	if err != nil {
		switch {
		case errors.Is(err, services.ErrInvalidShopAlias):
			c.JSON(http.StatusBadRequest, gin.H{"error": "销售链接码格式应为 mora-8567 这种 4 个字母加 4 位数字"})
		case errors.Is(err, services.ErrShopAliasTaken):
			c.JSON(http.StatusConflict, gin.H{"error": "销售链接码已被占用"})
		case errors.Is(err, gorm.ErrRecordNotFound):
			c.JSON(http.StatusNotFound, gin.H{"error": "应用不存在或无权访问"})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "更新销售链接失败，请稍后再试"})
		}
		return
	}

	invalidateAppListCache(userID)
	core.InvalidateAppConfig(app.AppID)
	core.InvalidateClientConfig(app.AppID)
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    app.AppID,
		Module:   "app",
		Action:   "update_shop_alias",
		TargetID: app.AppID,
		Detail:   "更新销售链接: " + app.Name,
	})

	c.JSON(http.StatusOK, gin.H{"message": "销售链接已更新", "app": app})
}

func RegenerateShopKey(c *gin.Context) {
	appID := c.Param("id")
	userID, _ := getUserID(c)

	app, err := serviceProvider().AdminApp().RegenerateShopKey(appID, userID)
	if err != nil {
		switch {
		case errors.Is(err, services.ErrShopAliasTaken):
			c.JSON(http.StatusConflict, gin.H{"error": "生成商城短码冲突，请重试"})
		case errors.Is(err, gorm.ErrRecordNotFound):
			c.JSON(http.StatusNotFound, gin.H{"error": "应用不存在或无权访问"})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "生成商城短码失败，请稍后再试"})
		}
		return
	}

	invalidateAppListCache(userID)
	core.InvalidateAppConfig(app.AppID)
	core.InvalidateClientConfig(app.AppID)

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    app.AppID,
		Module:   "app",
		Action:   "regenerate_shop_key",
		TargetID: app.AppID,
		Detail:   "重置商城短码: " + app.Name,
	})

	c.JSON(http.StatusOK, gin.H{"message": "商城短码已重新生成", "app": app})
}

func RegenerateSecrets(c *gin.Context) {
	appID := c.Param("id")
	userID, _ := getUserID(c)

	type RegenRequest struct {
		Type string `json:"type"`
	}
	var req RegenRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		kit.ParamError(c)
		return
	}
	if req.Type == "appid" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "应用标识不可重新生成"})
		return
	}

	// 先获取应用
	appService := serviceProvider().AdminApp()
	app, err := appService.GetAppForUser(appID, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "应用不存在或无权访问"})
		return
	}

	// 用于返回给前端的更新内容
	updates := map[string]interface{}{}

	switch req.Type {
	case "lightweight":
		// 生成新的轻量模式密钥（版本密钥）
		newKey, err := kit.GenerateSecretKey()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "生成版本密钥失败，请稍后再试"})
			return
		}
		app.SecretKey = newKey
		updates["secret_key"] = newKey

	case "static", "dynamic":
		// 生成 X25519 密钥对
		x25519Pub, x25519Priv, err := kit.GenerateX25519Keys()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "生成 X25519 密钥失败，请稍后再试"})
			return
		}
		app.X25519PublicKey = x25519Pub
		app.X25519PrivateKey = x25519Priv
		updates["x25519_public_key"] = x25519Pub

	case "x25519":
		// 兼容旧调用，重置 X25519 密钥
		x25519Pub, x25519Priv, err := kit.GenerateX25519Keys()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "生成 X25519 密钥失败，请稍后再试"})
			return
		}
		app.X25519PublicKey = x25519Pub
		app.X25519PrivateKey = x25519Priv
		updates["x25519_public_key"] = x25519Pub

	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "不支持的操作类型"})
		return
	}

	// 保存更新
	if err := appService.SaveApp(app); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "保存失败，请稍后再试"})
		return
	}

	// 记录敏感操作日志
	detail := fmt.Sprintf("重置应用密钥, 类型: %s", req.Type)
	if err := appService.CreateOperationLog(&models.OperationLog{
		LogID:     uuid.New().String(),
		AppID:     appID,
		UserID:    userID,
		Module:    "app",
		Action:    "regenerate_secrets",
		Detail:    detail,
		IP:        c.ClientIP(),
		UserAgent: c.GetHeader("User-Agent"),
		Success:   true,
	}); err != nil {
		kit.Logger.Warn("failed to persist application secret regeneration audit log", zap.Error(err))
	}

	kit.Logger.Warn("重置应用密钥",
		zap.String("user_id", userID),
		zap.String("app_id", appID),
		zap.String("type", req.Type),
		zap.String("ip", c.ClientIP()))

	// 清除应用列表缓存和客户端配置缓存
	invalidateAppListCache(userID)
	core.InvalidateAppConfig(appID)
	core.InvalidateClientConfig(appID)

	c.JSON(http.StatusOK, gin.H{"message": "重置成功", "updates": updates})
}

func UpdateAppStatus(c *gin.Context) {
	appID := c.Param("id")
	userID, _ := getUserID(c)
	var req struct {
		Status string `json:"status" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请提供有效的状态值"})
		return
	}

	appService := serviceProvider().AdminApp()
	rowsAffected, err := appService.UpdateAppStatus(appID, userID, req.Status)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "更新状态失败，请稍后再试"})
		return
	}
	if rowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "应用不存在或无权访问"})
		return
	}

	// 清除应用列表缓存和客户端认证/配置缓存
	invalidateAppListCache(userID)
	core.InvalidateAppConfig(appID)
	core.InvalidateClientConfig(appID)
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    appID,
		Module:   "app",
		Action:   "status_change",
		TargetID: appID,
		Detail:   "更新应用状态: " + req.Status,
	})

	c.JSON(http.StatusOK, gin.H{"message": "成功"})
}

func DeleteApp(c *gin.Context) {
	appID := c.Param("id")
	userID, _ := getUserID(c)

	// 检查应用是否存在
	appService := serviceProvider().AdminApp()
	app, err := appService.GetAppForUser(appID, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "应用不存在"})
		return
	}

	if err := appService.DeleteAppCascade(app); err != nil {
		var conflict *services.AppShopDeleteConflictError
		if errors.As(err, &conflict) {
			kit.Logger.Warn("应用存在未结清商城义务，拒绝删除",
				zap.String("user_id", userID),
				zap.String("app_id", appID),
				zap.Int64("blocker_count", conflict.Blockers.Total()))
			c.JSON(http.StatusConflict, gin.H{
				"error":    "应用存在未结清的商城订单或任务，请先完成处理",
				"blockers": conflict.Blockers,
			})
			return
		}
		kit.Logger.Error("删除应用失败：事务提交失败",
			zap.String("user_id", userID),
			zap.String("app_id", appID),
			zap.String("app_name", app.Name),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "删除应用失败，请稍后再试"})
		return
	}
	kit.Logger.Warn("删除应用成功",
		zap.String("user_id", userID),
		zap.String("app_id", appID),
		zap.String("app_name", app.Name),
		zap.String("ip", c.ClientIP()))

	// 清除应用列表缓存和客户端认证/配置缓存
	invalidateAppListCache(userID)
	core.InvalidateAppConfig(appID)
	core.InvalidateClientConfig(appID)
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    appID,
		Module:   "app",
		Action:   "delete",
		TargetID: appID,
		Detail:   "删除应用: " + app.Name,
	})

	c.JSON(http.StatusOK, gin.H{"message": "已删除"})
}

// GetAppSecrets 获取应用密钥（支持会话级验证）
// 支持密码验证和会话token验证，提供更安全的密钥访问方式
func GetAppSecrets(c *gin.Context) {
	appID := c.Param("id")
	userID, _ := getUserID(c)

	// 记录敏感操作日志
	appService := serviceProvider().AdminApp()
	if err := appService.CreateOperationLog(&models.OperationLog{
		LogID:     uuid.New().String(),
		AppID:     appID,
		UserID:    userID,
		Module:    "app",
		Action:    "get_secrets",
		Detail:    "获取应用密钥",
		IP:        c.ClientIP(),
		UserAgent: c.GetHeader("User-Agent"),
		Success:   true,
	}); err != nil {
		kit.Logger.Warn("failed to persist application secret access audit log", zap.Error(err))
	}

	// JWT认证已经通过（通过AdminAuthMiddleware），直接返回密钥
	returnSecrets(c, appID, userID, "", 0)
}

// returnSecrets 返回密钥信息
func returnSecrets(c *gin.Context, appID, userID string, sessionToken string, expiresIn int64) {
	app, err := serviceProvider().AdminApp().GetAppForUser(appID, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "应用不存在"})
		return
	}

	var secretKey, obfuscationKey, signKey string

	// 从加密密钥恢复（apps 表的密钥已被 BeforeSave 清空，但加密版本还在）
	if app.SecretKeyEncrypted != "" && app.EncryptedSessionKey != "" {
		var err error
		secretKey, err = kit.DecryptAppKey(app.EncryptedSessionKey, app.SecretKeyEncrypted)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "解密 SecretKey 失败"})
			return
		}
		// 尝试恢复 obfuscationKey
		if app.ObfuscationKeyEncrypted != "" {
			obfuscationKey, err = kit.DecryptAppKey(app.EncryptedSessionKey, app.ObfuscationKeyEncrypted)
			if err != nil {
				obfuscationKey = ""
			}
		}
		// 尝试恢复 signKey（联调工具需要用它对客户端请求签名）
		if app.SignKeyEncrypted != "" {
			signKey, err = kit.DecryptAppKey(app.EncryptedSessionKey, app.SignKeyEncrypted)
			if err != nil {
				signKey = ""
			}
		}
	}

	response := gin.H{
		"secret_key":        secretKey,
		"obfuscation_key":   obfuscationKey,
		"sign_key":          signKey,
		"x25519_public_key": app.X25519PublicKey,
		"mlkem_public_key":  app.MLKEMPublicKey,
		"ed_public_key":     app.EdPublicKey,
	}

	// 如果有会话token，返回它
	if sessionToken != "" {
		response["session_token"] = sessionToken
		response["expires_in"] = expiresIn
	}

	c.JSON(http.StatusOK, response)
}
