package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

const (
	cloudVarAuditModule = "cloud_var"
	cloudVarNotFound    = "配置不存在"
)

// cloudVarView is one line key as the console shows it.
type cloudVarView struct {
	EntryID      string    `json:"entry_id"`
	Key          string    `json:"key"`
	Value        string    `json:"value"`
	RequiredFeat string    `json:"required_feat"`
	Note         string    `json:"note"`
	UpdatedAt    time.Time `json:"updated_at"`
}

func newCloudVarView(row *models.CloudVarEntry) cloudVarView {
	return cloudVarView{EntryID: row.EntryID, Key: row.Key, Value: row.Value, RequiredFeat: row.RequiredFeat, Note: row.Note, UpdatedAt: row.UpdatedAt}
}

func cloudVarService(c *gin.Context) *services.CloudPrimitiveService {
	return serviceProvider().CloudPrimitive().WithContext(c.Request.Context())
}

// ownedLineQuery reads app_id from the query and checks the caller owns that line.
func ownedLineQuery(c *gin.Context) (string, bool) {
	appID := strings.TrimSpace(c.Query("app_id"))
	if appID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请选择软件线"})
		return "", false
	}
	if !verifyAppOwnershipByAppID(c, appID) {
		c.JSON(http.StatusForbidden, gin.H{"error": endUserAppAccessError})
		return "", false
	}
	return appID, true
}

// GetCloudVars lists the line keys of a line with the bounds the editor shows.
func GetCloudVars(c *gin.Context) {
	appID, ok := ownedLineQuery(c)
	if !ok {
		return
	}
	rows, err := cloudVarService(c).LineVars(appID)
	if err != nil {
		writeCloudVarError(c, err)
		return
	}
	views := make([]cloudVarView, 0, len(rows))
	for i := range rows {
		views = append(views, newCloudVarView(&rows[i]))
	}
	limits := config.GetCloudVarLimits()
	c.JSON(http.StatusOK, gin.H{
		"items": views, "max_keys": limits.MaxLineKeys, "max_value_bytes": limits.MaxLineValueBytes,
		"max_key_chars": limits.MaxKeyChars, "max_note_chars": services.CloudVarNoteMaxChars,
	})
}

// GetCloudVarUserKeys tells how many identities stored a user key that a new line key would
// shadow; only the count is told.
func GetCloudVarUserKeys(c *gin.Context) {
	appID, ok := ownedLineQuery(c)
	if !ok {
		return
	}
	count, err := cloudVarService(c).UserKeyCount(appID, c.Query("key"))
	if err != nil {
		writeCloudVarError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"count": count})
}

type cloudVarRequest struct {
	AppID        string `json:"app_id"`
	Key          string `json:"key"`
	Value        string `json:"value"`
	RequiredFeat string `json:"required_feat"`
	Note         string `json:"note"`
}

func (r cloudVarRequest) input() services.LineVarInput {
	return services.LineVarInput{Key: r.Key, Value: r.Value, RequiredFeat: r.RequiredFeat, Note: r.Note}
}

// CreateCloudVar adds a line key.
func CreateCloudVar(c *gin.Context) {
	var req cloudVarRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求格式不正确"})
		return
	}
	if !verifyAppOwnershipByAppID(c, req.AppID) {
		c.JSON(http.StatusForbidden, gin.H{"error": endUserAppAccessError})
		return
	}
	row, err := cloudVarService(c).CreateLineVar(req.AppID, req.input(), time.Now())
	if err != nil {
		writeCloudVarError(c, err)
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID: row.AppID, Module: cloudVarAuditModule, Action: "create", TargetID: row.EntryID, Detail: "新建配置 " + row.Key,
	})
	c.JSON(http.StatusCreated, newCloudVarView(row))
}

// ownedCloudVar loads the line key in the path and checks the caller owns its line; another
// owner's key answers like a missing one.
func ownedCloudVar(c *gin.Context) (*models.CloudVarEntry, bool) {
	row, err := cloudVarService(c).LineVar(c.Param("id"))
	if err != nil && !errors.Is(err, services.ErrCloudVarNotFound) {
		writeCloudVarError(c, err)
		return nil, false
	}
	if err != nil || !verifyAppOwnershipByAppID(c, row.AppID) {
		c.JSON(http.StatusNotFound, gin.H{"error": cloudVarNotFound})
		return nil, false
	}
	return row, true
}

// UpdateCloudVar changes the value, the lock and the note of a line key; the key cannot change.
func UpdateCloudVar(c *gin.Context) {
	row, ok := ownedCloudVar(c)
	if !ok {
		return
	}
	var req cloudVarRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求格式不正确"})
		return
	}
	updated, err := cloudVarService(c).UpdateLineVar(row.AppID, row.EntryID, req.input(), time.Now())
	if err != nil {
		writeCloudVarError(c, err)
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID: updated.AppID, Module: cloudVarAuditModule, Action: "update", TargetID: updated.EntryID, Detail: "修改配置 " + updated.Key,
	})
	c.JSON(http.StatusOK, newCloudVarView(updated))
}

// DeleteCloudVar removes a line key.
func DeleteCloudVar(c *gin.Context) {
	row, ok := ownedCloudVar(c)
	if !ok {
		return
	}
	deleted, err := cloudVarService(c).DeleteLineVar(row.AppID, row.EntryID)
	if err != nil {
		writeCloudVarError(c, err)
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID: deleted.AppID, Module: cloudVarAuditModule, Action: "delete", TargetID: deleted.EntryID, Detail: "删除配置 " + deleted.Key,
	})
	c.JSON(http.StatusOK, gin.H{"message": "已删除"})
}

func writeCloudVarError(c *gin.Context, err error) {
	limits := config.GetCloudVarLimits()
	switch {
	case errors.Is(err, services.ErrCloudKeyInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("键名只能用字母、数字与 . _ -，最多 %d 个字符", limits.MaxKeyChars)})
	case errors.Is(err, services.ErrCloudDataTooLarge):
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("值最多 %d 字节", limits.MaxLineValueBytes)})
	case errors.Is(err, services.ErrCloudVarNoteTooLong):
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("备注最多 %d 个字符", services.CloudVarNoteMaxChars)})
	case errors.Is(err, services.ErrCloudVarFeatureUnknown):
		c.JSON(http.StatusBadRequest, gin.H{"error": "这条线没有这个功能码"})
	case errors.Is(err, services.ErrCloudVarKeyTaken):
		c.JSON(http.StatusConflict, gin.H{"error": "这个键名已经有了"})
	case errors.Is(err, services.ErrCloudQuotaFull):
		c.JSON(http.StatusConflict, gin.H{"error": fmt.Sprintf("配置已满 %d 个", limits.MaxLineKeys)})
	case errors.Is(err, services.ErrCloudVarNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": cloudVarNotFound})
	default:
		kit.Logger.Error("cloud variable operation failed", zap.String("path", c.FullPath()), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "动态配置暂时不可用，请稍后重试"})
	}
}
