/******************************************************************************
 *  File: api/license_user.go
 *  Description: HTTP API handlers for license / user, providing LicenseUserListResponse and related types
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
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"
)

const (
	licenseUserLengthErrorMessage = "密码长度超出限制"
	licenseUserAppAccessError     = "无权访问此应用"
	licenseUserOperationForbidden = "无权操作此用户"
	licenseUserNotFound           = "用户不存在"
	licenseUserNotFoundOrDenied   = "用户不存在或无权访问"
	licenseUserInputError         = "请检查输入的参数是否正确"
	licenseUserOperationError     = "操作失败"
	licenseUserNoEligibleUsers    = "没有可增加时长的用户"
	licenseUserResetCodeError     = "生成重置码失败"
	licenseUserListLoadError      = "获取用户列表失败"
	licenseUserStatsLoadError     = "获取用户统计失败"
	licenseUserAppListLoadLog     = "加载应用列表失败"
)

// licenseUserToDTO 将 LicenseUser 转换为安全的响应 DTO
// 使用明确的字段映射，防止敏感数据（如 PasswordHash）泄露
func licenseUserToDTO(user models.LicenseUser) gin.H {
	return licenseUserToDTOWithSession(user, nil)
}

func licenseUserToDTOWithSession(user models.LicenseUser, currentSession *services.LicenseUserSessionNetwork) gin.H {
	lastLoginIPMetadata := services.ResolveIPDisplayMetadata(user.LastLoginIP)
	dto := gin.H{
		"id":                  user.UserID,
		"app_id":              user.AppID,
		"agent_id":            user.AgentID,
		"username":            user.Username,
		"email":               user.Email,
		"phone":               user.Phone,
		"status":              user.Status,
		"vip_level":           user.VipLevel,
		"balance_time":        user.BalanceTime,
		"balance_points":      user.BalancePoints,
		"is_permanent":        user.IsPermanent,
		"is_unlimited_points": user.IsUnlimitedPoints,
		"device_id":           user.DeviceID,
		"unbind_quota":        user.UnbindQuota,
		"unbind_count_today":  user.UnbindCountToday,
		"login_count":         user.LoginCount,
		"last_login_at":       user.LastLoginAt,
		"last_login_ip":       user.LastLoginIP,
		"last_login_location": lastLoginIPMetadata.Location,
		"last_login_carrier":  lastLoginIPMetadata.Carrier,
		"created_at":          user.CreatedAt,
		"updated_at":          user.UpdatedAt,
	}
	if currentSession != nil && strings.TrimSpace(currentSession.IP) != "" {
		currentSessionMetadata := services.ResolveIPDisplayMetadata(currentSession.IP)
		dto["current_session_ip"] = currentSession.IP
		dto["current_session_location"] = currentSessionMetadata.Location
		dto["current_session_carrier"] = currentSessionMetadata.Carrier
	}
	return dto
}

func hashLicenseUserPassword(password string) (string, error) {
	hashedPassword, err := kit.HashPassword(password)
	if err != nil {
		return "", err
	}
	return hashedPassword, nil
}

// LicenseUserListResponse 用户列表响应
type LicenseUserListResponse struct {
	Total int64                 `json:"total"`
	Items []LicenseUserListItem `json:"items"`
}

// LicenseUserListItem is the safe list representation of a license user.
// It preserves the model fields while adding last-login and current-session display metadata.
type LicenseUserListItem struct {
	models.LicenseUser
	LastLoginLocation      string `json:"last_login_location"`
	LastLoginCarrier       string `json:"last_login_carrier"`
	CurrentSessionIP       string `json:"current_session_ip,omitempty"`
	CurrentSessionLocation string `json:"current_session_location,omitempty"`
	CurrentSessionCarrier  string `json:"current_session_carrier,omitempty"`
}

func licenseUserToListItem(user models.LicenseUser) LicenseUserListItem {
	return licenseUserToListItemWithSession(user, nil)
}

func licenseUserToListItemWithSession(user models.LicenseUser, currentSession *services.LicenseUserSessionNetwork) LicenseUserListItem {
	metadata := services.ResolveIPDisplayMetadata(user.LastLoginIP)
	item := LicenseUserListItem{
		LicenseUser:       user,
		LastLoginLocation: metadata.Location,
		LastLoginCarrier:  metadata.Carrier,
	}
	if currentSession != nil && strings.TrimSpace(currentSession.IP) != "" {
		item.CurrentSessionIP = currentSession.IP
		currentSessionMetadata := services.ResolveIPDisplayMetadata(currentSession.IP)
		item.CurrentSessionLocation = currentSessionMetadata.Location
		item.CurrentSessionCarrier = currentSessionMetadata.Carrier
	}
	return item
}

func licenseUsersToListItems(users []models.LicenseUser) []LicenseUserListItem {
	return licenseUsersToListItemsWithSessions(users, nil)
}

func licenseUsersToListItemsWithSessions(users []models.LicenseUser, currentSessions map[string]services.LicenseUserSessionNetwork) []LicenseUserListItem {
	items := make([]LicenseUserListItem, 0, len(users))
	for _, user := range users {
		var currentSession *services.LicenseUserSessionNetwork
		if network, ok := currentSessions[user.UserID]; ok {
			currentSession = &network
		}
		items = append(items, licenseUserToListItemWithSession(user, currentSession))
	}
	return items
}

// GetLicenseUsers 获取授权用户列表
func GetLicenseUsers(c *gin.Context) {
	service := serviceProvider().LicenseUserManagement()
	appID := c.Query("app_id")
	status := c.Query("status")
	keyword := c.Query("keyword")
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))

	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	// 验证应用归属
	if appID != "" {
		if !verifyAppOwnership(c, appID) {
			c.JSON(http.StatusForbidden, gin.H{"error": licenseUserAppAccessError})
			return
		}
	}

	appIDs := make([]string, 0, 1)

	// 如果指定了 app_id，按应用筛选
	if appID != "" {
		appIDs = append(appIDs, appID)
	} else {
		// 否则获取当前用户所有应用的用户
		userID, _ := getUserID(c)
		var err error
		appIDs, err = service.ListOwnerAppIDs(userID)
		if err != nil {
			kit.Logger.Error(licenseUserAppListLoadLog, zap.String("user_id", userID), zap.Error(err))
			c.JSON(http.StatusInternalServerError, gin.H{"error": licenseUserListLoadError})
			return
		}
		if len(appIDs) == 0 {
			c.JSON(http.StatusOK, LicenseUserListResponse{Total: 0, Items: []LicenseUserListItem{}})
			return
		}
	}

	if err := service.SyncExhaustedLicenseUsers(appIDs); err != nil {
		kit.Logger.Error("同步余额耗尽用户状态失败", zap.Int("app_count", len(appIDs)), zap.Error(err))
	}
	result, err := service.ListLicenseUsers(appIDs, services.LicenseUserFilters{
		Status:  status,
		Keyword: keyword,
	}, page, pageSize)
	if err != nil {
		kit.Logger.Error("获取授权用户列表失败", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": licenseUserListLoadError})
		return
	}
	currentSessions, err := service.LatestSessionNetworks(result.Items)
	if err != nil {
		kit.Logger.Error("获取用户当前会话网络信息失败", zap.Error(err))
		currentSessions = nil
	}

	c.JSON(http.StatusOK, LicenseUserListResponse{
		Total: result.Total,
		Items: licenseUsersToListItemsWithSessions(result.Items, currentSessions),
	})
}

// GetLicenseUserStats 获取用户统计
func GetLicenseUserStats(c *gin.Context) {
	service := serviceProvider().LicenseUserManagement()
	appID := c.Query("app_id")

	userID, _ := getUserID(c)
	var appIDs []string

	if appID != "" {
		if !verifyAppOwnership(c, appID) {
			c.JSON(http.StatusForbidden, gin.H{"error": licenseUserAppAccessError})
			return
		}
		appIDs = []string{appID}
	} else {
		var err error
		appIDs, err = service.ListOwnerAppIDs(userID)
		if err != nil {
			kit.Logger.Error(licenseUserAppListLoadLog, zap.String("user_id", userID), zap.Error(err))
			c.JSON(http.StatusInternalServerError, gin.H{"error": licenseUserStatsLoadError})
			return
		}
	}

	if len(appIDs) == 0 {
		c.JSON(http.StatusOK, gin.H{
			"total": 0, "active": 0, "expired": 0, "banned": 0, "hidden": 0, "online": 0,
		})
		return
	}

	if err := service.SyncExhaustedLicenseUsers(appIDs); err != nil {
		kit.Logger.Error("同步余额耗尽用户状态失败", zap.Int("app_count", len(appIDs)), zap.Error(err))
	}
	stats, err := service.GetLicenseUserStats(appIDs, time.Now())
	if err != nil {
		kit.Logger.Error("获取用户统计失败", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": licenseUserStatsLoadError})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"total":   stats.Total,
		"active":  stats.Active,
		"expired": stats.Expired,
		"banned":  stats.Banned,
		"hidden":  stats.Hidden,
		"online":  stats.Online,
	})
}

// GetLicenseUser 获取单个用户详情
func GetLicenseUser(c *gin.Context) {
	service := serviceProvider().LicenseUserManagement()
	id := c.Param("id")

	user, err := service.GetLicenseUser(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": licenseUserNotFound})
		return
	}

	// 验证应用归属
	if !verifyAppOwnershipByAppID(c, user.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权访问此用户"})
		return
	}

	// 使用明确的 DTO 返回用户信息，防止敏感数据泄露
	effectiveStatus, err := service.EffectiveStatusForApp(*user)
	if err != nil {
		kit.Logger.Error("加载应用计费模式失败",
			zap.String("app_id", user.AppID),
			zap.Error(err))
	} else {
		user.Status = effectiveStatus
	}
	currentSessions, err := service.LatestSessionNetworks([]models.LicenseUser{*user})
	if err != nil {
		kit.Logger.Error("获取用户当前会话网络信息失败", zap.String("user_id", user.UserID), zap.Error(err))
		currentSessions = nil
	}
	var currentSession *services.LicenseUserSessionNetwork
	if network, ok := currentSessions[user.UserID]; ok {
		currentSession = &network
	}
	c.JSON(http.StatusOK, licenseUserToDTOWithSession(*user, currentSession))
}

// CreateLicenseUserRequest 创建用户请求
type CreateLicenseUserRequest struct {
	AppID         string `json:"app_id" binding:"required"`
	Username      string `json:"username" binding:"required"`
	Password      string `json:"password"`
	Email         string `json:"email"`
	VipLevel      int    `json:"vip_level"`
	BalanceTime   int    `json:"balance_time"`
	BalancePoints int    `json:"balance_points"`
}

// CreateLicenseUser 创建授权用户
func CreateLicenseUser(c *gin.Context) {
	service := serviceProvider().LicenseUserManagement()
	var req CreateLicenseUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": licenseUserInputError})
		return
	}

	// 验证邮箱格式
	if req.Email != "" {
		if err := services.ValidateLicenseUserEmail(req.Email); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
	}

	// 验证应用归属
	if !verifyAppOwnershipByAppID(c, req.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作此应用"})
		return
	}

	// 检查用户名是否已存在
	exists, err := service.UsernameExists(req.AppID, req.Username)
	if err != nil {
		kit.Logger.Error("检查授权用户名失败",
			zap.String("app_id", req.AppID),
			zap.String("username", req.Username),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建用户失败，请稍后再试"})
		return
	}
	if exists {
		c.JSON(http.StatusConflict, gin.H{"error": "用户名已存在，请使用其他用户名"})
		return
	}

	user := models.LicenseUser{
		AppID:         req.AppID,
		Username:      req.Username,
		Email:         req.Email,
		VipLevel:      req.VipLevel,
		BalanceTime:   req.BalanceTime,
		BalancePoints: req.BalancePoints,
		Status:        models.UserStatusActive,
	}

	// 加密密码
	password := strings.TrimSpace(req.Password)
	if password != "" {
		if err := kit.ValidateAccountPassword(password); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		hashedPassword, err := hashLicenseUserPassword(password)
		if err != nil {
			kit.Logger.Error("创建授权用户密码加密失败", zap.String("username", req.Username), zap.Error(err))
			c.JSON(http.StatusBadRequest, gin.H{"error": licenseUserLengthErrorMessage})
			return
		}
		user.PasswordHash = hashedPassword
	}

	if err := service.CreateLicenseUser(&user); err != nil {
		if errors.Is(err, services.ErrLicenseUserManagementUsernameExists) {
			c.JSON(http.StatusConflict, gin.H{"error": "用户名已存在，请使用其他用户名"})
			return
		}
		kit.Logger.Error("创建授权用户失败",
			zap.String("app_id", req.AppID),
			zap.String("username", req.Username),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建用户失败，请稍后再试"})
		return
	}

	kit.Logger.Info("创建授权用户成功",
		zap.String("app_id", req.AppID),
		zap.String("user_id", user.UserID),
		zap.String("username", req.Username),
		zap.Int("vip_level", user.VipLevel),
		zap.Int("balance_time", user.BalanceTime),
		zap.Int("balance_points", user.BalancePoints))
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    user.AppID,
		Module:   "license_user",
		Action:   "create",
		TargetID: user.UserID,
		Detail:   "创建授权用户: " + user.Username,
	})

	c.JSON(http.StatusOK, licenseUserToDTO(user))
}

// UpdateLicenseUserRequest 更新用户请求
type UpdateLicenseUserRequest struct {
	Username      *string `json:"username"`
	Email         *string `json:"email"`
	Password      *string `json:"password"`
	Status        *string `json:"status"`
	VipLevel      *int    `json:"vip_level"`
	BalanceTime   *int    `json:"balance_time"`
	BalancePoints *int    `json:"balance_points"`
	UnbindQuota   *int    `json:"unbind_quota"`
}

// UpdateLicenseUser 更新授权用户
func UpdateLicenseUser(c *gin.Context) {
	service := serviceProvider().LicenseUserManagement()
	id := c.Param("id")

	user, err := service.GetLicenseUser(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": licenseUserNotFoundOrDenied})
		return
	}

	// 验证应用归属
	if !verifyAppOwnershipByAppID(c, user.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": licenseUserOperationForbidden})
		return
	}

	var req UpdateLicenseUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": licenseUserInputError})
		return
	}

	updates, err := buildLicenseUserUpdates(req)
	if err != nil {
		writeLicenseUserUpdateInputError(c, id, err)
		return
	}

	updatedUser, err := service.UpdateLicenseUser(user, updates)
	if err != nil {
		kit.Logger.Error("更新授权用户失败",
			zap.String("user_id", id),
			zap.String("username", user.Username),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "更新用户失败，请稍后再试"})
		return
	}

	kit.Logger.Info("更新授权用户成功",
		zap.String("user_id", updatedUser.UserID),
		zap.String("username", updatedUser.Username),
		zap.String("app_id", updatedUser.AppID),
		zap.String("status", updatedUser.Status),
		zap.Int("vip_level", updatedUser.VipLevel))
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    updatedUser.AppID,
		Module:   "license_user",
		Action:   "update",
		TargetID: updatedUser.UserID,
		Detail:   "更新授权用户: " + updatedUser.Username,
	})

	c.JSON(http.StatusOK, licenseUserToDTO(*updatedUser))
}

type licenseUserPasswordHashError struct {
	err error
}

func (e *licenseUserPasswordHashError) Error() string {
	return e.err.Error()
}

func (e *licenseUserPasswordHashError) Unwrap() error {
	return e.err
}

func buildLicenseUserUpdates(req UpdateLicenseUserRequest) (map[string]interface{}, error) {
	updates := licenseUserScalarUpdates(req)
	if err := applyLicenseUserEmailUpdate(updates, req.Email); err != nil {
		return nil, err
	}
	if err := applyLicenseUserPasswordUpdate(updates, req.Password); err != nil {
		return nil, err
	}
	return updates, nil
}

func licenseUserScalarUpdates(req UpdateLicenseUserRequest) map[string]interface{} {
	updates := make(map[string]interface{})
	if req.Username != nil {
		updates["username"] = *req.Username
	}
	if req.Status != nil {
		updates["status"] = *req.Status
	}
	if req.VipLevel != nil {
		updates["vip_level"] = *req.VipLevel
	}
	if req.BalanceTime != nil {
		updates["balance_time"] = *req.BalanceTime
	}
	if req.BalancePoints != nil {
		updates["balance_points"] = *req.BalancePoints
	}
	if req.UnbindQuota != nil {
		updates["unbind_quota"] = *req.UnbindQuota
	}
	return updates
}

func applyLicenseUserEmailUpdate(updates map[string]interface{}, email *string) error {
	if email == nil {
		return nil
	}
	if err := services.ValidateLicenseUserEmail(*email); err != nil {
		return err
	}
	updates["email"] = *email
	return nil
}

func applyLicenseUserPasswordUpdate(updates map[string]interface{}, rawPassword *string) error {
	if rawPassword == nil {
		return nil
	}
	password := strings.TrimSpace(*rawPassword)
	if err := kit.ValidateAccountPassword(password); err != nil {
		return err
	}
	hashedPassword, err := hashLicenseUserPassword(password)
	if err != nil {
		return &licenseUserPasswordHashError{err: err}
	}
	updates["password_hash"] = hashedPassword
	return nil
}

func writeLicenseUserUpdateInputError(c *gin.Context, userID string, err error) {
	var passwordHashErr *licenseUserPasswordHashError
	if errors.As(err, &passwordHashErr) {
		kit.Logger.Error("更新授权用户密码加密失败", zap.String("user_id", userID), zap.Error(err))
		c.JSON(http.StatusBadRequest, gin.H{"error": licenseUserLengthErrorMessage})
		return
	}
	c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
}

// DeleteLicenseUser 删除授权用户
func DeleteLicenseUser(c *gin.Context) {
	service := serviceProvider().LicenseUserManagement()
	id := c.Param("id")

	user, err := service.GetLicenseUser(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": licenseUserNotFoundOrDenied})
		return
	}

	// 验证应用归属
	if !verifyAppOwnershipByAppID(c, user.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": licenseUserOperationForbidden})
		return
	}

	if err := service.DeleteLicenseUser(user); err != nil {
		kit.Logger.Error("删除授权用户失败",
			zap.String("user_id", user.UserID),
			zap.String("username", user.Username),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "删除用户失败，请稍后再试"})
		return
	}

	kit.Logger.Warn("删除授权用户成功",
		zap.String("user_id", user.UserID),
		zap.String("username", user.Username),
		zap.String("app_id", user.AppID),
		zap.String("ip", c.ClientIP()))
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    user.AppID,
		Module:   "license_user",
		Action:   "delete",
		TargetID: user.UserID,
		Detail:   "删除授权用户: " + user.Username,
	})

	c.JSON(http.StatusOK, gin.H{"message": "删除成功"})
}

// BatchUpdateLicenseUsers 批量操作用户

func BatchUpdateLicenseUsers(c *gin.Context) {
	service := serviceProvider().LicenseUserManagement()

	var req struct {
		IDs     []string `json:"ids"`
		UserIDs []string `json:"user_ids"`
		Action  string   `json:"action" binding:"required"`
		Value   int      `json:"value"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {

		c.JSON(http.StatusBadRequest, gin.H{"error": licenseUserInputError})

		return

	}

	// 兼容两种字段名
	stringIDs := req.IDs
	if len(stringIDs) == 0 {
		stringIDs = req.UserIDs
	}

	if len(stringIDs) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请选择用户"})
		return
	}

	// 验证所有用户归属
	userID, _ := getUserID(c)

	appIDs, err := service.ListOwnerAppIDs(userID)
	if err != nil {
		kit.Logger.Error(licenseUserAppListLoadLog, zap.String("user_id", userID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": licenseUserOperationError})
		return
	}

	// LicenseUser 使用 user_id (string/uuid)，不是自增 id
	validCount, err := service.CountOwnedLicenseUsers(stringIDs, appIDs)
	if err != nil {
		kit.Logger.Error("校验批量操作用户归属失败",
			zap.Int("count", len(stringIDs)),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": licenseUserOperationError})
		return
	}
	if validCount != int64(len(stringIDs)) {
		c.JSON(http.StatusForbidden, gin.H{"error": "包含无权操作的用户"})
		return
	}

	updatedCount, err := service.BatchUpdateLicenseUsersWithCount(stringIDs, req.Action, req.Value)
	if err != nil {
		if err == services.ErrLicenseUserManagementUnknownAction {
			kit.Logger.Warn("批量操作用户失败：未知操作",
				zap.String("action", req.Action),
				zap.Int("count", len(stringIDs)))
			c.JSON(http.StatusBadRequest, gin.H{"error": "未知操作"})
			return
		}
		if errors.Is(err, services.ErrLicenseUserManagementNoEligibleUsers) {
			c.JSON(http.StatusBadRequest, gin.H{"error": licenseUserNoEligibleUsers})
			return
		}

		if req.Action == "delete" {
			kit.Logger.Error("批量删除用户失败",
				zap.Int("count", len(stringIDs)),
				zap.Error(err))
			c.JSON(http.StatusInternalServerError, gin.H{"error": "删除失败，已回滚"})
			return
		}

		kit.Logger.Error("批量操作用户失败",
			zap.String("action", req.Action),
			zap.Int("count", len(stringIDs)),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": licenseUserOperationError})
		return
	}

	switch req.Action {
	case "ban":
		kit.Logger.Warn("批量操作用户成功：封禁",
			zap.Int("count", updatedCount))
	case "unban":
		kit.Logger.Info("批量操作用户成功：解封",
			zap.Int("count", updatedCount))
	case "set_expired":
		kit.Logger.Info("批量操作用户成功：设为过期",
			zap.Int("count", updatedCount))
	case "hide":
		kit.Logger.Info("批量操作用户成功：隐藏",
			zap.Int("count", updatedCount))
	case "unhide":
		kit.Logger.Info("批量操作用户成功：恢复显示",
			zap.Int("count", updatedCount))
	case "delete":
		kit.Logger.Warn("批量删除用户成功",
			zap.Int("count", updatedCount))
	case "add_time":
		kit.Logger.Info("批量操作用户成功：增加时长",
			zap.Int("count", updatedCount),
			zap.Int("minutes", req.Value))
	case "add_points":
		kit.Logger.Info("批量操作用户成功：增加点数",
			zap.Int("count", updatedCount),
			zap.Int("points", req.Value))
	case "deduct_time":
		kit.Logger.Info("批量操作用户成功：扣除时长",
			zap.Int("count", updatedCount),
			zap.Int("minutes", req.Value))
	case "deduct_points":
		kit.Logger.Info("批量操作用户成功：扣除点数",
			zap.Int("count", updatedCount),
			zap.Int("points", req.Value))
	case "freeze":
		kit.Logger.Info("批量操作用户成功：冻结",
			zap.Int("count", updatedCount))
	case "unfreeze":
		kit.Logger.Info("批量操作用户成功：解冻",
			zap.Int("count", updatedCount))
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		Module: "license_user",
		Action: "batch_" + req.Action,
		Detail: fmt.Sprintf("批量操作授权用户: %s，共 %d 个", req.Action, updatedCount),
	})
	c.JSON(http.StatusOK, gin.H{"message": "操作成功", "count": updatedCount})
}

// UnbindDevice 解绑设备
func UnbindDevice(c *gin.Context) {
	service := serviceProvider().LicenseUserManagement()
	id := c.Param("id")

	user, err := service.GetLicenseUser(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": licenseUserNotFound})
		return
	}

	// 验证应用归属
	if !verifyAppOwnershipByAppID(c, user.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": licenseUserOperationForbidden})
		return
	}

	now := time.Now()
	if err := service.AdminUnbindDevice(user, now); err != nil {
		if errors.Is(err, services.ErrLicenseUserManagementDeviceNotBound) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "用户未绑定设备"})
			return
		}
		kit.Logger.Error("管理员解绑设备失败",
			zap.String("user_id", user.UserID),
			zap.String("username", user.Username),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "解绑设备失败"})
		return
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    user.AppID,
		Module:   "license_user",
		Action:   "unbind_device",
		TargetID: user.UserID,
		Detail:   "解绑授权用户设备: " + user.Username,
	})

	c.JSON(http.StatusOK, gin.H{"message": "设备已解绑"})
}

// ========== 管理员重置密码 ==========

// AdminResetPasswordRequest 管理员直接重置密码请求
type AdminResetPasswordRequest struct {
	NewPassword string `json:"new_password" binding:"required"`
}

// AdminResetPassword 管理员直接重置用户密码
func AdminResetPassword(c *gin.Context) {
	service := serviceProvider().LicenseUserManagement()
	id := c.Param("id")

	user, err := service.GetLicenseUser(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": licenseUserNotFound})
		return
	}

	// 验证应用归属
	if !verifyAppOwnershipByAppID(c, user.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": licenseUserOperationForbidden})
		return
	}

	var req AdminResetPasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误，请输入新密码"})
		return
	}
	if err := kit.ValidateAccountPassword(req.NewPassword); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// 加密新密码
	hashedPassword, err := hashLicenseUserPassword(req.NewPassword)
	if err != nil {
		kit.Logger.Error("管理员重置密码加密失败",
			zap.String("user_id", user.UserID),
			zap.String("username", user.Username),
			zap.Error(err))
		c.JSON(http.StatusBadRequest, gin.H{"error": licenseUserLengthErrorMessage})
		return
	}

	if err := service.AdminResetPassword(user, hashedPassword); err != nil {
		kit.Logger.Error("管理员重置密码失败",
			zap.String("user_id", user.UserID),
			zap.String("username", user.Username),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "重置密码失败"})
		return
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    user.AppID,
		Module:   "license_user",
		Action:   "reset_password",
		TargetID: user.UserID,
		Detail:   "重置授权用户密码: " + user.Username,
	})

	c.JSON(http.StatusOK, gin.H{"message": "密码已重置"})
}

// GenerateResetCodeRequest 生成人工重置码请求
type GenerateResetCodeRequest struct {
	ExpireHours int `json:"expire_hours"` // 过期时间（小时），默认24小时
}

// GenerateResetCode 生成人工重置码（供用户使用）
func GenerateResetCode(c *gin.Context) {
	service := serviceProvider().LicenseUserManagement()
	id := c.Param("id")

	user, err := service.GetLicenseUser(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": licenseUserNotFound})
		return
	}

	// 验证应用归属
	if !verifyAppOwnershipByAppID(c, user.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": licenseUserOperationForbidden})
		return
	}

	var req GenerateResetCodeRequest
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}

	// 默认24小时过期
	expireHours := req.ExpireHours
	if expireHours <= 0 || expireHours > 168 { // 最长7天
		expireHours = 24
	}

	// 生成8位随机重置码
	resetCode, err := generateRandomHex(4)
	if err != nil {
		kit.Logger.Error("生成重置码随机源失败",
			zap.String("user_id", user.UserID),
			zap.String("username", user.Username),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": licenseUserResetCodeError})
		return
	}

	expireAt := time.Now().Add(time.Duration(expireHours) * time.Hour)

	// 保存人工重置码：服务层将其写为不可直接重放的 verifier。
	if err := service.SaveManualResetCode(user, resetCode, expireAt); err != nil {
		kit.Logger.Error("生成人工重置码失败",
			zap.String("user_id", user.UserID),
			zap.String("username", user.Username),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": licenseUserResetCodeError})
		return
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    user.AppID,
		Module:   "license_user",
		Action:   "generate_reset_code",
		TargetID: user.UserID,
		Detail:   "生成授权用户重置码: " + user.Username,
	})

	c.JSON(http.StatusOK, gin.H{
		"reset_code": resetCode,
		"expires_at": expireAt,
		"message":    "重置码已生成，请告知用户",
	})
}

// FreezeUserRequest 冻结用户请求
type FreezeUserRequest struct {
	Reason string `json:"reason"` // 冻结原因
}

// FreezeUser 冻结用户
func FreezeUser(c *gin.Context) {
	service := serviceProvider().LicenseUserManagement()
	id := c.Param("id")

	user, err := service.GetLicenseUser(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": licenseUserNotFound})
		return
	}

	// 验证应用归属
	if !verifyAppOwnershipByAppID(c, user.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": licenseUserOperationForbidden})
		return
	}

	if err := service.FreezeLicenseUser(user); err != nil {
		kit.Logger.Error("冻结用户失败",
			zap.String("user_id", user.UserID),
			zap.String("username", user.Username),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "冻结用户失败"})
		return
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    user.AppID,
		Module:   "license_user",
		Action:   "freeze",
		TargetID: user.UserID,
		Detail:   "冻结授权用户: " + user.Username,
	})

	c.JSON(http.StatusOK, gin.H{"message": "用户已冻结"})
}

// UnfreezeUser 解冻用户
func UnfreezeUser(c *gin.Context) {
	service := serviceProvider().LicenseUserManagement()
	id := c.Param("id")

	user, err := service.GetLicenseUser(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": licenseUserNotFound})
		return
	}

	// 验证应用归属
	if !verifyAppOwnershipByAppID(c, user.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": licenseUserOperationForbidden})
		return
	}

	if user.Status != models.UserStatusFrozen {
		c.JSON(http.StatusBadRequest, gin.H{"error": "用户未被冻结"})
		return
	}

	newStatus, err := service.UnfreezeLicenseUser(user)
	if err != nil {
		kit.Logger.Error("解冻用户失败",
			zap.String("user_id", user.UserID),
			zap.String("username", user.Username),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "解冻用户失败"})
		return
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    user.AppID,
		Module:   "license_user",
		Action:   "unfreeze",
		TargetID: user.UserID,
		Detail:   "解冻授权用户: " + user.Username,
	})

	c.JSON(http.StatusOK, gin.H{"message": "用户已解冻", "status": newStatus})
}

// AddUnbindQuota 增加换绑配额
func AddUnbindQuota(c *gin.Context) {
	service := serviceProvider().LicenseUserManagement()
	id := c.Param("id")

	user, err := service.GetLicenseUser(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": licenseUserNotFound})
		return
	}

	// 验证应用归属
	if !verifyAppOwnershipByAppID(c, user.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": licenseUserOperationForbidden})
		return
	}

	var req struct {
		Quota int `json:"quota" binding:"required,min=1"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}

	newQuota, err := service.AddUnbindQuota(user, req.Quota)
	if err != nil {
		kit.Logger.Error("增加换绑配额失败",
			zap.String("user_id", user.UserID),
			zap.String("username", user.Username),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "增加换绑配额失败"})
		return
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    user.AppID,
		Module:   "license_user",
		Action:   "add_unbind_quota",
		TargetID: user.UserID,
		Detail:   fmt.Sprintf("增加授权用户解绑次数: %s +%d", user.Username, req.Quota),
	})

	c.JSON(http.StatusOK, gin.H{
		"message":      "换绑配额已增加",
		"added":        req.Quota,
		"unbind_quota": newQuota,
	})
}

// CheckUserStatus 检查并更新所有授权用户状态
// 这个函数应该被定时任务调用
func CheckUserStatus() {
	userService := serviceProvider().User()
	userService.CheckUserStatus()
}
