/******************************************************************************
 *  File: api/agent.go
 *  Description: HTTP API handlers for agent, providing AgentListResponse and related types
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
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"
)

const (
	agentInvalidStatusMessage = "无效的状态值"
	agentNotFoundMessage      = "代理商不存在"
	agentLoginExistsMessage   = "登录账号已存在，请更换后重试"
	agentUpdateFailedMessage  = "更新代理商失败"
	agentGrantInvalidMessage  = "委托权限无效"
)

// logAgentOperation 记录代理商操作日志
func logAgentOperation(c *gin.Context, userID, agentID, action, detail string, success bool, errMsg string) {
	log := models.OperationLog{
		LogID:     uuid.New().String(),
		AppID:     "",
		UserID:    userID,
		Module:    "agent",
		Action:    action,
		TargetID:  agentID,
		Detail:    detail,
		IP:        c.ClientIP(),
		UserAgent: c.GetHeader("User-Agent"),
		Success:   success,
		Error:     errMsg,
	}
	if err := serviceProvider().AdminAgent().CreateOperationLog(&log); err != nil {
		kit.Logger.Error("记录代理商操作日志失败", zap.Error(err))
	}
}

// AgentListResponse 代理商列表响应
type AgentListResponse struct {
	Total int64          `json:"total"`
	Items []models.Agent `json:"items"`
}

// GetAgents 获取代理商列表
func GetAgents(c *gin.Context) {
	status := c.Query("status")
	level := c.Query("level")
	keyword := c.Query("keyword")
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))

	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	userID, _ := getUserID(c)

	// 关键字搜索（清理关键字，防止 SQL 注入和性能问题）
	if keyword != "" {
		keyword = kit.SanitizeSearchKeyword(keyword)
	}

	agents, total, err := serviceProvider().AdminAgent().ListAgents(c.Request.Context(), services.AdminAgentListParams{
		UserID:   userID,
		Status:   status,
		Level:    level,
		Keyword:  keyword,
		Page:     page,
		PageSize: pageSize,
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询代理商失败"})
		return
	}

	c.JSON(http.StatusOK, AgentListResponse{
		Total: total,
		Items: agents,
	})
}

// GetAgentStats 获取代理商统计
func GetAgentStats(c *gin.Context) {
	userID, _ := getUserID(c)

	stats, err := serviceProvider().AdminAgent().GetStats(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询代理商统计失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"total":       stats.Total,
		"active":      stats.Active,
		"inactive":    stats.Inactive,
		"pending":     stats.Pending,
		"total_sales": stats.TotalSales,
	})
}

// GetAgent 获取单个代理商
func GetAgent(c *gin.Context) {
	id := c.Param("id")
	userID, _ := getUserID(c)

	agent, err := serviceProvider().AdminAgent().GetAgentForUser(id, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": agentNotFoundMessage})
		return
	}

	c.JSON(http.StatusOK, agent)
}

// CreateAgentRequest 创建代理商请求
type CreateAgentRequest struct {
	Name           string   `json:"name" binding:"required"`
	Contact        string   `json:"contact"`
	Phone          string   `json:"phone"`
	Email          string   `json:"email"`
	Level          string   `json:"level"`
	Status         string   `json:"status"`
	Discount       float64  `json:"discount"`
	CommissionRate float64  `json:"commission_rate"`
	AuthorizedApps []string `json:"authorized_apps"`
	GrantedCfg     []string `json:"granted_cfg"`
	Username       string   `json:"username"`
	Password       string   `json:"password"`
	Remark         string   `json:"remark"`
}

// normalizeAgentGrantedCfg 校验委托权限：只接受已知能力格，去重后按固定顺序保存；nil 视为全部关闭
func normalizeAgentGrantedCfg(values []string) (models.StringArray, bool) {
	requested := make(map[string]bool, len(values))
	for _, value := range values {
		name := strings.TrimSpace(value)
		if !models.IsAgentGrant(name) {
			return nil, false
		}
		requested[name] = true
	}
	granted := models.StringArray{}
	for _, grant := range models.AgentGrants {
		if requested[grant] {
			granted = append(granted, grant)
		}
	}
	return granted, true
}

func isValidAgentLevel(level string) bool {
	return level == models.AgentLevelGold || level == models.AgentLevelSilver || level == models.AgentLevelBronze
}

func isValidAgentStatus(status string) bool {
	return status == models.AgentStatusActive || status == models.AgentStatusInactive || status == models.AgentStatusPending
}

func hasConflictingLoginUsername(username string, excludeAgentID string) (bool, error) {
	return serviceProvider().AdminAgent().HasConflictingLoginUsername(username, excludeAgentID)
}

func isDuplicatedUsernameError(err error) bool {
	if err == nil {
		return false
	}
	if err == gorm.ErrDuplicatedKey {
		return true
	}
	errText := strings.ToLower(err.Error())
	return strings.Contains(errText, "unique constraint failed") || strings.Contains(errText, "duplicate")
}

func clearAgentStatsCache(userID string) {
	if err := core.CacheDelete(fmt.Sprintf("agent_stats:%s", userID)); err != nil {
		kit.Logger.Warn("清除代理商统计缓存失败", zap.Error(err))
	}
}

type normalizedCreateAgentInput struct {
	username     string
	password     string
	level        string
	status       string
	discountRate float64
}

func normalizeCreateAgentInput(req CreateAgentRequest) (normalizedCreateAgentInput, string) {
	input := normalizedCreateAgentInput{
		username:     strings.TrimSpace(req.Username),
		password:     strings.TrimSpace(req.Password),
		level:        req.Level,
		status:       req.Status,
		discountRate: req.Discount,
	}
	if input.username == "" {
		return input, "请输入代理登录账号"
	}
	if input.password == "" {
		return input, "请输入代理登录密码"
	}
	if err := kit.ValidateAccountPassword(input.password); err != nil {
		return input, err.Error()
	}
	if input.level == "" {
		input.level = models.AgentLevelBronze
	}
	if !isValidAgentLevel(input.level) {
		return input, "无效的等级值"
	}
	if input.status == "" {
		input.status = models.AgentStatusPending
	}
	if !isValidAgentStatus(input.status) {
		return input, agentInvalidStatusMessage
	}
	if input.discountRate == 0 {
		input.discountRate = 100
	}
	if input.discountRate < 0 || input.discountRate > 100 {
		return input, "折扣率必须在0-100之间"
	}
	if req.CommissionRate < 0 || req.CommissionRate > 100 {
		return input, "佣金率必须在0-100之间"
	}
	return input, ""
}

// CreateAgent 创建代理商
func CreateAgent(c *gin.Context) {
	var req CreateAgentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误: " + err.Error()})
		return
	}

	userID, _ := getUserID(c)
	normalized, validationMessage := normalizeCreateAgentInput(req)
	if validationMessage != "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": validationMessage})
		return
	}
	username, password := normalized.username, normalized.password
	grantedCfg, validGrants := normalizeAgentGrantedCfg(req.GrantedCfg)
	if !validGrants {
		c.JSON(http.StatusBadRequest, gin.H{"error": agentGrantInvalidMessage})
		return
	}

	conflicted, err := hasConflictingLoginUsername(username, "")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "校验代理登录账号失败"})
		return
	}
	if conflicted {
		c.JSON(http.StatusBadRequest, gin.H{"error": agentLoginExistsMessage})
		return
	}

	agent := models.Agent{
		UserID:         userID,
		Name:           req.Name,
		Contact:        req.Contact,
		Phone:          req.Phone,
		Email:          req.Email,
		Level:          normalized.level,
		Status:         normalized.status,
		DiscountRate:   normalized.discountRate,
		CommissionRate: req.CommissionRate,
		AuthorizedApps: req.AuthorizedApps,
		GrantedCfg:     grantedCfg,
		Username:       username,
		Remark:         req.Remark,
	}

	hashedPassword, err := kit.HashPassword(password)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "密码处理失败"})
		return
	}
	agent.PasswordHash = string(hashedPassword)

	agentService := serviceProvider().AdminAgent()
	if err := agentService.CreateAgent(&agent); err != nil {
		if isDuplicatedUsernameError(err) {
			c.JSON(http.StatusBadRequest, gin.H{"error": agentLoginExistsMessage})
			return
		}
		kit.Logger.Error("创建代理商失败",
			zap.String("user_id", userID),
			zap.String("username", username),
			zap.Any("authorized_apps", req.AuthorizedApps),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建失败"})
		return
	}

	kit.Logger.Info("创建代理商成功",
		zap.String("user_id", userID),
		zap.String("agent_id", agent.AgentID),
		zap.String("username", agent.Username),
		zap.Any("authorized_apps", agent.AuthorizedApps))

	clearAgentStatsCache(userID)

	// 记录操作日志
	logAgentOperation(c, userID, agent.AgentID, "create",
		"创建代理商: "+agent.Username, true, "")

	c.JSON(http.StatusOK, agent)
}

// UpdateAgentRequest 更新代理商请求
type UpdateAgentRequest struct {
	Name           *string   `json:"name"`
	Contact        *string   `json:"contact"`
	Phone          *string   `json:"phone"`
	Email          *string   `json:"email"`
	Level          *string   `json:"level"`
	Status         *string   `json:"status"`
	Discount       *float64  `json:"discount"`
	CommissionRate *float64  `json:"commission_rate"`
	AuthorizedApps *[]string `json:"authorized_apps"`
	GrantedCfg     *[]string `json:"granted_cfg"`
	Username       *string   `json:"username"`
	Password       *string   `json:"password"`
	Remark         *string   `json:"remark"`
}

func buildAgentFieldUpdates(req UpdateAgentRequest) (map[string]interface{}, string) {
	updates := pointerFieldUpdates(req)
	delete(updates, "discount")
	delete(updates, "password")
	if req.Level != nil && !isValidAgentLevel(*req.Level) {
		return nil, "无效的等级值"
	}
	if req.Status != nil && !isValidAgentStatus(*req.Status) {
		return nil, agentInvalidStatusMessage
	}
	if req.Discount != nil {
		if *req.Discount < 0 || *req.Discount > 100 {
			return nil, "折扣率必须在0-100之间"
		}
		updates["discount_rate"] = *req.Discount
	}
	if req.CommissionRate != nil {
		if *req.CommissionRate < 0 || *req.CommissionRate > 100 {
			return nil, "佣金率必须在0-100之间"
		}
	}
	if req.AuthorizedApps != nil {
		updates["authorized_apps"] = models.StringArray(*req.AuthorizedApps)
	}
	if req.GrantedCfg != nil {
		grantedCfg, ok := normalizeAgentGrantedCfg(*req.GrantedCfg)
		if !ok {
			return nil, agentGrantInvalidMessage
		}
		updates["granted_cfg"] = grantedCfg
	}
	return updates, ""
}

func buildAgentIdentityUpdates(req UpdateAgentRequest, agentService *services.AdminAgentService, agent *models.Agent) (map[string]interface{}, int, string, error) {
	updates := make(map[string]interface{})
	if req.Username != nil {
		username := strings.TrimSpace(*req.Username)
		if username == "" {
			return nil, http.StatusBadRequest, "代理登录账号不能为空", nil
		}
		conflicted, err := agentService.HasConflictingLoginUsername(username, agent.AgentID)
		if err != nil {
			return nil, http.StatusInternalServerError, "校验代理登录账号失败", err
		}
		if conflicted {
			return nil, http.StatusBadRequest, agentLoginExistsMessage, nil
		}
		updates["username"] = username
	}
	if req.Password == nil || strings.TrimSpace(*req.Password) == "" {
		return updates, 0, "", nil
	}
	password := strings.TrimSpace(*req.Password)
	if err := kit.ValidateAccountPassword(password); err != nil {
		return nil, http.StatusBadRequest, err.Error(), nil
	}
	hashedPassword, err := kit.HashPassword(password)
	if err != nil {
		return nil, http.StatusInternalServerError, "密码处理失败", err
	}
	updates["password_hash"] = string(hashedPassword)
	return updates, 0, "", nil
}

// UpdateAgent 更新代理商
func UpdateAgent(c *gin.Context) {
	id := c.Param("id")
	userID, _ := getUserID(c)

	agentService := serviceProvider().AdminAgent()
	agent, err := agentService.GetAgentForUser(id, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": agentNotFoundMessage})
		return
	}

	var req UpdateAgentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}

	updates, validationMessage := buildAgentFieldUpdates(req)
	if validationMessage != "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": validationMessage})
		return
	}
	identityUpdates, responseStatus, responseMessage, identityErr := buildAgentIdentityUpdates(req, agentService, agent)
	if responseMessage != "" {
		c.JSON(responseStatus, gin.H{"error": responseMessage})
		return
	}
	if identityErr != nil {
		kit.Logger.Error("代理身份字段处理失败", zap.Error(identityErr))
		c.JSON(http.StatusInternalServerError, gin.H{"error": agentUpdateFailedMessage})
		return
	}
	for key, value := range identityUpdates {
		updates[key] = value
	}

	if len(updates) > 0 {
		if err := agentService.UpdateAgent(agent, updates); err != nil {
			if isDuplicatedUsernameError(err) {
				c.JSON(http.StatusBadRequest, gin.H{"error": agentLoginExistsMessage})
				return
			}
			kit.Logger.Error(agentUpdateFailedMessage,
				zap.String("user_id", userID),
				zap.String("agent_id", agent.AgentID),
				zap.Error(err))
			c.JSON(http.StatusInternalServerError, gin.H{"error": agentUpdateFailedMessage})
			return
		}
	}

	reloadedAgent, err := agentService.GetAgentForUser(id, userID)
	if err == nil {
		agent = reloadedAgent
	}

	clearAgentStatsCache(userID)

	// 记录操作日志
	logAgentOperation(c, userID, agent.AgentID, "update",
		"更新代理商: "+agent.Username, true, "")

	c.JSON(http.StatusOK, agent)
}

// DeleteAgent 删除代理商
func DeleteAgent(c *gin.Context) {
	id := c.Param("id")
	userID, _ := getUserID(c)

	agentService := serviceProvider().AdminAgent()
	agent, err := agentService.GetAgentForUser(id, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": agentNotFoundMessage})
		return
	}

	if err := agentService.DeleteAgentCascade(agent); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "删除失败"})
		return
	}

	clearAgentStatsCache(userID)

	// 记录操作日志（直接写入，因为上面的日志已经被删除）
	if err := agentService.CreateOperationLog(&models.OperationLog{
		LogID:     uuid.New().String(),
		UserID:    userID,
		Module:    "agent",
		Action:    "delete",
		TargetID:  agent.AgentID,
		Detail:    "删除代理商: " + agent.Username,
		IP:        c.ClientIP(),
		UserAgent: c.GetHeader("User-Agent"),
		Success:   true,
	}); err != nil {
		kit.Logger.Error("记录删除代理商操作日志失败",
			zap.String("agent_id", agent.AgentID),
			zap.Error(err),
		)
	}

	kit.Logger.Info("删除代理商成功",
		zap.String("user_id", userID),
		zap.String("agent_id", agent.AgentID),
		zap.String("username", agent.Username))

	c.JSON(http.StatusOK, gin.H{"message": "删除成功"})
}

// UpdateAgentStatus 更新代理商状态
func UpdateAgentStatus(c *gin.Context) {
	id := c.Param("id")
	userID, _ := getUserID(c)

	agentService := serviceProvider().AdminAgent()
	agent, err := agentService.GetAgentForUser(id, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": agentNotFoundMessage})
		return
	}

	var req struct {
		Status string `json:"status" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请指定状态"})
		return
	}

	// 验证状态值
	if !isValidAgentStatus(req.Status) {
		c.JSON(http.StatusBadRequest, gin.H{"error": agentInvalidStatusMessage})
		return
	}

	oldStatus := agent.Status
	if err := agentService.UpdateAgentStatus(agent, req.Status); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "更新状态失败"})
		return
	}

	// 记录操作日志
	logAgentOperation(c, userID, agent.AgentID, "status_change",
		"状态变更: "+agent.Username+" 从 "+oldStatus+" 变更为 "+req.Status, true, "")

	c.JSON(http.StatusOK, gin.H{"message": "状态更新成功"})
}

// RechargeAgent 代理商充值
func RechargeAgent(c *gin.Context) {
	id := c.Param("id")
	userID, _ := getUserID(c)

	agentService := serviceProvider().AdminAgent()
	agent, err := agentService.GetAgentForUser(id, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": agentNotFoundMessage})
		return
	}

	var req struct {
		Amount float64 `json:"amount" binding:"required"`
		Remark string  `json:"remark"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请指定充值金额"})
		return
	}

	// 验证充值金额必须为正数且符合账本精度
	if req.Amount <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "充值金额必须大于0"})
		return
	}
	if !services.IsValidAdminAgentRechargeAmount(req.Amount) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "充值金额必须为最多两位小数且不超过上限"})
		return
	}

	rechargeResult, err := agentService.RechargeAgent(agent, userID, req.Amount, req.Remark)
	if err != nil {
		if errors.Is(err, services.ErrAdminAgentRechargeAmountInvalid) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "充值金额超出余额精度或上限"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "充值失败"})
		return
	}

	// 记录操作日志
	logAgentOperation(c, userID, agent.AgentID, "recharge",
		"充值: "+agent.Name+", 金额: "+strconv.FormatFloat(req.Amount, 'f', 2, 64), true, "")

	c.JSON(http.StatusOK, gin.H{
		"message":     "充值成功",
		"old_balance": rechargeResult.OldBalance,
		"amount":      req.Amount,
		"new_balance": rechargeResult.NewBalance,
	})
}
