package api

import (
	"errors"
	"net/http"
	"time"

	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

const storeLinkAuditModule = "store_link"

type openStoreLinkRequest struct {
	AgentID *string `json:"agent_id"`
}

// GetStoreLinks lists the current links of an owned line: the owner's first, then the agents'.
func GetStoreLinks(c *gin.Context) {
	app, ok := loadOwnedLineApp(c)
	if !ok {
		return
	}
	list, err := serviceProvider().StoreLink().List(app, time.Now())
	if !respondStoreLinkError(c, app.AppID, "读取", err) {
		return
	}
	c.JSON(http.StatusOK, list)
}

// OpenStoreLink gives an enabled agent of the owner a link on the line.
func OpenStoreLink(c *gin.Context) {
	var req openStoreLinkRequest
	if err := bindStrictJSON(c, &req); err != nil || req.AgentID == nil || *req.AgentID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请选一位游商"})
		return
	}
	app, ok := loadOwnedLineApp(c)
	if !ok {
		return
	}
	view, err := serviceProvider().StoreLink().Open(app, *req.AgentID, time.Now())
	if !respondStoreLinkError(c, app.AppID, "开", err) {
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{AppID: app.AppID, Module: storeLinkAuditModule, Action: "open_link",
		TargetID: view.StoreID, Detail: "给游商 " + view.AgentName + " 开了 " + app.Name + " 的专属链接"})
	c.JSON(http.StatusOK, view)
}

// RotateStoreLink replaces a current link of the line; the old one moves to the new with a 301.
func RotateStoreLink(c *gin.Context) {
	app, ok := loadOwnedLineApp(c)
	if !ok {
		return
	}
	view, err := serviceProvider().StoreLink().Rotate(app, c.Param("storeId"), time.Now())
	if !respondStoreLinkError(c, app.AppID, "换", err) {
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{AppID: app.AppID, Module: storeLinkAuditModule, Action: "rotate_link",
		TargetID: view.StoreID, Detail: "换了" + storeLinkOwnerWords(view.AgentName) + "在 " + app.Name + " 的专属链接"})
	c.JSON(http.StatusOK, view)
}

// RetireStoreLink takes back an agent's link on the line.
func RetireStoreLink(c *gin.Context) {
	app, ok := loadOwnedLineApp(c)
	if !ok {
		return
	}
	view, err := serviceProvider().StoreLink().Retire(app, c.Param("storeId"))
	if !respondStoreLinkError(c, app.AppID, "收回", err) {
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{AppID: app.AppID, Module: storeLinkAuditModule, Action: "retire_link",
		TargetID: view.StoreID, Detail: "收回了" + storeLinkOwnerWords(view.AgentName) + "在 " + app.Name + " 的专属链接"})
	c.JSON(http.StatusOK, gin.H{"message": "已收回"})
}

func storeLinkOwnerWords(agentName string) string {
	if agentName == "" {
		return "会长"
	}
	return "游商 " + agentName + " "
}

func respondStoreLinkError(c *gin.Context, appID, action string, err error) bool {
	switch {
	case err == nil:
		return true
	case errors.Is(err, services.ErrStoreLinkNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "专属链接不存在"})
	case errors.Is(err, services.ErrStoreLinkConflict):
		c.JSON(http.StatusConflict, gin.H{"error": "这条链接刚被改过，请刷新后再试"})
	case errors.Is(err, services.ErrStoreLinkInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": "会长的链接只能换不能收回；游商要是你名下启用中的"})
	default:
		kit.Logger.Error(action+"专属链接失败", zap.String("app_id", appID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": action + "专属链接失败，请稍后再试"})
	}
	return false
}
