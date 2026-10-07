package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/funcsts"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

const (
	// The old sandbox wrote under this module too, so its rows keep their label.
	funcAuditModule = "cloud_function"
	funcNotFound    = "函数不存在"
)

func funcService(c *gin.Context) *services.FuncService {
	return serviceProvider().Functions().WithContext(c.Request.Context())
}

// GetCloudFunctions returns the line's cloud vendor account and its functions.
func GetCloudFunctions(c *gin.Context) {
	appID, ok := ownedLineQuery(c)
	if !ok {
		return
	}
	overview, err := funcService(c).Overview(appID)
	if err != nil {
		writeFuncError(c, err)
		return
	}
	c.JSON(http.StatusOK, overview)
}

type funcAccountRequest struct {
	AppID     string `json:"app_id"`
	KeyID     string `json:"key_id"`
	KeySecret string `json:"key_secret"`
	RoleArn   string `json:"role_arn"`
}

// ownedLineBody checks the caller owns the line the request names.
func ownedLineBody(c *gin.Context, appID string) bool {
	if strings.TrimSpace(appID) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请选择软件线"})
		return false
	}
	if !verifyAppOwnershipByAppID(c, appID) {
		c.JSON(http.StatusForbidden, gin.H{"error": endUserAppAccessError})
		return false
	}
	return true
}

// SaveCloudFunctionAccount sets the line's Aliyun account; an empty secret keeps the saved one.
func SaveCloudFunctionAccount(c *gin.Context) {
	var req funcAccountRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求格式不正确"})
		return
	}
	if !ownedLineBody(c, req.AppID) {
		return
	}
	userID, _ := getUserID(c)
	view, err := funcService(c).SaveAccount(req.AppID, services.FuncAccountInput{KeyID: req.KeyID, Secret: req.KeySecret, RoleArn: req.RoleArn}, userID, time.Now())
	if err != nil {
		writeFuncError(c, err)
		return
	}
	detail := "保存阿里云账号 " + view.KeyIDMasked
	if strings.TrimSpace(req.KeySecret) != "" {
		detail += "，密钥已更换"
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{AppID: req.AppID, Module: funcAuditModule, Action: "account_save", TargetID: req.AppID, Detail: detail})
	c.JSON(http.StatusOK, view)
}

type funcRotateRequest struct {
	AppID     string `json:"app_id"`
	KeySecret string `json:"key_secret"`
}

// RotateCloudFunctionSecret replaces only the account's secret.
func RotateCloudFunctionSecret(c *gin.Context) {
	var req funcRotateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求格式不正确"})
		return
	}
	if !ownedLineBody(c, req.AppID) {
		return
	}
	userID, _ := getUserID(c)
	view, err := funcService(c).RotateSecret(req.AppID, req.KeySecret, userID, time.Now())
	if err != nil {
		writeFuncError(c, err)
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{AppID: req.AppID, Module: funcAuditModule, Action: "account_rotate", TargetID: req.AppID, Detail: "阿里云账号密钥已更换"})
	c.JSON(http.StatusOK, view)
}

type funcTestRequest struct {
	AppID string `json:"app_id"`
}

// TestCloudFunctionAccount trades the account once and says how it went: when the credential
// would have expired, or the code and message Aliyun refused with.
func TestCloudFunctionAccount(c *gin.Context) {
	var req funcTestRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求格式不正确"})
		return
	}
	if !ownedLineBody(c, req.AppID) {
		return
	}
	expires, err := funcService(c).TestAccount(c.Request.Context(), req.AppID)
	var refused *funcsts.RefusedError
	switch {
	case errors.As(err, &refused):
		c.JSON(http.StatusOK, gin.H{"ok": false, "error_code": refused.Code, "message": refused.Message})
	case errors.Is(err, services.ErrFuncUnreachable):
		c.JSON(http.StatusOK, gin.H{"ok": false, "error_code": "Unreachable", "message": "连不上阿里云 STS，请稍后再试"})
	case err != nil:
		writeFuncError(c, err)
	default:
		c.JSON(http.StatusOK, gin.H{"ok": true, "expires_at": expires})
	}
}

type funcRequest struct {
	AppID        string `json:"app_id"`
	FunctionID   string `json:"function_id"`
	Region       string `json:"region"`
	FunctionName string `json:"function_name"`
	RequiredFeat string `json:"required_feat"`
}

func (r funcRequest) input() services.FuncInput {
	return services.FuncInput{FunctionID: r.FunctionID, Region: r.Region, FunctionName: r.FunctionName, RequiredFeat: r.RequiredFeat}
}

// CreateCloudFunction adds a function under the line's account.
func CreateCloudFunction(c *gin.Context) {
	var req funcRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求格式不正确"})
		return
	}
	if !ownedLineBody(c, req.AppID) {
		return
	}
	row, err := funcService(c).CreateFunction(req.AppID, req.input(), time.Now())
	if err != nil {
		writeFuncError(c, err)
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{AppID: row.AppID, Module: funcAuditModule, Action: "create", TargetID: row.ID, Detail: "添加函数 " + row.FunctionID})
	c.JSON(http.StatusCreated, row)
}

// ownedFunction loads the function in the path and checks the caller owns its line; another
// owner's function answers like a missing one.
func ownedFunction(c *gin.Context) (*models.FuncCredential, bool) {
	row, err := funcService(c).FunctionByID(c.Param("id"))
	if err != nil && !errors.Is(err, services.ErrFuncNotFound) {
		writeFuncError(c, err)
		return nil, false
	}
	if err != nil || !verifyAppOwnershipByAppID(c, row.AppID) {
		c.JSON(http.StatusNotFound, gin.H{"error": funcNotFound})
		return nil, false
	}
	return row, true
}

// UpdateCloudFunction changes where a function is and its lock; its identifier stays.
func UpdateCloudFunction(c *gin.Context) {
	row, ok := ownedFunction(c)
	if !ok {
		return
	}
	var req funcRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求格式不正确"})
		return
	}
	updated, err := funcService(c).UpdateFunction(row.AppID, row.ID, req.input(), time.Now())
	if err != nil {
		writeFuncError(c, err)
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{AppID: updated.AppID, Module: funcAuditModule, Action: "update", TargetID: updated.ID, Detail: "修改函数 " + updated.FunctionID})
	c.JSON(http.StatusOK, updated)
}

// DeleteCloudFunction removes a function.
func DeleteCloudFunction(c *gin.Context) {
	row, ok := ownedFunction(c)
	if !ok {
		return
	}
	deleted, err := funcService(c).DeleteFunction(row.AppID, row.ID)
	if err != nil {
		writeFuncError(c, err)
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{AppID: deleted.AppID, Module: funcAuditModule, Action: "delete", TargetID: deleted.ID, Detail: "删除函数 " + deleted.FunctionID})
	c.JSON(http.StatusOK, gin.H{"message": "已删除"})
}

func writeFuncError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, services.ErrFuncAccountInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": "AccessKey ID 只收字母与数字，角色 ARN 形如 acs:ram::账号 ID:role/名字，密钥不能有空格"})
	case errors.Is(err, services.ErrFuncInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": "函数标识只收字母、数字、下划线与连字符；地域形如 cn-hangzhou；函数名以字母或下划线开头"})
	case errors.Is(err, services.ErrCloudFeatureUnknown):
		c.JSON(http.StatusBadRequest, gin.H{"error": "这条线没有这个功能码"})
	case errors.Is(err, services.ErrFuncAccountMissing):
		c.JSON(http.StatusConflict, gin.H{"error": "先配阿里云账号"})
	case errors.Is(err, services.ErrFuncIDTaken):
		c.JSON(http.StatusConflict, gin.H{"error": "这个函数标识已经有了"})
	case errors.Is(err, services.ErrFuncLimit):
		c.JSON(http.StatusConflict, gin.H{"error": fmt.Sprintf("函数已满 %d 个", config.GetFuncMaxFunctions())})
	case errors.Is(err, services.ErrFuncNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": funcNotFound})
	default:
		kit.Logger.Error("cloud function operation failed", zap.String("path", c.FullPath()), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "云端函数暂时不可用，请稍后重试"})
	}
}
