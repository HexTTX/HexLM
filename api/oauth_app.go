package api

import (
	"errors"
	"net/http"

	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

var oauthIssuerLabels = map[string]string{"wechat": "微信", "qq": "QQ", "douyin": "抖音"}

// app_id and enabled are required; app_secret may be left out to keep the stored secret.
type updateOAuthAppRequest struct {
	AppID     *string `json:"app_id"`
	AppSecret *string `json:"app_secret"`
	Enabled   *bool   `json:"enabled"`
}

// GetOAuthApps lists the sign-in apps of the current owner, one entry per issuer.
func GetOAuthApps(c *gin.Context) {
	userID, _ := getUserID(c)
	apps, err := serviceProvider().OAuthApp().ListOAuthApps(userID)
	if err != nil {
		kit.Logger.Error("读取登录应用失败", zap.String("user_id", userID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "读取登录应用失败，请稍后再试"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": apps})
}

// UpdateOAuthApp creates or updates the sign-in app of one issuer.
func UpdateOAuthApp(c *gin.Context) {
	var req updateOAuthAppRequest
	if err := bindStrictJSON(c, &req); err != nil || req.AppID == nil || req.Enabled == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": linePolicyBadRequest})
		return
	}
	userID, _ := getUserID(c)
	issuer := c.Param("issuer")
	saved, err := serviceProvider().OAuthApp().SaveOAuthApp(userID, issuer, *req.AppID, req.AppSecret, *req.Enabled)
	if !respondOAuthAppError(c, userID, "保存", err) {
		return
	}
	detail := "保存登录应用: " + oauthIssuerLabels[issuer]
	if req.AppSecret != nil && *req.AppSecret != "" {
		detail += "（更换密钥）"
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{Module: "oauth_app", Action: "update", TargetID: issuer, Detail: detail})
	c.JSON(http.StatusOK, saved)
}

// DeleteOAuthApp clears the sign-in app of one issuer.
func DeleteOAuthApp(c *gin.Context) {
	userID, _ := getUserID(c)
	issuer := c.Param("issuer")
	deleted, err := serviceProvider().OAuthApp().DeleteOAuthApp(userID, issuer)
	if !respondOAuthAppError(c, userID, "清除", err) {
		return
	}
	// Clearing an issuer that had nothing leaves no audit entry.
	if deleted {
		recordSuccessfulAdminOperation(c, adminOperationAuditInput{Module: "oauth_app", Action: "delete", TargetID: issuer, Detail: "清除登录应用: " + oauthIssuerLabels[issuer]})
	}
	c.JSON(http.StatusOK, gin.H{"message": "已清除"})
}

func respondOAuthAppError(c *gin.Context, userID, action string, err error) bool {
	var invalid *services.LinePolicyValidationError
	if errors.As(err, &invalid) {
		c.JSON(http.StatusBadRequest, gin.H{"error": invalid.Message})
		return false
	}
	if err != nil {
		kit.Logger.Error(action+"登录应用失败", zap.String("user_id", userID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": action + "登录应用失败，请稍后再试"})
		return false
	}
	return true
}
