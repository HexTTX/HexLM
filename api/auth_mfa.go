package api

import (
	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/services"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type verifyLoginMFARequest struct {
	MFAToken string `json:"mfa_token" binding:"required"`
	Code     string `json:"code" binding:"required"`
}

type enableTOTPRequest struct {
	Code string `json:"code" binding:"required"`
}

type confirmMFASensitiveRequest struct {
	Password string `json:"password"`
	Code     string `json:"code"`
}

type passkeyLoginOptionsRequest struct {
	Username string `json:"username"`
}

func consolePrincipalFromLoginResult(result *services.LoginResult) services.MFAPrincipal {
	principalType := models.ConsoleMFAPrincipalUser
	if result.IsAgent {
		principalType = models.ConsoleMFAPrincipalAgent
	}
	return services.MFAPrincipal{
		Type:        principalType,
		ID:          result.UserID,
		Username:    result.Username,
		DisplayName: result.Username,
	}
}

func resolveCurrentConsolePrincipal(c *gin.Context) (services.MFAPrincipal, bool) {
	tokenString := c.GetHeader("Authorization")
	if len(tokenString) > len(authBearerPrefix) && tokenString[:len(authBearerPrefix)] == authBearerPrefix {
		tokenString = tokenString[len(authBearerPrefix):]
	}

	claims, err := kit.ParseAccessToken(tokenString)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": authExpiredMessage})
		return services.MFAPrincipal{}, false
	}

	if claims.Role == models.UserRoleAgent {
		agent, err := serviceProvider().Auth().GetAgentProfile(claims.UserID)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": authAgentNotFound})
			return services.MFAPrincipal{}, false
		}
		if agent.Status != models.AgentStatusActive {
			c.JSON(http.StatusForbidden, gin.H{"error": authAgentInactive})
			return services.MFAPrincipal{}, false
		}
		displayName := strings.TrimSpace(agent.Name)
		if displayName == "" {
			displayName = agent.Username
		}
		return services.MFAPrincipal{
			Type:        models.ConsoleMFAPrincipalAgent,
			ID:          agent.AgentID,
			Username:    agent.Username,
			DisplayName: displayName,
		}, true
	}

	user, ok := validateAdminRuntimeForAuthEndpoint(c, claims, false)
	if !ok {
		return services.MFAPrincipal{}, false
	}
	displayName := strings.TrimSpace(user.DisplayName)
	if displayName == "" {
		displayName = user.Username
	}
	return services.MFAPrincipal{
		Type:        models.ConsoleMFAPrincipalUser,
		ID:          user.UserID,
		Username:    user.Username,
		DisplayName: displayName,
	}, true
}

func completeConsoleLoginResponse(c *gin.Context, authService *services.AuthService, loginResult *services.LoginResult, loginIP string) {
	accessToken, refreshToken, ok := createAdminLoginTokens(c, authService, loginResult, loginIP)
	if !ok {
		return
	}

	authService.UpdateLastLoginTime(loginResult.UserID, loginResult.IsAgent, loginIP)

	kit.Logger.Info("用户登录成功",
		zap.String("username", loginResult.Username),
		zap.String("user_id", loginResult.UserID),
		zap.String("role", loginResult.Role),
		zap.String("ip", loginIP))

	setRefreshTokenCookie(c, refreshToken)

	user := gin.H{
		"id":                    loginResult.UserID,
		"username":              loginResult.Username,
		"email":                 loginResult.Email,
		"role":                  loginResult.Role,
		"permissions":           models.PermissionsForRole(loginResult.Role),
		"force_password_change": loginResult.ForcePasswordChange,
	}
	if loginResult.IsAgent && loginResult.AgentInfo != nil {
		user["granted_cfg"] = agentGrantedCfgView(loginResult.AgentInfo)
		user["agent_kind"] = loginResult.AgentInfo.Kind
	}
	c.JSON(http.StatusOK, gin.H{
		"access_token": accessToken,
		"expires_in":   int(config.GetJWTAccessTokenExpire().Seconds()),
		"user":         user,
	})
}

// VerifyLoginMFA completes the second step of login using a 6-digit TOTP code or one-time recovery code.
func VerifyLoginMFA(c *gin.Context) {
	var req verifyLoginMFARequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": loginParamErrorMessage})
		return
	}

	mfaService := serviceProvider().MFA()
	loginResult, svcErr := mfaService.CompleteMFALogin(req.MFAToken, req.Code)
	if svcErr != nil {
		c.JSON(svcErr.Code, gin.H{"error": svcErr.Message})
		return
	}

	completeConsoleLoginResponse(c, serviceProvider().Auth(), loginResult, c.ClientIP())
}

// BeginPasskeyLogin creates WebAuthn assertion options for passwordless console login.
func BeginPasskeyLogin(c *gin.Context) {
	var req passkeyLoginOptionsRequest
	_ = c.ShouldBindJSON(&req)

	rpID, _ := kit.ResolveWebAuthnOriginAndRPID(c.Request)
	challengeID, options, svcErr := serviceProvider().MFA().BeginPasskeyLogin(req.Username, rpID)
	if svcErr != nil {
		c.JSON(svcErr.Code, gin.H{"error": svcErr.Message})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"challenge_id": challengeID,
		"public_key":   options,
	})
}

// FinishPasskeyLogin verifies a WebAuthn assertion and issues a full console login session.
func FinishPasskeyLogin(c *gin.Context) {
	var req services.MFAPasskeyAssertionPayload
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": loginParamErrorMessage})
		return
	}

	_, allowedOrigins := kit.ResolveWebAuthnOriginAndRPID(c.Request)
	loginResult, svcErr := serviceProvider().MFA().FinishPasskeyLogin(allowedOrigins, req)
	if svcErr != nil {
		c.JSON(svcErr.Code, gin.H{"error": svcErr.Message})
		return
	}

	completeConsoleLoginResponse(c, serviceProvider().Auth(), loginResult, c.ClientIP())
}

// GetProfileMFA returns TOTP and passkey enrollment status for the signed-in account.
func GetProfileMFA(c *gin.Context) {
	principal, ok := resolveCurrentConsolePrincipal(c)
	if !ok {
		return
	}
	status, err := serviceProvider().MFA().GetSecurityStatus(principal)
	if err != nil {
		kit.Logger.Error("读取个人资料 MFA 状态失败", zap.String("principal_id", principal.ID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "读取验证方式失败"})
		return
	}
	c.JSON(http.StatusOK, status)
}

// SetupProfileTOTP generates a new pending TOTP secret and otpauth URI for the signed-in account.
func SetupProfileTOTP(c *gin.Context) {
	principal, ok := resolveCurrentConsolePrincipal(c)
	if !ok {
		return
	}
	setup, svcErr := serviceProvider().MFA().BeginTOTPSetup(principal)
	if svcErr != nil {
		c.JSON(svcErr.Code, gin.H{"error": svcErr.Message})
		return
	}
	c.JSON(http.StatusOK, setup)
}

// EnableProfileTOTP confirms the first 6-digit TOTP code and returns 8 one-time recovery codes.
func EnableProfileTOTP(c *gin.Context) {
	principal, ok := resolveCurrentConsolePrincipal(c)
	if !ok {
		return
	}
	var req enableTOTPRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请输入 6 位一次性验证码"})
		return
	}
	recoveryCodes, svcErr := serviceProvider().MFA().ConfirmTOTPSetup(principal, req.Code)
	if svcErr != nil {
		c.JSON(svcErr.Code, gin.H{"error": svcErr.Message})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"enabled":        true,
		"recovery_codes": recoveryCodes,
	})
}

// DisableProfileTOTP turns off TOTP after verifying either the current password or a TOTP/recovery code.
func DisableProfileTOTP(c *gin.Context) {
	principal, ok := resolveCurrentConsolePrincipal(c)
	if !ok {
		return
	}
	var req confirmMFASensitiveRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请提供当前密码或一次性验证码"})
		return
	}
	if svcErr := serviceProvider().MFA().DisableTOTP(principal, req.Password, req.Code); svcErr != nil {
		c.JSON(svcErr.Code, gin.H{"error": svcErr.Message})
		return
	}
	c.JSON(http.StatusOK, gin.H{"enabled": false})
}

// RegenerateProfileRecoveryCodes replaces the signed-in account's recovery codes with 8 new codes.
func RegenerateProfileRecoveryCodes(c *gin.Context) {
	principal, ok := resolveCurrentConsolePrincipal(c)
	if !ok {
		return
	}
	var req confirmMFASensitiveRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请提供当前密码或一次性验证码"})
		return
	}
	recoveryCodes, svcErr := serviceProvider().MFA().RegenerateRecoveryCodes(principal, req.Password, req.Code)
	if svcErr != nil {
		c.JSON(svcErr.Code, gin.H{"error": svcErr.Message})
		return
	}
	c.JSON(http.StatusOK, gin.H{"recovery_codes": recoveryCodes})
}

// BeginProfilePasskeyRegistration creates WebAuthn registration options for the signed-in account.
func BeginProfilePasskeyRegistration(c *gin.Context) {
	principal, ok := resolveCurrentConsolePrincipal(c)
	if !ok {
		return
	}
	rpID, _ := kit.ResolveWebAuthnOriginAndRPID(c.Request)
	challengeID, options, svcErr := serviceProvider().MFA().BeginPasskeyRegistration(principal, rpID)
	if svcErr != nil {
		c.JSON(svcErr.Code, gin.H{"error": svcErr.Message})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"challenge_id": challengeID,
		"public_key":   options,
	})
}

// FinishProfilePasskeyRegistration verifies and stores a newly registered passkey.
func FinishProfilePasskeyRegistration(c *gin.Context) {
	principal, ok := resolveCurrentConsolePrincipal(c)
	if !ok {
		return
	}
	var req services.MFAPasskeyRegistrationPayload
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "通行密钥注册参数不完整"})
		return
	}
	_, allowedOrigins := kit.ResolveWebAuthnOriginAndRPID(c.Request)
	passkey, svcErr := serviceProvider().MFA().FinishPasskeyRegistration(principal, allowedOrigins, req)
	if svcErr != nil {
		c.JSON(svcErr.Code, gin.H{"error": svcErr.Message})
		return
	}
	c.JSON(http.StatusOK, gin.H{"passkey": passkey})
}

// DeleteProfilePasskey deletes a registered passkey owned by the signed-in account.
func DeleteProfilePasskey(c *gin.Context) {
	principal, ok := resolveCurrentConsolePrincipal(c)
	if !ok {
		return
	}
	if svcErr := serviceProvider().MFA().DeletePasskey(principal, c.Param("id")); svcErr != nil {
		c.JSON(svcErr.Code, gin.H{"error": svcErr.Message})
		return
	}
	c.JSON(http.StatusOK, gin.H{"deleted": true})
}
