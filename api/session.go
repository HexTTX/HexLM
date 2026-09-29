package api

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"hexlm/internal/kit"
	"hexlm/internal/services"
	"hexlm/internal/termsession"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// SessionListResponse is one page of the session monitor. Total counts the sessions and
// OnlineUsers the identities with a live heartbeat, both over the whole filtered list.
type SessionListResponse struct {
	Total       int64                   `json:"total"`
	OnlineUsers int64                   `json:"online_users"`
	Items       []services.AdminSession `json:"items"`
}

const sessionOperationForbiddenMessage = "无权操作"

func requireSessionAppAccess(c *gin.Context, appID string) bool {
	if appID == "" || verifyAppOwnership(c, appID) {
		return true
	}
	c.JSON(http.StatusForbidden, gin.H{"error": appUnauthorizedAccessMessage})
	return false
}

// GetSessions lists the terminal sessions on the caller's lines, one row per session.
func GetSessions(c *gin.Context) {
	appID := c.Query("app_id")
	page, pageSize, err := parseSessionPagination(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	if !requireSessionAppAccess(c, appID) {
		return
	}

	userID, _ := getUserID(c)
	result, err := serviceProvider().Session().ListAdminSessions(userID, services.AdminSessionFilters{
		AppID:     appID,
		VersionID: c.Query("version_id"),
		Keyword:   c.Query("keyword"),
	}, page, pageSize, time.Now())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取会话列表失败"})
		return
	}
	c.JSON(http.StatusOK, SessionListResponse{Total: result.Total, OnlineUsers: result.OnlineUsers, Items: result.Items})
}

func parseSessionPagination(c *gin.Context) (int, int, error) {
	page, err := strconv.Atoi(c.DefaultQuery("page", "1"))
	if err != nil {
		return 0, 0, errors.New("page 参数错误")
	}
	pageSize, err := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if err != nil {
		return 0, 0, errors.New("page_size 参数错误")
	}
	return page, pageSize, nil
}

// DisconnectSession disconnects the device a session runs on, on a line the caller owns: the
// session ends and its device chain is revoked, so that device has to sign in again. The
// identity's other devices keep their sessions.
func DisconnectSession(c *gin.Context) {
	id := c.Param("id")
	now := time.Now()
	sessionService := serviceProvider().Session()
	session, err := sessionService.GetSession(id, now)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "会话不存在"})
		return
	}
	if !verifyAppOwnershipByAppID(c, session.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": sessionOperationForbiddenMessage})
		return
	}
	if _, err := sessionService.DisconnectSession(id, now); err != nil {
		if errors.Is(err, termsession.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "会话不存在"})
			return
		}
		kit.Logger.Error("disconnect session failed", zap.String("session_id", id), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "断开失败"})
		return
	}

	device := session.DeviceInfo
	if device == "" {
		device = "未上报设备"
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    session.AppID,
		Module:   "session",
		Action:   "disconnect",
		TargetID: session.EndUserID,
		Detail:   "断开设备: " + device + "，会话 " + session.SessionID,
	})
	c.JSON(http.StatusOK, gin.H{"message": "已断开"})
}
