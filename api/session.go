package api

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
)

// SessionListResponse is one page of the session monitor.
type SessionListResponse struct {
	Total int64                   `json:"total"`
	Items []services.AdminSession `json:"items"`
}

const sessionOperationForbiddenMessage = "无权操作"

func requireSessionAppAccess(c *gin.Context, appID string) bool {
	if appID == "" || verifyAppOwnership(c, appID) {
		return true
	}
	c.JSON(http.StatusForbidden, gin.H{"error": appUnauthorizedAccessMessage})
	return false
}

// GetSessions lists the terminal sessions on the caller's lines, one row per identity.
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
		AppID:   appID,
		Status:  c.Query("status"),
		Keyword: c.Query("keyword"),
	}, page, pageSize, time.Now())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取会话列表失败"})
		return
	}
	c.JSON(http.StatusOK, SessionListResponse{Total: result.Total, Items: result.Items})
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

// KickSession ends one terminal session on a line the caller owns; the terminal is told it was
// kicked on its next request.
func KickSession(c *gin.Context) {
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
	if !sessionService.KickSession(id, now) {
		c.JSON(http.StatusNotFound, gin.H{"error": "会话不存在"})
		return
	}

	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID:    session.AppID,
		Module:   "session",
		Action:   "kick",
		TargetID: session.SessionID,
		Detail:   "踢出会话: " + session.EndUserID,
	})
	c.JSON(http.StatusOK, gin.H{"message": "已踢出"})
}
