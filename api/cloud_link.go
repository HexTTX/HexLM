package api

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

const (
	linkHostAuditModule = "link_host"
	linkHostNotFound    = "直链不存在"
)

// linkHostView is one hosted link as the console shows it.
type linkHostView struct {
	EntryID      string    `json:"entry_id"`
	Key          string    `json:"key"`
	TargetURL    string    `json:"target_url"`
	RequiredFeat string    `json:"required_feat"`
	Note         string    `json:"note"`
	UpdatedAt    time.Time `json:"updated_at"`
}

func newLinkHostView(row *models.LinkHostEntry) linkHostView {
	return linkHostView{EntryID: row.EntryID, Key: row.Key, TargetURL: row.TargetURL, RequiredFeat: row.RequiredFeat, Note: row.Note, UpdatedAt: row.UpdatedAt}
}

// GetCloudLinks lists the hosted links of a line with the bounds the editor shows.
func GetCloudLinks(c *gin.Context) {
	appID, ok := ownedLineQuery(c)
	if !ok {
		return
	}
	rows, err := cloudVarService(c).Links(appID)
	if err != nil {
		writeCloudLinkError(c, err)
		return
	}
	views := make([]linkHostView, 0, len(rows))
	for i := range rows {
		views = append(views, newLinkHostView(&rows[i]))
	}
	limits := config.GetLinkHostLimits()
	c.JSON(http.StatusOK, gin.H{
		"items": views, "max_entries": limits.MaxEntries, "max_url_chars": limits.MaxURLChars,
		"max_key_chars": config.GetCloudVarLimits().MaxKeyChars, "max_note_chars": services.CloudNoteMaxChars,
	})
}

type cloudLinkRequest struct {
	AppID        string `json:"app_id"`
	Key          string `json:"key"`
	TargetURL    string `json:"target_url"`
	RequiredFeat string `json:"required_feat"`
	Note         string `json:"note"`
}

func (r cloudLinkRequest) input() services.LinkInput {
	return services.LinkInput{Key: r.Key, TargetURL: r.TargetURL, RequiredFeat: r.RequiredFeat, Note: r.Note}
}

// CreateCloudLink adds a hosted link.
func CreateCloudLink(c *gin.Context) {
	var req cloudLinkRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求格式不正确"})
		return
	}
	if !verifyAppOwnershipByAppID(c, req.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": endUserAppAccessError})
		return
	}
	row, err := cloudVarService(c).CreateLink(req.AppID, req.input(), time.Now())
	if err != nil {
		writeCloudLinkError(c, err)
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID: row.AppID, Module: linkHostAuditModule, Action: "create", TargetID: row.EntryID, Detail: "新建直链 " + row.Key,
	})
	c.JSON(http.StatusCreated, newLinkHostView(row))
}

// ownedCloudLink loads the link in the path; another owner's link answers like a missing one.
func ownedCloudLink(c *gin.Context) (*models.LinkHostEntry, bool) {
	row, err := cloudVarService(c).Link(c.Param("id"))
	if err != nil && !errors.Is(err, services.ErrLinkNotFound) {
		writeCloudLinkError(c, err)
		return nil, false
	}
	if err != nil || !verifyAppOwnershipByAppID(c, row.AppID) {
		c.JSON(http.StatusNotFound, gin.H{"error": linkHostNotFound})
		return nil, false
	}
	return row, true
}

// UpdateCloudLink changes the address, the lock and the note of a hosted link; the key cannot change.
func UpdateCloudLink(c *gin.Context) {
	row, ok := ownedCloudLink(c)
	if !ok {
		return
	}
	var req cloudLinkRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求格式不正确"})
		return
	}
	updated, err := cloudVarService(c).UpdateLink(row.AppID, row.EntryID, req.input(), time.Now())
	if err != nil {
		writeCloudLinkError(c, err)
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID: updated.AppID, Module: linkHostAuditModule, Action: "update", TargetID: updated.EntryID, Detail: "修改直链 " + updated.Key,
	})
	c.JSON(http.StatusOK, newLinkHostView(updated))
}

// DeleteCloudLink removes a hosted link.
func DeleteCloudLink(c *gin.Context) {
	row, ok := ownedCloudLink(c)
	if !ok {
		return
	}
	deleted, err := cloudVarService(c).DeleteLink(row.AppID, row.EntryID)
	if err != nil {
		writeCloudLinkError(c, err)
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID: deleted.AppID, Module: linkHostAuditModule, Action: "delete", TargetID: deleted.EntryID, Detail: "删除直链 " + deleted.Key,
	})
	c.JSON(http.StatusOK, gin.H{"message": "已删除"})
}

func writeCloudLinkError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, services.ErrCloudKeyInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("键名只能用字母、数字与 . _ -，最多 %d 个字符", config.GetCloudVarLimits().MaxKeyChars)})
	case errors.Is(err, services.ErrLinkURLInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("链接要是完整的 http 或 https 地址，最多 %d 个字符", config.GetLinkHostLimits().MaxURLChars)})
	case errors.Is(err, services.ErrCloudNoteTooLong):
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("备注最多 %d 个字符", services.CloudNoteMaxChars)})
	case errors.Is(err, services.ErrCloudFeatureUnknown):
		c.JSON(http.StatusBadRequest, gin.H{"error": "这条线没有这个功能码"})
	case errors.Is(err, services.ErrLinkKeyTaken):
		c.JSON(http.StatusConflict, gin.H{"error": "这个键名已经有了"})
	case errors.Is(err, services.ErrCloudQuotaFull):
		c.JSON(http.StatusConflict, gin.H{"error": fmt.Sprintf("直链已满 %d 条", config.GetLinkHostLimits().MaxEntries)})
	case errors.Is(err, services.ErrLinkNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": linkHostNotFound})
	default:
		kit.Logger.Error("hosted link operation failed", zap.String("path", c.FullPath()), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "直链托管暂时不可用，请稍后重试"})
	}
}
