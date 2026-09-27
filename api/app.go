/******************************************************************************
 *  File: api/app.go
 *  Description: HTTP API handlers for application, providing CreateAppRequest and related types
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

package api

import (
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"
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

	// EnterpriseEnabled is stored for the admin config page only.
	EnterpriseEnabled bool `json:"enterprise_enabled"`
	// RiskLevel is stored for the admin config page only.
	RiskLevel string `json:"risk_level"`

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

		EnterpriseEnabled: app.EnterpriseEnabled,
		RiskLevel:         app.RiskLevel,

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
	// Enterprise (floating-seat) authorization switch; stored only.
	EnterpriseEnabled *bool `json:"enterprise_enabled"`
	// Risk control strictness: relaxed, standard or strict; stored only.
	RiskLevel *string `json:"risk_level"`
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

const (
	appUnauthorizedAccessMessage = "无权访问此应用"
	appKeyGenerationErrorMessage = "生成应用密钥失败，请稍后再试"
	appQueryFailedMessage        = "查询应用失败，请稍后再试"
	appNotFoundOrUnauthorized    = "应用不存在或无权访问"
)

const (
	appLoginModeAccount         = "account"
	appLoginModeCard            = "card"
	appLoginModeUnknownMessage  = "授权方式只能是账密、卡密或硬件"
	appLoginModeDuplicateMsg    = "授权方式不能重复"
	appLoginModeEmptyMessage    = "至少选择一种授权方式"
	appLoginModeTransitionMsg   = "过渡期内至少保留账密或卡密其中一种"
	appGraceWindowSecondsColumn = "grace_window_seconds"
)

const (
	appRiskLevelRelaxed        = "relaxed"
	appRiskLevelStandard       = "standard"
	appRiskLevelStrict         = "strict"
	appRiskLevelInvalidMessage = "风控档位只能是宽松、标准或严格"
)

type appKeyMaterial struct {
	mlkemPublic    string
	mlkemPrivate   string
	edPublic       string
	edPrivate      string
	x25519Public   string
	x25519Private  string
	secretKey      string
	obfuscationKey string
	signKey        string
}

func generateAppKeyMaterial() (appKeyMaterial, error) {
	mlkemPublic, mlkemPrivate, err := kit.GenerateMLKEM768Keys()
	if err != nil {
		return appKeyMaterial{}, err
	}
	edPublic, edPrivate, err := kit.GenerateEd25519Keys()
	if err != nil {
		return appKeyMaterial{}, err
	}
	x25519Public, x25519Private, err := kit.GenerateX25519Keys()
	if err != nil {
		return appKeyMaterial{}, err
	}
	secretKey, err := kit.GenerateSecretKey()
	if err != nil {
		return appKeyMaterial{}, err
	}
	obfuscationKey, err := kit.GenerateSecretKey()
	if err != nil {
		return appKeyMaterial{}, err
	}
	signKey, err := kit.GenerateSecretKey()
	if err != nil {
		return appKeyMaterial{}, err
	}
	return appKeyMaterial{
		mlkemPublic:    mlkemPublic,
		mlkemPrivate:   mlkemPrivate,
		edPublic:       edPublic,
		edPrivate:      edPrivate,
		x25519Public:   x25519Public,
		x25519Private:  x25519Private,
		secretKey:      secretKey,
		obfuscationKey: obfuscationKey,
		signKey:        signKey,
	}, nil
}

func CreateApp(c *gin.Context) {
	var req CreateAppRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请检查输入的参数是否正确"})
		return
	}
	encryptionMode := req.EncryptionMode
	if encryptionMode == "" {
		encryptionMode = config.GetAppDefaultEncryptionMode()
	}
	if !models.IsSupportedEncryptionMode(encryptionMode) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "不支持的加密模式"})
		return
	}

	userID, err := getUserID(c)
	if err != nil || userID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "未登录，请先登录"})
		return
	}

	keyMaterial, err := generateAppKeyMaterial()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": appKeyGenerationErrorMessage})
		return
	}

	app := models.App{
		Name:             req.Name,
		Description:      req.Description,
		AppID:            kit.GenerateAppID(),
		SecretKey:        keyMaterial.secretKey,      // 向后兼容
		ObfuscationKey:   keyMaterial.obfuscationKey, // 向后兼容
		SignKey:          keyMaterial.signKey,
		MLKEMPublicKey:   keyMaterial.mlkemPublic,   // 超前模式 - MLKEM 公钥
		MLKEMPrivateKey:  keyMaterial.mlkemPrivate,  // 超前模式 - MLKEM 私钥
		EdPublicKey:      keyMaterial.edPublic,      // 所有模式 - Ed25519 公钥
		EdPrivateKey:     keyMaterial.edPrivate,     // 所有模式 - Ed25519 私钥
		X25519PublicKey:  keyMaterial.x25519Public,  // 高效/混淆模式 - X25519 公钥
		X25519PrivateKey: keyMaterial.x25519Private, // 高效/混淆模式 - X25519 私钥
		UserID:           userID,
		// 从配置文件读取默认值
		EncryptionMode: encryptionMode,
		Status:         config.GetAppDefaultStatus(),
		Version:        config.GetAppDefaultVersion(),
		LoginMode:      config.GetAppDefaultLoginMode(),
		BillingMode:    config.GetAppDefaultBillingMode(),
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
		c.JSON(http.StatusInternalServerError, gin.H{"error": appQueryFailedMessage})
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
		c.JSON(http.StatusInternalServerError, gin.H{"error": appQueryFailedMessage})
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
			c.JSON(http.StatusNotFound, gin.H{"error": appNotFoundOrUnauthorized})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": appQueryFailedMessage})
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
		c.JSON(http.StatusNotFound, gin.H{"error": appNotFoundOrUnauthorized})
		return
	}

	updates, validationMessage, err := buildAppInfoUpdates(req, app)
	if validationMessage != "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": validationMessage})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "生成 X25519 密钥失败，请稍后再试"})
		return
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

func buildAppInfoUpdates(req UpdateAppInfoRequest, app *models.App) (map[string]interface{}, string, error) {
	if req.Name != nil && *req.Name == "" {
		return nil, "应用名称不能为空", nil
	}
	if req.HeartbeatInterval != nil && *req.HeartbeatInterval <= 0 {
		return nil, "心跳间隔必须大于 0", nil
	}
	if req.RiskLevel != nil && !isValidAppRiskLevel(*req.RiskLevel) {
		return nil, appRiskLevelInvalidMessage, nil
	}
	if req.EncryptionMode != nil && !models.IsSupportedEncryptionMode(*req.EncryptionMode) {
		return nil, "不支持的加密模式", nil
	}
	updates := make(map[string]interface{})
	value := reflect.ValueOf(req)
	typeOfRequest := value.Type()
	for index := 0; index < value.NumField(); index++ {
		field := value.Field(index)
		if field.Kind() != reflect.Pointer || field.IsNil() {
			continue
		}
		key := typeOfRequest.Field(index).Tag.Get("json")
		if key != "" {
			updates[key] = field.Elem().Interface()
		}
	}
	if req.LoginMode != nil {
		loginMode, message := normalizeAppLoginMode(*req.LoginMode)
		if message != "" {
			return nil, message, nil
		}
		updates["login_mode"] = loginMode
		// Turning off hardware-key login also clears the offline grace window,
		// which PATCH /lines only accepts for hardkey lines. Turning it on gives an
		// unset window the default, so the line does not start at zero grace.
		hadHardkey := loginModeIncludes(app.LoginMode, lineHardkeyLoginMode)
		hasHardkey := loginModeIncludes(loginMode, lineHardkeyLoginMode)
		switch {
		case !hasHardkey && app.GraceWindowSeconds > 0:
			updates[appGraceWindowSecondsColumn] = 0
		case hasHardkey && !hadHardkey && app.GraceWindowSeconds == 0:
			updates[appGraceWindowSecondsColumn] = lineGraceWindowDefaultSeconds
		}
	}
	if req.EncryptionMode != nil && (*req.EncryptionMode == "static" || *req.EncryptionMode == "dynamic") && app.X25519PrivateKey == "" {
		x25519Pub, x25519Priv, err := kit.GenerateX25519Keys()
		if err != nil {
			return nil, "", err
		}
		updates["x25519_public_key"] = x25519Pub
		updates["x25519_private_key"] = x25519Priv
		core.InvalidateClientConfig(app.AppID)
	}
	return updates, "", nil
}

// isValidAppRiskLevel reports whether level is an exact, case-sensitive
// risk control level name.
func isValidAppRiskLevel(level string) bool {
	switch level {
	case appRiskLevelRelaxed, appRiskLevelStandard, appRiskLevelStrict:
		return true
	default:
		return false
	}
}

// normalizeAppLoginMode validates a comma-separated login_mode value and
// returns the trimmed tokens joined in their given order. Blank segments are
// ignored. A non-empty message means the value is rejected.
func normalizeAppLoginMode(raw string) (string, string) {
	tokens := make([]string, 0, 3)
	seen := make(map[string]struct{}, 3)
	for _, item := range strings.Split(raw, ",") {
		token := strings.TrimSpace(item)
		if token == "" {
			continue
		}
		switch token {
		case appLoginModeAccount, appLoginModeCard, lineHardkeyLoginMode:
		default:
			return "", appLoginModeUnknownMessage
		}
		if _, exists := seen[token]; exists {
			return "", appLoginModeDuplicateMsg
		}
		seen[token] = struct{}{}
		tokens = append(tokens, token)
	}
	if len(tokens) == 0 {
		return "", appLoginModeEmptyMessage
	}
	// Hardware-key login is not in the client protocol yet, so a line must
	// keep account or card login during the transition.
	_, hasAccount := seen[appLoginModeAccount]
	_, hasCard := seen[appLoginModeCard]
	if !hasAccount && !hasCard {
		return "", appLoginModeTransitionMsg
	}
	return strings.Join(tokens, ","), ""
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
			c.JSON(http.StatusNotFound, gin.H{"error": appNotFoundOrUnauthorized})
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
			c.JSON(http.StatusNotFound, gin.H{"error": appNotFoundOrUnauthorized})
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

	result, err := serviceProvider().AdminApp().ResetAppSecret(services.ResetAppSecretRequest{
		AppID:     appID,
		UserID:    userID,
		Type:      req.Type,
		IP:        c.ClientIP(),
		UserAgent: c.GetHeader("User-Agent"),
	})
	if err != nil {
		switch {
		case errors.Is(err, services.ErrInvalidAppSecretType):
			c.JSON(http.StatusBadRequest, gin.H{"error": "不支持的操作类型"})
		case errors.Is(err, gorm.ErrRecordNotFound):
			c.JSON(http.StatusNotFound, gin.H{"error": appNotFoundOrUnauthorized})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "保存失败，请稍后再试"})
		}
		return
	}

	updates := map[string]interface{}{}
	if result.SecretKey != "" {
		updates["secret_key"] = result.SecretKey
	}
	if result.X25519PublicKey != "" {
		updates["x25519_public_key"] = result.X25519PublicKey
	}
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
		c.JSON(http.StatusNotFound, gin.H{"error": appNotFoundOrUnauthorized})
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

	secretKey, obfuscationKey, signKey, err := decryptAppSecrets(app)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "解密 SecretKey 失败"})
		return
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

func decryptAppSecrets(app *models.App) (string, string, string, error) {
	if app.SecretKeyEncrypted == "" || app.EncryptedSessionKey == "" {
		return "", "", "", nil
	}
	secretKey, err := kit.DecryptAppKey(app.EncryptedSessionKey, app.SecretKeyEncrypted)
	if err != nil {
		return "", "", "", err
	}
	obfuscationKey := decryptOptionalAppSecret(app.EncryptedSessionKey, app.ObfuscationKeyEncrypted)
	signKey := decryptOptionalAppSecret(app.EncryptedSessionKey, app.SignKeyEncrypted)
	return secretKey, obfuscationKey, signKey, nil
}

func decryptOptionalAppSecret(sessionKey, encrypted string) string {
	if encrypted == "" {
		return ""
	}
	value, err := kit.DecryptAppKey(sessionKey, encrypted)
	if err != nil {
		return ""
	}
	return value
}
