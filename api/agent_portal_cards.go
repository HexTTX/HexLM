/******************************************************************************
 *  File: api/agent_portal_cards.go
 *  Description: HTTP API handlers for agent, exposing CreateAgentCard, BatchCreateAgentCards, DeleteAgentCard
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

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

const (
	agentDirectCardCreationDisabledMessage = "代理商直接制卡已关闭，请通过供货订单提取卡密"
	agentPortalParamFormatError          = "参数格式错误"
)

func CreateAgentCard(c *gin.Context) {
	agent, ok := getCurrentAgent(c)
	if !ok {
		return
	}

	var req struct {
		AppID         string  `json:"app_id" binding:"required"`
		Code          string  `json:"code"`
		Type          string  `json:"type" binding:"required"`
		UsageType     string  `json:"usage_type"`
		TimeValue     int     `json:"time_value"`
		PointsValue   int     `json:"points_value"`
		UnbindQuota   int     `json:"unbind_quota"`
		ExpiresAt     *string `json:"expires_at"`
		GenerateCount int     `json:"generate_count"`
		Remark        string  `json:"remark"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": agentPortalParamFormatError})
		return
	}

	// 验证应用权限
	if _, ok, authErr := getAuthorizedAgentApp(agent, req.AppID); authErr != nil {
		kit.Logger.Error("校验代理授权应用失败",
			zap.String("agent_id", agent.AgentID),
			zap.Error(authErr))
		c.JSON(http.StatusInternalServerError, gin.H{"error": agentPortalVerifyAppErrorMessage})
		return
	} else if !ok {
		c.JSON(http.StatusForbidden, gin.H{"error": agentPortalUnauthorizedAppOperationMessage})
		return
	}

	kit.Logger.Warn("代理直接制卡被拒绝",
		zap.String("agent_id", agent.AgentID),
		zap.String("app_id", req.AppID))
	c.JSON(http.StatusForbidden, gin.H{"error": agentDirectCardCreationDisabledMessage})
}

// BatchCreateAgentCards 批量创建卡密
func BatchCreateAgentCards(c *gin.Context) {
	agent, ok := getCurrentAgent(c)
	if !ok {
		return
	}

	var req struct {
		AppID         string `json:"app_id" binding:"required"`
		Type          string `json:"type" binding:"required"`
		UsageType     string `json:"usage_type"`
		TimeValue     int    `json:"time_value"`
		PointsValue   int    `json:"points_value"`
		UnbindQuota   int    `json:"unbind_quota"`
		ExpiresAt     string `json:"expires_at"`
		Prefix        string `json:"prefix"`
		GenerateCount int    `json:"generate_count" binding:"required,min=1,max=1000"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": agentPortalParamFormatError})
		return
	}

	if _, ok, authErr := getAuthorizedAgentApp(agent, req.AppID); authErr != nil {
		kit.Logger.Error("校验代理授权应用失败",
			zap.String("agent_id", agent.AgentID),
			zap.Error(authErr))
		c.JSON(http.StatusInternalServerError, gin.H{"error": agentPortalVerifyAppErrorMessage})
		return
	} else if !ok {
		c.JSON(http.StatusForbidden, gin.H{"error": agentPortalUnauthorizedAppOperationMessage})
		return
	}

	kit.Logger.Warn("代理批量直接制卡被拒绝",
		zap.String("agent_id", agent.AgentID),
		zap.String("app_id", req.AppID),
		zap.Int("count", req.GenerateCount))
	c.JSON(http.StatusForbidden, gin.H{"error": agentDirectCardCreationDisabledMessage})
}

// DeleteAgentCard 删除卡密
func DeleteAgentCard(c *gin.Context) {
	agent, ok := getCurrentAgent(c)
	if !ok {
		return
	}

	cardID := c.Param("id")

	if _, err := serviceProvider().AgentPortalCard().DeleteCard(c.Request.Context(), agent.AgentID, cardID); err != nil {
		if errors.Is(err, services.ErrAgentPortalCardNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "卡密不存在"})
			return
		}
		if errors.Is(err, services.ErrAgentPortalCardForbidden) {
			c.JSON(http.StatusForbidden, gin.H{"error": "无权操作此卡密"})
			return
		}
		if errors.Is(err, services.ErrAgentPortalCardImmutable) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "已使用/已绑定的卡密不能删除"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "删除卡密失败"})
		return
	}

	kit.Logger.Info("代理删除卡密",
		zap.String("agent_id", agent.AgentID),
		zap.String("card_id", cardID))

	c.JSON(http.StatusOK, gin.H{"message": "卡密已删除"})
}

// UpdateAgentCardStatus 更新卡密状态
func UpdateAgentCardStatus(c *gin.Context) {
	agent, ok := getCurrentAgent(c)
	if !ok {
		return
	}

	cardID := c.Param("id")

	var req struct {
		Status string `json:"status" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": agentPortalParamFormatError})
		return
	}

	validStatuses := map[string]bool{
		models.CardStatusUnused:   true,
		models.CardStatusDisabled: true,
		models.CardStatusExpired:  true,
	}
	if !validStatuses[req.Status] {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的状态"})
		return
	}

	card, err := serviceProvider().AgentPortalCard().UpdateCardStatus(c.Request.Context(), agent.AgentID, cardID, req.Status)
	if err != nil {
		if errors.Is(err, services.ErrAgentPortalCardNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "卡密不存在"})
			return
		}
		if errors.Is(err, services.ErrAgentPortalCardForbidden) {
			c.JSON(http.StatusForbidden, gin.H{"error": "无权操作此卡密"})
			return
		}
		if errors.Is(err, services.ErrAgentPortalCardImmutable) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "已使用/已绑定的卡密不能修改状态"})
			return
		}
		if errors.Is(err, services.ErrAgentPortalCardInvalidTransition) {
			c.JSON(http.StatusConflict, gin.H{"error": "不允许的卡密状态迁移"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "更新状态失败"})
		return
	}

	kit.Logger.Info("代理更新卡密状态",
		zap.String("agent_id", agent.AgentID),
		zap.String("card_id", cardID),
		zap.String("status", req.Status))

	c.JSON(http.StatusOK, card)
}
