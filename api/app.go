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
	"go.uber.org/zap"
	"gorm.io/gorm"
)

type CreateAppRequest struct {
	Name        string `json:"name" binding:"required"`
	Description string `json:"description"`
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

	// 业务规则
	LoginMode   string `json:"login_mode"`
	BillingMode string `json:"billing_mode"`

	// 营销与扩展
	MarketEnabled     bool `json:"market_enabled"`
	MarketAllowRefund bool `json:"market_allow_refund"`
	PromotionEnabled  bool `json:"promotion_enabled"`
	AgentEnabled      bool `json:"agent_enabled"`
	CloudEnabled      bool `json:"cloud_enabled"`

	// EnterpriseEnabled says whether organizations can be opened on the line.
	EnterpriseEnabled bool `json:"enterprise_enabled"`
	// RiskLevel is stored for the admin config page only.
	RiskLevel string `json:"risk_level"`

	// Version is the newest active client version; only the application list fills it.
	Version string `json:"version"`
	Status  string `json:"status"`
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

		LoginMode:   app.LoginMode,
		BillingMode: app.BillingMode,

		MarketEnabled:     app.MarketEnabled,
		MarketAllowRefund: app.MarketAllowRefund,
		PromotionEnabled:  app.PromotionEnabled,
		AgentEnabled:      app.AgentEnabled,
		CloudEnabled:      app.CloudEnabled,

		EnterpriseEnabled: app.EnterpriseEnabled,
		RiskLevel:         app.RiskLevel,

		Version: app.LatestVersion,
		Status:  app.Status,
	}
}

type UpdateAppInfoRequest struct {
	Name          *string `json:"name"`
	Description   *string `json:"description"`
	Icon          *string `json:"icon"`
	LoginMode     *string `json:"login_mode"`
	BillingMode   *string `json:"billing_mode"`
	MarketEnabled *bool   `json:"market_enabled"`
	// 商城扩展
	MarketAllowRefund *bool `json:"market_allow_refund"`
	PromotionEnabled  *bool `json:"promotion_enabled"`
	// 代理商和云功能
	AgentEnabled *bool `json:"agent_enabled"`
	CloudEnabled *bool `json:"cloud_enabled"`
	// Enterprise (floating-seat) authorization switch; it cannot be turned off while the line has
	// organizations that are not disabled.
	EnterpriseEnabled *bool `json:"enterprise_enabled"`
	// Risk control strictness: relaxed, standard or strict; stored only.
	RiskLevel *string `json:"risk_level"`
}

const (
	appUnauthorizedAccessMessage = "无权访问此应用"
	appQueryFailedMessage        = "查询应用失败，请稍后再试"
	appNotFoundOrUnauthorized    = "应用不存在或无权访问"
)

const (
	appLoginModeAccount         = "account"
	appLoginModeCard            = "card"
	appLoginModeUnknownMessage  = "授权方式只能是账密、卡密或硬件"
	appLoginModeDuplicateMsg    = "授权方式不能重复"
	appLoginModeEmptyMessage    = "至少选择一种授权方式"
	appGraceWindowSecondsColumn = "grace_window_seconds"
)

const (
	appRiskLevelRelaxed        = "relaxed"
	appRiskLevelStandard       = "standard"
	appRiskLevelStrict         = "strict"
	appRiskLevelInvalidMessage = "风控档位只能是宽松、标准或严格"
)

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

	app := models.App{
		Name:        req.Name,
		Description: req.Description,
		AppID:       kit.GenerateAppID(),
		UserID:      userID,
		// 从配置文件读取默认值
		Status:      config.GetAppDefaultStatus(),
		LoginMode:   config.GetAppDefaultLoginMode(),
		BillingMode: config.GetAppDefaultBillingMode(),
		// 默认启用扩展功能（从配置文件读取）
		MarketEnabled:     config.GetAppDefaultMarketEnabled(),
		PromotionEnabled:  config.GetAppDefaultPromotionEnabled(),
		AgentEnabled:      config.GetAppDefaultAgentEnabled(),
		CloudEnabled:      config.GetAppDefaultCloudEnabled(),
		MarketAllowRefund: config.GetAppDefaultMarketAllowRefund(),
		// Sign-up stays closed until the owner opens it on the sign-up card.
		OAuthSignup: models.OAuthSignupBindOnly,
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

	kit.Logger.Info("创建应用成功",
		zap.String("user_id", userID),
		zap.String("app_id", app.AppID),
		zap.String("app_name", app.Name))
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

	stats, err := appService.GetAppStats(appIDs, time.Now())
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
	// Turning enterprise authorization off would cut whole rooms of machines at once, so it waits
	// until every organization of the line is disabled.
	if req.EnterpriseEnabled != nil && !*req.EnterpriseEnabled && app.EnterpriseEnabled {
		active, countErr := serviceProvider().Organization().WithContext(c.Request.Context()).ActiveOrganizationCount(app.AppID)
		if countErr != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "读取企业失败，请稍后再试"})
			return
		}
		if active > 0 {
			c.JSON(http.StatusConflict, gin.H{"error": "这条线还有启用中的企业，先停用全部企业再关闭企业授权"})
			return
		}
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

	c.JSON(http.StatusOK, gin.H{"message": "更新成功", "app": app})
}

func buildAppInfoUpdates(req UpdateAppInfoRequest, app *models.App) (map[string]interface{}, string, error) {
	if req.Name != nil && *req.Name == "" {
		return nil, "应用名称不能为空", nil
	}
	if req.RiskLevel != nil && !isValidAppRiskLevel(*req.RiskLevel) {
		return nil, appRiskLevelInvalidMessage, nil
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

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    app.AppID,
		Module:   "app",
		Action:   "regenerate_shop_key",
		TargetID: app.AppID,
		Detail:   "重置商城短码: " + app.Name,
	})

	c.JSON(http.StatusOK, gin.H{"message": "商城短码已重新生成", "app": app})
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
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    appID,
		Module:   "app",
		Action:   "delete",
		TargetID: appID,
		Detail:   "删除应用: " + app.Name,
	})

	c.JSON(http.StatusOK, gin.H{"message": "已删除"})
}
