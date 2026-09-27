/******************************************************************************
 *  File: api/card.go
 *  Description: HTTP API handlers for card, providing CardListResponse and related types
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
	"net/http"
	"strconv"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/middleware"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
)

// 卡密处理器使用稳定的错误文案，避免相同响应在多条路径中分散维护。
const (
	cardAppAccessError = "无权访问此应用"
	cardListError      = "获取卡密列表失败"
	cardUserInfoError  = "获取用户信息失败"
	cardStatsError     = "获取卡密统计失败"
	cardAgentAuthError = "未登录"
)

// CheckCardStatus 检查并更新所有卡密状态
// 这个函数应该被定时任务调用
func CheckCardStatus() {
	cardService := serviceProvider().Card()
	cardService.CheckCardStatus()
}

// GetAgentCards 代理商查看自己生成的卡密
func GetAgentCards(c *gin.Context) {
	appID := c.Query("app_id")
	status := c.Query("status")
	cardType := c.Query("type")
	keyword := c.Query("keyword")
	supplyOrder := c.Query("supply_order") // 供货订单号
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))

	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	// 获取代理商信息
	agent := middleware.GetAgentFromContext(c)
	if agent == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": cardAgentAuthError})
		return
	}

	if appID != "" && !agentHasAppAccess(agent, appID) {
		c.JSON(http.StatusForbidden, gin.H{"error": cardAppAccessError})
		return
	}

	// 关键字搜索
	if keyword != "" {
		keyword = kit.SanitizeSearchKeyword(keyword)
	}

	cardService := serviceProvider().AdminCard()
	result, err := cardService.ListAgentCards(agent.AgentID, services.AgentCardFilters{
		AppID:       appID,
		Status:      status,
		Type:        cardType,
		Keyword:     keyword,
		SupplyOrder: supplyOrder,
	}, page, pageSize)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": cardListError})
		return
	}

	// 批量查询用户信息（修复 N+1 查询问题）
	usersMap, err := cardService.GetCardUsernames(result.Items)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": cardUserInfoError})
		return
	}

	cardItems := buildAgentCardItems(result.Items, usersMap)

	c.JSON(http.StatusOK, gin.H{
		"total": result.Total,
		"items": cardItems,
	})
}

func agentHasAppAccess(agent *models.Agent, appID string) bool {
	for _, authorizedApp := range agent.AuthorizedApps {
		if authorizedApp == appID {
			return true
		}
	}
	return false
}

func buildAgentCardItems(cards []models.Card, users map[string]string) []gin.H {
	items := make([]gin.H, len(cards))
	for i, card := range cards {
		items[i] = gin.H{
			"id":                  card.CardID,
			"app_id":              card.AppID,
			"code":                maskCardListCode(card.Code),
			"type":                card.Type,
			"usage_type":          card.UsageType,
			"time_value":          card.TimeValue,
			"points_value":        card.PointsValue,
			"is_permanent":        card.IsPermanent,
			"is_unlimited_points": card.IsUnlimitedPoints,
			"unbind_quota":        card.UnbindQuota,
			"status":              card.Status,
			"used_by":             card.UsedBy,
			"used_at":             card.UsedAt,
			"expires_at":          card.ExpiresAt,
			"batch_no":            card.BatchNo,
			"remark":              card.Remark,
			"created_at":          card.CreatedAt,
			"updated_at":          card.UpdatedAt,
		}
		if card.UsedBy != nil {
			if username, ok := users[*card.UsedBy]; ok {
				items[i]["used_by_name"] = username
			}
		}
	}
	return items
}

// GetAgentCardStats 代理商获取卡密统计
func GetAgentCardStats(c *gin.Context) {
	appID := c.Query("app_id")

	// 获取代理商信息
	agent := middleware.GetAgentFromContext(c)
	if agent == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": cardAgentAuthError})
		return
	}

	// 应用筛选
	if appID != "" {
		// 验证应用是否在代理商的授权应用列表中
		hasAccess := false
		for _, authorizedApp := range agent.AuthorizedApps {
			if authorizedApp == appID {
				hasAccess = true
				break
			}
		}
		if !hasAccess {
			c.JSON(http.StatusForbidden, gin.H{"error": cardAppAccessError})
			return
		}
	}

	stats, err := serviceProvider().AdminCard().GetAgentCardStats(agent.AgentID, appID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": cardStatsError})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"total":     stats.Total,
		"unused":    stats.Unused,
		"bound":     stats.Bound,
		"recharged": stats.Recharged,
		"expired":   stats.Expired,
		"disabled":  stats.Disabled,
		"by_app":    stats.ByApp,
	})
}

func maskCardListCode(code string) string {
	if len(code) < 2 {
		return "****"
	}
	if len(code) <= 8 {
		return code[:2] + "****"
	}
	return code[:4] + "****" + code[len(code)-4:]
}
