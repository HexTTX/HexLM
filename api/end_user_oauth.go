package api

import (
	"errors"
	"net/http"
	"slices"
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// oauthIssuerNames are the issuers as the console and the operation log name them.
var oauthIssuerNames = map[string]string{
	models.OAuthIssuerWechat: "微信", models.OAuthIssuerQQ: "QQ", models.OAuthIssuerDouyin: "抖音",
}

type unbindEndUserOAuthRequest struct {
	Issuer string `json:"issuer" binding:"required"`
}

// UnbindEndUserOAuth removes one third-party key of an identity for someone who lost that
// account. The last way the identity can sign in is kept: set an account first.
func UnbindEndUserOAuth(c *gin.Context) {
	appID, endUserID, ok := ownedEndUser(c)
	if !ok {
		return
	}
	unbindEndUserOAuth(c, appID, endUserID)
}

// unbindEndUserOAuth removes the key and records the operator, whoever passed the checks before:
// the owner on the admin console or a granted agent on the portal. Sessions and devices stay; the
// owner ends them on the devices tab if needed.
func unbindEndUserOAuth(c *gin.Context, appID, endUserID string) {
	var req unbindEndUserOAuthRequest
	if err := c.ShouldBindJSON(&req); err != nil || !slices.Contains(services.OAuthIssuers, req.Issuer) {
		c.JSON(http.StatusBadRequest, gin.H{"error": endUserInputError})
		return
	}
	err := serviceProvider().Identity().WithContext(c.Request.Context()).UnbindOAuth(appID, endUserID, req.Issuer)
	switch {
	case errors.Is(err, services.ErrOAuthBindingNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "这个用户没有绑定" + oauthIssuerNames[req.Issuer]})
		return
	case errors.Is(err, services.ErrOAuthLastKey):
		c.JSON(http.StatusConflict, gin.H{"error": "这是他唯一的登录方式，先设置账密再解绑"})
		return
	case errors.Is(err, services.ErrEndUserNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": endUserNotFoundError})
		return
	case err != nil:
		kit.Logger.Error("unbind end user oauth failed", zap.String("end_user_id", endUserID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": endUserOperationError})
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID: appID, Module: endUserAuditModule, Action: "unbind_oauth", TargetID: endUserID, Detail: "解绑第三方 " + oauthIssuerNames[req.Issuer],
	})
	c.JSON(http.StatusOK, gin.H{"message": "已解绑" + oauthIssuerNames[req.Issuer]})
}

type setEndUserAccountRequest struct {
	UserName string `json:"user_name" binding:"required"`
	Password string `json:"password" binding:"required"`
}

// SetEndUserAccount gives a pure third-party identity a user name and a password, so someone who
// lost the account they signed up with can sign in and bind a new one.
func SetEndUserAccount(c *gin.Context) {
	appID, endUserID, ok := ownedEndUser(c)
	if !ok {
		return
	}
	setEndUserAccount(c, appID, endUserID)
}

// setEndUserAccount sets the account and records the operator, like resetEndUserPassword.
func setEndUserAccount(c *gin.Context, appID, endUserID string) {
	var req setEndUserAccountRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": endUserInputError})
		return
	}
	err := serviceProvider().Identity().WithContext(c.Request.Context()).SetAccount(appID, endUserID, req.UserName, req.Password, time.Now())
	switch {
	case errors.Is(err, services.ErrAccountNotApplicable):
		c.JSON(http.StatusConflict, gin.H{"error": "只有纯第三方登录的用户可以设置账密"})
		return
	case errors.Is(err, services.ErrAccountLoginClosed):
		c.JSON(http.StatusConflict, gin.H{"error": "这条线没开账密登录"})
		return
	case errors.Is(err, services.ErrEndUserNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": endUserNotFoundError})
		return
	case errors.Is(err, services.ErrCredentialIncomplete):
		c.JSON(http.StatusBadRequest, gin.H{"error": "请填写用户名"})
		return
	case err != nil:
		writeEndUserCredentialError(c, err)
		return
	}
	recordSuccessfulAdminOperation(c, adminOperationAuditInput{
		AppID: appID, Module: endUserAuditModule, Action: "set_account", TargetID: endUserID, Detail: "设置账密",
	})
	c.JSON(http.StatusOK, gin.H{"message": "账密已设置"})
}

// UnbindAgentEndUserOAuth removes a third-party key of a customer the agent brought; it needs
// OAuthUnbind. The operation log names the agent as the operator.
func UnbindAgentEndUserOAuth(c *gin.Context) {
	if !requireAgentGrant(c, models.AgentGrantOAuthUnbind) {
		return
	}
	_, appID, endUserID, ok := agentCustomer(c)
	if !ok {
		return
	}
	unbindEndUserOAuth(c, appID, endUserID)
}

// SetAgentEndUserAccount sets an account on a pure third-party customer the agent brought; it
// needs UserPwdReset, like a password reset. The operation log names the agent as the operator.
func SetAgentEndUserAccount(c *gin.Context) {
	if !requireAgentGrant(c, models.AgentGrantUserPwdReset) {
		return
	}
	_, appID, endUserID, ok := agentCustomer(c)
	if !ok {
		return
	}
	setEndUserAccount(c, appID, endUserID)
}
