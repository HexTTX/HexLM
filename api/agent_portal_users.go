/******************************************************************************
 *  File: api/agent_portal_users.go
 *  Description: HTTP API handlers for agent, exposing GetAgentLicenseUsers, CreateAgentLicenseUser, GetAgentLicenseUser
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
	"net/http"
	"strconv"
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

const agentPortalUsersLoadError = "加载用户列表失败，请稍后再试"

type agentPortalLicenseUserUpdateRequest struct {
	Email         *string `json:"email"`
	VipLevel      *int    `json:"vip_level"`
	BalanceTime   *int64  `json:"balance_time"`
	BalancePoints *int64  `json:"balance_points"`
	UnbindQuota   *int    `json:"unbind_quota"`
	Status        *string `json:"status"`
}

func GetAgentLicenseUsers(c *gin.Context) {
	agent, ok := getCurrentAgent(c)
	if !ok {
		return
	}

	appID := strings.TrimSpace(c.Query("app_id"))
	status := strings.TrimSpace(c.Query("status"))
	keyword := strings.TrimSpace(c.Query("keyword"))
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))

	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	allowedAppIDs, authorized, err := getAgentAuthorizedAppIDs(agent, appID)
	if err != nil {
		kit.Logger.Error("获取代理授权应用失败",
			zap.String("agent_id", agent.AgentID),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": agentPortalUsersLoadError})
		return
	}

	if !authorized {
		c.JSON(http.StatusForbidden, gin.H{"error": agentPortalUnauthorizedAppMessage})
		return
	}

	if len(allowedAppIDs) == 0 {
		c.JSON(http.StatusOK, LicenseUserListResponse{Total: 0, Items: []LicenseUserListItem{}})
		return
	}

	licenseUserService := serviceProvider().LicenseUserManagement()
	if err := licenseUserService.SyncExhaustedLicenseUsers(allowedAppIDs); err != nil {
		kit.Logger.Error("同步余额耗尽用户状态失败",
			zap.String("agent_id", agent.AgentID),
			zap.Int("app_count", len(allowedAppIDs)),
			zap.Error(err))
	}

	result, err := serviceProvider().AgentPortalUser().ListUsers(agent.AgentID, allowedAppIDs, services.AgentPortalUserFilters{
		Status:  status,
		Keyword: keyword,
	}, page, pageSize)
	if err != nil {
		kit.Logger.Error("获取代理终端用户列表失败",
			zap.String("agent_id", agent.AgentID),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": agentPortalUsersLoadError})
		return
	}
	if err := licenseUserService.ApplyEffectiveStatuses(result.Items); err != nil {
		kit.Logger.Error("加载应用计费模式失败",
			zap.String("agent_id", agent.AgentID),
			zap.Error(err))
	}

	currentSessions, err := licenseUserService.LatestSessionNetworks(result.Items)
	if err != nil {
		kit.Logger.Error("获取代理用户当前会话网络信息失败", zap.String("agent_id", agent.AgentID), zap.Error(err))
		currentSessions = nil
	}
	c.JSON(http.StatusOK, LicenseUserListResponse{Total: result.Total, Items: licenseUsersToListItemsWithSessions(result.Items, currentSessions)})
}

func CreateAgentLicenseUser(c *gin.Context) {
	agent, ok := getCurrentAgent(c)
	if !ok {
		return
	}

	var req CreateLicenseUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请检查输入的参数是否正确"})
		return
	}

	if req.Email != "" {
		if err := services.ValidateLicenseUserEmail(req.Email); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
	}

	app, ok, authErr := getAuthorizedAgentApp(agent, req.AppID)
	if authErr != nil {
		kit.Logger.Error("校验代理授权应用失败", zap.String("agent_id", agent.AgentID), zap.Error(authErr))
		c.JSON(http.StatusInternalServerError, gin.H{"error": agentPortalVerifyAppErrorMessage})
		return
	}
	if !ok {
		c.JSON(http.StatusForbidden, gin.H{"error": agentPortalUnauthorizedAppOperationMessage})
		return
	}

	user := models.LicenseUser{
		AppID:         req.AppID,
		AgentID:       agent.AgentID,
		Username:      req.Username,
		Email:         req.Email,
		VipLevel:      req.VipLevel,
		BalanceTime:   req.BalanceTime,
		BalancePoints: req.BalancePoints,
		UnbindQuota:   app.DefaultUnbindQuota,
		Status:        models.UserStatusActive,
	}

	password := strings.TrimSpace(req.Password)
	if password != "" {
		if err := kit.ValidateAccountPassword(password); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		hashedPassword, err := kit.HashPassword(password)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "密码处理失败"})
			return
		}
		user.PasswordHash = hashedPassword
	}

	createdUser, err := serviceProvider().AgentPortalUser().CreateUser(user)
	if err != nil {
		if errors.Is(err, services.ErrAgentPortalUserConflict) {
			c.JSON(http.StatusConflict, gin.H{"error": "用户名已存在，请使用其他用户名"})
			return
		}
		kit.Logger.Error("代理创建终端用户失败",
			zap.String("agent_id", agent.AgentID),
			zap.String("app_id", req.AppID),
			zap.String("username", req.Username),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建用户失败，请稍后再试"})
		return
	}

	kit.Logger.Info("代理创建终端用户成功",
		zap.String("agent_id", agent.AgentID),
		zap.String("app_id", req.AppID),
		zap.String("user_id", createdUser.UserID),
		zap.String("username", createdUser.Username))

	c.JSON(http.StatusOK, licenseUserToDTO(*createdUser))
}

// GetAgentLicenseUser 获取单个用户详情
func GetAgentLicenseUser(c *gin.Context) {
	agent, ok := getCurrentAgent(c)
	if !ok {
		return
	}

	userID := c.Param("id")
	user, err := serviceProvider().AgentPortalUser().GetUser(agent.AgentID, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "用户不存在"})
		return
	}

	licenseUserService := serviceProvider().LicenseUserManagement()
	currentSessions, err := licenseUserService.LatestSessionNetworks([]models.LicenseUser{*user})
	if err != nil {
		kit.Logger.Error("获取代理用户当前会话网络信息失败", zap.String("agent_id", agent.AgentID), zap.String("user_id", user.UserID), zap.Error(err))
		currentSessions = nil
	}
	var currentSession *services.LicenseUserSessionNetwork
	if network, ok := currentSessions[user.UserID]; ok {
		currentSession = &network
	}
	c.JSON(http.StatusOK, licenseUserToDTOWithSession(*user, currentSession))
}

// UpdateAgentLicenseUser 更新用户
func UpdateAgentLicenseUser(c *gin.Context) {
	agent, ok := getCurrentAgent(c)
	if !ok {
		return
	}

	userID := c.Param("id")

	var req agentPortalLicenseUserUpdateRequest

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数格式错误"})
		return
	}

	updates, err := buildAgentPortalLicenseUserUpdates(req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	user, err := serviceProvider().AgentPortalUser().UpdateUser(agent.AgentID, userID, updates)
	if err != nil {
		if errors.Is(err, services.ErrAgentPortalUserInvalidUpdate) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "更新参数不满足用户不变量"})
			return
		}
		if errors.Is(err, services.ErrAgentPortalUserNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "用户不存在"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "更新用户失败"})
		return
	}

	c.JSON(http.StatusOK, licenseUserToDTO(*user))
}

func buildAgentPortalLicenseUserUpdates(req agentPortalLicenseUserUpdateRequest) (map[string]interface{}, error) {
	if req.Email != nil && *req.Email != "" {
		if err := services.ValidateLicenseUserEmail(*req.Email); err != nil {
			return nil, err
		}
	}
	return pointerFieldUpdates(req), nil
}

// DeleteAgentLicenseUser 删除用户
func DeleteAgentLicenseUser(c *gin.Context) {
	agent, ok := getCurrentAgent(c)
	if !ok {
		return
	}

	userID := c.Param("id")
	err := serviceProvider().AgentPortalUser().DeleteUser(agent.AgentID, userID)
	if err != nil {
		if errors.Is(err, services.ErrAgentPortalUserNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "用户不存在"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "删除用户失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "用户已删除"})
}

// BatchUpdateAgentLicenseUsers 批量操作代理商用户
func BatchUpdateAgentLicenseUsers(c *gin.Context) {
	agent, ok := getCurrentAgent(c)
	if !ok {
		return
	}

	var req struct {
		Action  string   `json:"action" binding:"required"`
		UserIDs []string `json:"user_ids" binding:"required"`
		Value   int      `json:"value"` // 用于扣除/增加时间点数
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数格式错误"})
		return
	}

	if len(req.UserIDs) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请选择要操作的用户"})
		return
	}

	if len(req.UserIDs) > 100 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "单次最多操作100个用户"})
		return
	}
	req.UserIDs = uniqueAgentPortalBatchUserIDs(req.UserIDs)

	// 获取授权应用列表
	allowedAppIDs, _, err := getAgentAuthorizedAppIDs(agent, "")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "操作失败"})
		return
	}

	if message := validateAgentPortalBatchUserAction(req.Action, req.Value); message != "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": message})
		return
	}

	updateErr := serviceProvider().AgentPortalUser().BatchUpdateUsers(agent.AgentID, allowedAppIDs, services.AgentPortalBatchUserUpdateRequest{
		Action:  req.Action,
		UserIDs: req.UserIDs,
		Value:   req.Value,
	})
	if updateErr != nil {
		if errors.Is(updateErr, services.ErrAgentPortalUserForbidden) {
			c.JSON(http.StatusForbidden, gin.H{"error": "包含无权操作的用户"})
			return
		}
		if errors.Is(updateErr, services.ErrAgentPortalUserUnknownAction) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "未知的操作类型"})
			return
		}
		kit.Logger.Error("批量操作用户失败",
			zap.String("agent_id", agent.AgentID),
			zap.String("action", req.Action),
			zap.Any("user_ids", req.UserIDs),
			zap.Error(updateErr))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "操作失败"})
		return
	}

	kit.Logger.Info("代理批量操作用户成功",
		zap.String("agent_id", agent.AgentID),
		zap.String("action", req.Action),
		zap.Int("count", len(req.UserIDs)))

	c.JSON(http.StatusOK, gin.H{
		"message": "操作成功",
		"count":   len(req.UserIDs),
	})
}

func validateAgentPortalBatchUserAction(action string, value int) string {
	if value > 0 {
		return ""
	}
	switch action {
	case "deduct_time":
		return "扣除时间必须大于0"
	case "add_time":
		return "增加时间必须大于0"
	case "deduct_points":
		return "扣除点数必须大于0"
	case "add_points":
		return "增加点数必须大于0"
	default:
		return ""
	}
}

func uniqueAgentPortalBatchUserIDs(userIDs []string) []string {
	uniqueIDs := make([]string, 0, len(userIDs))
	seen := make(map[string]struct{}, len(userIDs))
	for _, userID := range userIDs {
		if _, exists := seen[userID]; exists {
			continue
		}
		seen[userID] = struct{}{}
		uniqueIDs = append(uniqueIDs, userID)
	}
	return uniqueIDs
}

// UnbindAgentLicenseUser 解绑设备
func UnbindAgentLicenseUser(c *gin.Context) {
	agent, ok := getCurrentAgent(c)
	if !ok {
		return
	}

	userID := c.Param("id")
	user, err := serviceProvider().AgentPortalUser().GetUser(agent.AgentID, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "用户不存在"})
		return
	}

	if err := UnbindDeviceInternal(user, nil, "", "admin"); err != nil {
		if errors.Is(err, services.ErrClientAuthUnbindDeviceNotBound) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "用户未绑定设备"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "解绑失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "设备已解绑"})
}

// ResetAgentLicenseUserPassword 重置用户密码
func ResetAgentLicenseUserPassword(c *gin.Context) {
	agent, ok := getCurrentAgent(c)
	if !ok {
		return
	}

	userID := c.Param("id")

	var req struct {
		NewPassword string `json:"new_password" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请输入新密码"})
		return
	}
	if err := kit.ValidateAccountPassword(req.NewPassword); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	hashedPassword, err := kit.HashPassword(req.NewPassword)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "密码加密失败"})
		return
	}

	if err := serviceProvider().AgentPortalUser().UpdatePasswordHash(agent.AgentID, userID, hashedPassword); err != nil {
		if errors.Is(err, services.ErrAgentPortalUserNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "用户不存在"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "重置密码失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "密码已重置"})
}

// GenerateAgentLicenseUserResetCode 生成重置码
func GenerateAgentLicenseUserResetCode(c *gin.Context) {
	agent, ok := getCurrentAgent(c)
	if !ok {
		return
	}

	userID := c.Param("id")

	// 生成8位随机重置码
	resetCode, err := generateRandomHex(4)
	if err != nil {
		kit.Logger.Error("生成代理重置码随机源失败",
			zap.String("agent_id", agent.AgentID),
			zap.String("user_id", userID),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "生成重置码失败"})
		return
	}

	expiry := time.Now().Add(24 * time.Hour)

	// 保存人工重置码：服务层将其写为不可直接重放的 verifier。
	if err := serviceProvider().AgentPortalUser().SetManualResetCode(agent.AgentID, userID, resetCode, expiry); err != nil {
		if errors.Is(err, services.ErrAgentPortalUserNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "用户不存在"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "生成重置码失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"reset_code": resetCode, "expires_at": expiry})
}

// UnbindDeviceInternal clears a user's device binding on behalf of an operator.
func UnbindDeviceInternal(user *models.LicenseUser, app *models.App, newDeviceID, unbindType string) error {
	return serviceProvider().ClientAuth().UnbindDeviceInternal(services.DeviceUnbindInput{
		App:         app,
		User:        user,
		NewDeviceID: newDeviceID,
		UnbindType:  unbindType,
	})
}
