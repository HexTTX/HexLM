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
	"strings"

	"hexlm/database/models"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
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

// BatchUpdateLicenseUsers 批量操作用户

// ========== 管理员重置密码 ==========

// CheckUserStatus 检查并更新所有授权用户状态
// 这个函数应该被定时任务调用
func CheckUserStatus() {
	userService := serviceProvider().User()
	userService.CheckUserStatus()
}
