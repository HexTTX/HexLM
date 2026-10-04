package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// Outbound events (FD 37): each of the owner's lines may point one endpoint of its own systems at
// HexLM; the console sets it, tests it and reads what was delivered to it.

// ownedLines returns the lines of the signed-in account in the order the console lists them.
func ownedLines(c *gin.Context) ([]models.App, bool) {
	userID, _ := getUserID(c)
	apps, err := serviceProvider().AdminApp().ListAppsForUser(userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": appQueryFailedMessage})
		return nil, false
	}
	return apps, true
}

func lineIDs(apps []models.App) []string {
	ids := make([]string, 0, len(apps))
	for _, app := range apps {
		ids = append(ids, app.AppID)
	}
	return ids
}

// ownedPathLine checks the caller owns the line in the path; another owner's line answers 403.
func ownedPathLine(c *gin.Context) (string, bool) {
	appID := strings.TrimSpace(c.Param("appId"))
	if appID == "" || !verifyAppOwnershipByAppID(c, appID) {
		c.JSON(http.StatusForbidden, gin.H{"error": endUserAppAccessError})
		return "", false
	}
	return appID, true
}

func respondWebhookEventError(c *gin.Context, action string, err error) bool {
	switch {
	case err == nil:
		return true
	case errors.Is(err, services.ErrWebhookEndpointInvalid), errors.Is(err, services.ErrWebhookEventsInvalid):
		message := err.Error()
		if _, reason, ok := strings.Cut(message, ": "); ok {
			message = reason
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": message})
	case errors.Is(err, services.ErrWebhookConfigNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "这条线还没有配置接收地址"})
	case errors.Is(err, services.ErrWebhookDeliveryNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "这条投递记录不存在或已清理"})
	case errors.Is(err, services.ErrWebhookDeliveryNotDead):
		c.JSON(http.StatusConflict, gin.H{"error": "只有死信能重投"})
	default:
		kit.Logger.Error(action+"失败", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": action + "失败，请稍后再试"})
	}
	return false
}

// GetWebhookLines lists the owner's lines with their event endpoints.
func GetWebhookLines(c *gin.Context) {
	apps, ok := ownedLines(c)
	if !ok {
		return
	}
	lines, err := serviceProvider().WebhookEvents().Lines(apps, time.Now())
	if !respondWebhookEventError(c, "读取网络钩子", err) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"lines": lines, "event_types": models.EventTypes})
}

type webhookConfigRequest struct {
	EndpointURL string   `json:"endpoint_url"`
	Events      []string `json:"events"`
	Enabled     *bool    `json:"enabled"`
}

// SaveWebhookConfig makes or changes a line's endpoint; making one answers its signing secret once.
func SaveWebhookConfig(c *gin.Context) {
	appID, ok := ownedPathLine(c)
	if !ok {
		return
	}
	var req webhookConfigRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}
	enabled := req.Enabled == nil || *req.Enabled
	view, secret, err := serviceProvider().WebhookEvents().SaveConfig(appID, services.WebhookConfigInput{
		EndpointURL: req.EndpointURL, Events: req.Events, Enabled: enabled,
	}, time.Now())
	if !respondWebhookEventError(c, "保存网络钩子", err) {
		return
	}
	detail := "更新网络钩子：" + view.EndpointURL
	if secret != "" {
		detail = "配置网络钩子：" + view.EndpointURL
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{AppID: appID, Module: "webhook", Action: "save", TargetID: appID, Detail: detail})
	body := gin.H{"config": view}
	if secret != "" {
		body["signing_secret"] = secret
	}
	c.JSON(http.StatusOK, body)
}

// RotateWebhookSecret draws a new signing secret for a line's endpoint and answers it once.
func RotateWebhookSecret(c *gin.Context) {
	appID, ok := ownedPathLine(c)
	if !ok {
		return
	}
	secret, err := serviceProvider().WebhookEvents().RotateSecret(appID, time.Now())
	if !respondWebhookEventError(c, "重置验签密钥", err) {
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{AppID: appID, Module: "webhook", Action: "rotate_secret", TargetID: appID, Detail: "重置网络钩子的验签密钥"})
	c.JSON(http.StatusOK, gin.H{"signing_secret": secret})
}

// TestWebhookConfig posts one made-up event to a line's endpoint and answers what came back.
func TestWebhookConfig(c *gin.Context) {
	appID, ok := ownedPathLine(c)
	if !ok {
		return
	}
	var req struct {
		EventType string `json:"event_type"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}
	result, err := serviceProvider().WebhookEvents().SendTest(c.Request.Context(), appID, req.EventType, time.Now())
	if !respondWebhookEventError(c, "发送测试事件", err) {
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{AppID: appID, Module: "webhook", Action: "test", TargetID: appID,
		Detail: fmt.Sprintf("发送测试事件 %s", req.EventType)})
	c.JSON(http.StatusOK, result)
}

// DeleteWebhookConfig removes a line's endpoint; its waiting events go with it.
func DeleteWebhookConfig(c *gin.Context) {
	appID, ok := ownedPathLine(c)
	if !ok {
		return
	}
	dropped, err := serviceProvider().WebhookEvents().DeleteConfig(appID)
	if !respondWebhookEventError(c, "删除网络钩子", err) {
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{AppID: appID, Module: "webhook", Action: "delete", TargetID: appID,
		Detail: fmt.Sprintf("删除网络钩子，作废待投递 %d 条", dropped)})
	c.JSON(http.StatusOK, gin.H{"dropped": dropped})
}

// GetWebhookDeliveries lists the events of the owner's lines, newest first, a page at a time.
func GetWebhookDeliveries(c *gin.Context) {
	apps, ok := ownedLines(c)
	if !ok {
		return
	}
	ids := lineIDs(apps)
	if appID := strings.TrimSpace(c.Query("app_id")); appID != "" {
		if !containsString(ids, appID) {
			c.JSON(http.StatusForbidden, gin.H{"error": endUserAppAccessError})
			return
		}
		ids = []string{appID}
	}
	items, next, err := serviceProvider().WebhookEvents().Deliveries(services.WebhookDeliveryFilter{
		AppIDs: ids, EventType: c.Query("event_type"), Status: c.Query("status"), Query: c.Query("q"), Cursor: c.Query("cursor"),
	})
	if !respondWebhookEventError(c, "读取投递记录", err) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "next_cursor": next})
}

// GetWebhookDelivery reads one event of the owner's lines with its payload.
func GetWebhookDelivery(c *gin.Context) {
	apps, ok := ownedLines(c)
	if !ok {
		return
	}
	item, err := serviceProvider().WebhookEvents().Delivery(lineIDs(apps), c.Param("eventId"))
	if !respondWebhookEventError(c, "读取投递记录", err) {
		return
	}
	c.JSON(http.StatusOK, item)
}

// RedeliverWebhookEvent puts a dead event back to go at once.
func RedeliverWebhookEvent(c *gin.Context) {
	apps, ok := ownedLines(c)
	if !ok {
		return
	}
	item, err := serviceProvider().WebhookEvents().Redeliver(lineIDs(apps), c.Param("eventId"))
	if !respondWebhookEventError(c, "重投事件", err) {
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{AppID: item.AppID, Module: "webhook", Action: "redeliver", TargetID: item.EventID,
		Detail: "重投死信 " + item.EventID})
	c.JSON(http.StatusOK, item)
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
