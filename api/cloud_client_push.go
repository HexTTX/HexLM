package api

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"hexmlm/database/models"
	"hexmlm/internal/kit"
	"hexmlm/internal/middleware"
	"hexmlm/internal/services"

	"github.com/gin-gonic/gin"
)

type ClientCloudPushItem struct {
	ID        string     `json:"id"`
	CreatedAt time.Time  `json:"created_at"`
	SentAt    *time.Time `json:"sent_at"`
	Title     string     `json:"title"`
	Content   string     `json:"content"`
	Data      string     `json:"data"`
	Type      string     `json:"type"`
	Read      bool       `json:"read"`
	ReadAt    *time.Time `json:"read_at"`
}

type ClientCloudPushListResponse struct {
	Total int64                 `json:"total"`
	Items []ClientCloudPushItem `json:"items"`
}

// ClientGetCloudPushes 客户端获取云推送列表
func ClientGetCloudPushes(c *gin.Context) {
	app := middleware.GetAppFromContext(c)
	user := middleware.GetUserFromContext(c)
	session := middleware.GetSessionFromContext(c)
	if app == nil || user == nil {
		kit.UserNotLogin(c)
		return
	}

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	typeFilter := strings.TrimSpace(c.Query("type"))
	unreadOnly := parseBoolQuery(c.Query("unread_only"))

	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	result, err := serviceProvider().ClientCloudPush().List(services.ClientCloudPushListInput{
		AppID:      app.AppID,
		UserID:     user.UserID,
		DeviceID:   getSessionDeviceID(session, user),
		Page:       page,
		PageSize:   pageSize,
		Type:       typeFilter,
		UnreadOnly: unreadOnly,
	})
	if err != nil {
		kit.SystemError(c)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 100,
		"data": ClientCloudPushListResponse{
			Total: result.Total,
			Items: convertClientCloudPushItems(result.Items),
		},
	})
}

// ClientReadCloudPush 客户端标记云推送已读
func ClientReadCloudPush(c *gin.Context) {
	app := middleware.GetAppFromContext(c)
	user := middleware.GetUserFromContext(c)
	session := middleware.GetSessionFromContext(c)
	if app == nil || user == nil {
		kit.UserNotLogin(c)
		return
	}

	id := strings.TrimSpace(c.Param("id"))
	if id == "" {
		kit.ParamError(c)
		return
	}

	now := time.Now()
	sessionID := ""
	if session != nil {
		sessionID = session.SessionID
	}
	result, err := serviceProvider().ClientCloudPush().MarkRead(services.ClientCloudPushReadInput{
		AppID:     app.AppID,
		UserID:    user.UserID,
		DeviceID:  getSessionDeviceID(session, user),
		SessionID: sessionID,
		PushID:    id,
		Now:       now,
	})
	if err != nil {
		if errors.Is(err, services.ErrClientCloudPushNotFound) {
			kit.NotFound(c, "推送不存在")
			return
		}
		kit.SystemError(c)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    100,
		"message": "已标记为已读",
		"data": gin.H{
			"id":      result.ID,
			"read_at": result.ReadAt,
		},
	})
}

func convertClientCloudPushItems(items []services.ClientCloudPushItem) []ClientCloudPushItem {
	result := make([]ClientCloudPushItem, 0, len(items))
	for _, item := range items {
		result = append(result, ClientCloudPushItem{
			ID:        item.ID,
			CreatedAt: item.CreatedAt,
			SentAt:    item.SentAt,
			Title:     item.Title,
			Content:   item.Content,
			Data:      item.Data,
			Type:      item.Type,
			Read:      item.Read,
			ReadAt:    item.ReadAt,
		})
	}
	return result
}

func buildCloudPushTargetCondition(userID string, deviceID string) (string, []interface{}) {
	clauses := []string{"target_type = ?"}
	args := []interface{}{"all"}

	if clause, clauseArgs := buildCloudPushCSVMatchClause("user", userID); clause != "" {
		clauses = append(clauses, clause)
		args = append(args, clauseArgs...)
	}
	if clause, clauseArgs := buildCloudPushCSVMatchClause("device", deviceID); clause != "" {
		clauses = append(clauses, clause)
		args = append(args, clauseArgs...)
	}

	return fmt.Sprintf("(%s)", strings.Join(clauses, " OR ")), args
}

func buildCloudPushCSVMatchClause(targetType string, value string) (string, []interface{}) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}

	normalizedColumn := "REPLACE(target_value, ' ', '')"
	clause := fmt.Sprintf(
		"(target_type = ? AND (%s = ? OR %s LIKE ? OR %s LIKE ? OR %s LIKE ?))",
		normalizedColumn,
		normalizedColumn,
		normalizedColumn,
		normalizedColumn,
	)

	return clause, []interface{}{
		targetType,
		value,
		value + ",%",
		"%," + value,
		"%," + value + ",%",
	}
}

func cloudPushTargetsCurrentClient(push *models.CloudPush, userID string, deviceID string) bool {
	switch push.TargetType {
	case "all":
		return true
	case "user":
		return containsTargetValue(push.TargetValue, userID)
	case "device":
		return containsTargetValue(push.TargetValue, deviceID)
	default:
		return false
	}
}

func containsTargetValue(targetValue string, expected string) bool {
	expected = strings.TrimSpace(expected)
	if expected == "" {
		return false
	}

	for _, item := range splitTargetValue(targetValue) {
		if item == expected {
			return true
		}
	}
	return false
}

func getSessionDeviceID(session *models.Session, user *models.LicenseUser) string {
	if session != nil && strings.TrimSpace(session.DeviceID) != "" {
		return strings.TrimSpace(session.DeviceID)
	}
	if user != nil {
		return strings.TrimSpace(user.DeviceID)
	}
	return ""
}

func parseBoolQuery(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}
