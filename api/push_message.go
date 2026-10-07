package api

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// The owner's in-client messages: sends to one identity or to a filter, their records, and the
// texts of the scenes the server writes on its own.

const (
	pushAuditModule    = "push_message"
	pushLoadError      = "消息记录暂时读不到，请稍后再试"
	pushSendError      = "发送失败，请稍后再试"
	pushSendNotFound   = "这次发送不存在"
	pushCloudOffError  = "云端服务已关闭，打开后才能发消息"
	pushForbiddenError = "无权操作此应用"
)

// pushSendView is one send as the console lists it: the record, the name of the account that made
// it, the filter of a filtered send, and the row of the identity a direct send went to, when it
// still exists.
type pushSendView struct {
	models.PushSend
	// SenderName is the sending account's username; empty once that account is gone.
	SenderName string                    `json:"sender_name"`
	Status     string                    `json:"status"`
	Mode       string                    `json:"mode"`
	Target     *services.EndUserListItem `json:"target,omitempty"`
}

// pushSenderNames maps the sending accounts of a page of sends to their usernames in one query.
// An account that no longer exists maps to an empty name.
func pushSenderNames(c *gin.Context, sends []models.PushSend) (map[string]string, error) {
	names := map[string]string{}
	var ids []string
	for _, send := range sends {
		if _, seen := names[send.SenderAccountID]; !seen && send.SenderAccountID != "" {
			names[send.SenderAccountID] = ""
			ids = append(ids, send.SenderAccountID)
		}
	}
	if len(ids) == 0 {
		return names, nil
	}
	var users []models.User
	if err := serviceProvider().DB().WithContext(c.Request.Context()).Select("user_id", "username").
		Where("user_id IN ?", ids).Find(&users).Error; err != nil {
		return nil, err
	}
	for _, user := range users {
		names[user.UserID] = user.Username
	}
	return names, nil
}

func pushSendViews(c *gin.Context, appID string, sends []models.PushSend) ([]pushSendView, error) {
	var ids []string
	for _, send := range sends {
		if send.EndUserID != nil {
			ids = append(ids, *send.EndUserID)
		}
	}
	targets, err := serviceProvider().EndUserAdmin().WithContext(c.Request.Context()).ItemsByIDs(appID, ids, time.Now())
	if err != nil {
		return nil, err
	}
	senders, err := pushSenderNames(c, sends)
	if err != nil {
		return nil, err
	}
	views := make([]pushSendView, 0, len(sends))
	for _, send := range sends {
		view := pushSendView{PushSend: send, SenderName: senders[send.SenderAccountID]}
		view.Status, view.Mode, _ = services.SendFilter(&send)
		if send.EndUserID != nil {
			if target, ok := targets[*send.EndUserID]; ok {
				view.Target = &target
			}
		}
		views = append(views, view)
	}
	return views, nil
}

// GetPushSends lists one line's sends, newest first.
func GetPushSends(c *gin.Context) {
	appID := c.Query("app_id")
	if appID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请选择软件线"})
		return
	}
	if !verifyAppOwnershipByAppID(c, appID) {
		c.JSON(http.StatusForbidden, gin.H{"error": pushForbiddenError})
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	sends, total, err := serviceProvider().Push().WithContext(c.Request.Context()).ListSends(appID, page, pageSize)
	if err == nil {
		var views []pushSendView
		if views, err = pushSendViews(c, appID, sends); err == nil {
			c.JSON(http.StatusOK, gin.H{"total": total, "items": views})
			return
		}
	}
	kit.Logger.Error("list push sends failed", zap.Error(err))
	c.JSON(http.StatusInternalServerError, gin.H{"error": pushLoadError})
}

// ownedPushSend loads the send of the path and checks the caller owns its line.
func ownedPushSend(c *gin.Context) (*models.PushSend, bool) {
	send, err := serviceProvider().Push().WithContext(c.Request.Context()).GetSend(c.Param("id"))
	if errors.Is(err, services.ErrPushSendNotFound) || (err == nil && !verifyAppOwnershipByAppID(c, send.AppID)) {
		// Someone else's send answers like a missing one, so IDs cannot be probed.
		c.JSON(http.StatusNotFound, gin.H{"error": pushSendNotFound})
		return nil, false
	}
	if err != nil {
		kit.Logger.Error("load push send failed", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": pushLoadError})
		return nil, false
	}
	return send, true
}

// GetPushSend returns one send.
func GetPushSend(c *gin.Context) {
	send, ok := ownedPushSend(c)
	if !ok {
		return
	}
	views, err := pushSendViews(c, send.AppID, []models.PushSend{*send})
	if err != nil {
		kit.Logger.Error("load push send target failed", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": pushLoadError})
		return
	}
	c.JSON(http.StatusOK, views[0])
}

type pushSendRequest struct {
	AppID     string `json:"app_id" binding:"required"`
	EndUserID string `json:"end_user_id"`
	Status    string `json:"status"`
	Mode      string `json:"mode"`
	Priority  string `json:"priority"`
	Content   string `json:"content"`
}

func (r pushSendRequest) input(c *gin.Context) services.PushSendInput {
	userID, _ := getUserID(c)
	return services.PushSendInput{
		AppID: r.AppID, SenderAccountID: userID, EndUserID: r.EndUserID, Status: r.Status, Mode: r.Mode,
		Priority: r.Priority, Content: r.Content, Now: time.Now(),
	}
}

// bindPushSend reads a send or preview request and checks the caller owns its line.
func bindPushSend(c *gin.Context) (pushSendRequest, bool) {
	var req pushSendRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求格式不正确"})
		return req, false
	}
	if !verifyAppOwnershipByAppID(c, req.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": pushForbiddenError})
		return req, false
	}
	return req, true
}

// pushSkipMessage says why a message to one identity was kept back.
func pushSkipMessage(reason string) string {
	switch reason {
	case services.PushSkipFull:
		return fmt.Sprintf("这个人还有 %d 条消息没看", config.GetPushMaxPending())
	case services.PushSkipOptOut:
		return "他关了营销消息"
	case services.PushSkipCapped:
		return "他 24 小时内已经收过一条营销"
	}
	return "这条消息发不出去"
}

// writePushSendError answers the errors a send or a preview can end in.
func writePushSendError(c *gin.Context, err error) {
	switch {
	case services.PushSkipReason(err) != "":
		c.JSON(http.StatusConflict, gin.H{"error": pushSkipMessage(services.PushSkipReason(err)), "reason": services.PushSkipReason(err)})
	case errors.Is(err, services.ErrEndUserNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": endUserNotFoundError})
	case errors.Is(err, services.ErrPushContentInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("正文不能为空，最多 %d 字", config.GetPushMaxChars())})
	case errors.Is(err, services.ErrPushPriorityInvalid), errors.Is(err, services.ErrPushFilterInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求格式不正确"})
	default:
		kit.Logger.Error("push send failed", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": pushSendError})
	}
}

// PreviewPushSend says how many identities a send would reach and how many it would skip.
func PreviewPushSend(c *gin.Context) {
	req, ok := bindPushSend(c)
	if !ok {
		return
	}
	counts, err := serviceProvider().Push().WithContext(c.Request.Context()).Preview(req.input(c))
	if err != nil {
		writePushSendError(c, err)
		return
	}
	c.JSON(http.StatusOK, counts)
}

// CreatePushSend queues an owner's message and records the send. A line with its cloud
// primitives closed takes no manual sends; the server's own scene messages go on regardless.
func CreatePushSend(c *gin.Context) {
	req, ok := bindPushSend(c)
	if !ok {
		return
	}
	app, err := services.LoadTerminalApp(serviceProvider().DB().WithContext(c.Request.Context()), req.AppID)
	if err != nil {
		kit.Logger.Error("load line for push send failed", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": pushSendError})
		return
	}
	if !app.CloudEnabled {
		c.JSON(http.StatusConflict, gin.H{"error": pushCloudOffError})
		return
	}
	send, err := serviceProvider().Push().WithContext(c.Request.Context()).Send(req.input(c))
	if err != nil {
		writePushSendError(c, err)
		return
	}
	detail := fmt.Sprintf("按条件发消息，目标 %d 人，挂上 %d 条", send.TargetCount, send.QueuedCount)
	if send.EndUserID != nil {
		detail = "发消息给 " + *send.EndUserID
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID: send.AppID, Module: pushAuditModule, Action: "send", TargetID: send.SendID, Detail: detail,
	})
	views, err := pushSendViews(c, send.AppID, []models.PushSend{*send})
	if err != nil {
		c.JSON(http.StatusOK, pushSendView{PushSend: *send})
		return
	}
	c.JSON(http.StatusOK, views[0])
}

// WithdrawPushSend takes back what a send queued and nobody saw yet.
func WithdrawPushSend(c *gin.Context) {
	send, ok := ownedPushSend(c)
	if !ok {
		return
	}
	withdrawn, err := serviceProvider().Push().WithContext(c.Request.Context()).Withdraw(send.AppID, send.SendID, time.Now())
	if errors.Is(err, services.ErrPushSendNotFound) {
		c.JSON(http.StatusConflict, gin.H{"error": "这次发送已经撤回过了"})
		return
	}
	if err != nil {
		kit.Logger.Error("withdraw push send failed", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "撤回失败，请稍后再试"})
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID: send.AppID, Module: pushAuditModule, Action: "withdraw", TargetID: send.SendID,
		Detail: fmt.Sprintf("撤回发送，撤掉 %d 条", withdrawn),
	})
	c.JSON(http.StatusOK, gin.H{"withdrawn": withdrawn})
}

// GetSceneTexts returns a line's texts for the scenes the server writes on its own.
func GetSceneTexts(c *gin.Context) {
	appID := c.Query("app_id")
	if appID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请选择软件线"})
		return
	}
	if !verifyAppOwnershipByAppID(c, appID) {
		c.JSON(http.StatusForbidden, gin.H{"error": pushForbiddenError})
		return
	}
	texts, err := serviceProvider().Push().WithContext(c.Request.Context()).SceneTexts(appID)
	if err != nil {
		kit.Logger.Error("load scene texts failed", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "场景文案暂时读不到，请稍后再试"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": texts})
}

type sceneTextRequest struct {
	AppID   string `json:"app_id" binding:"required"`
	Enabled bool   `json:"enabled"`
	Content string `json:"content"`
	// Variant picks one of a scene's texts: the verdict of the appeal result, empty elsewhere.
	Variant string `json:"variant"`
}

// SaveSceneText writes a line's text for one scene; a blank body removes it.
func SaveSceneText(c *gin.Context) {
	var req sceneTextRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求格式不正确"})
		return
	}
	if !verifyAppOwnershipByAppID(c, req.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": pushForbiddenError})
		return
	}
	scene := c.Param("scene")
	text, err := serviceProvider().Push().WithContext(c.Request.Context()).SaveSceneText(req.AppID, scene, req.Variant, req.Enabled, req.Content, time.Now())
	var placeholder *services.SceneTextPlaceholderError
	switch {
	case errors.As(err, &placeholder):
		c.JSON(http.StatusBadRequest, gin.H{"error": "不认识的占位符 " + placeholder.Placeholder})
		return
	case errors.Is(err, services.ErrSceneTextEmptyOn):
		c.JSON(http.StatusBadRequest, gin.H{"error": "正文为空时开不了开关"})
		return
	case errors.Is(err, services.ErrSceneTextTooLong):
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("正文最多 %d 字", config.GetPushMaxChars())})
		return
	case errors.Is(err, services.ErrSceneUnknown):
		c.JSON(http.StatusNotFound, gin.H{"error": "没有这个场景"})
		return
	case err != nil:
		kit.Logger.Error("save scene text failed", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "保存失败，请稍后再试"})
		return
	}
	state := "关闭"
	if text.Enabled {
		state = "开启"
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID: req.AppID, Module: pushAuditModule, Action: "scene_text", TargetID: scene, Detail: "保存场景文案（" + state + "）",
	})
	c.JSON(http.StatusOK, text)
}
