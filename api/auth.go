/******************************************************************************
 *  File: api/auth.go
 *  Description: HTTP API handlers for authentication, providing LoginRequest and related types
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package api

import (
	"fmt"
	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"
	"hexlm/internal/middleware"
	"hexlm/internal/services"
	"io"
	"net/http"
	"net/mail"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"
)

type LoginRequest struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
	Captcha  string `json:"captcha"`
}

type RefreshTokenRequest struct {
	RefreshToken string `json:"refresh_token"`
}

type LogoutRequest struct {
	RefreshToken string `json:"refresh_token"`
}

type UpdateProfileRequest struct {
	Username    string `json:"username"`
	Email       string `json:"email"`
	OldPassword string `json:"old_password"` // 可选，只有改密码时需要
	NewPassword string `json:"new_password"` // 可选
}

func validateProfileUsername(username string) error {
	username = strings.TrimSpace(username)
	if username == "" {
		return &ValidationError{Field: "username", Message: "用户名不能为空"}
	}

	if len(username) < 3 || len(username) > 20 {
		return &ValidationError{Field: "username", Message: "用户名长度必须在3-20位之间"}
	}

	regex := regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)
	if !regex.MatchString(username) {
		return &ValidationError{Field: "username", Message: "用户名只能包含字母、数字、下划线和中划线"}
	}

	return nil
}

const refreshTokenCookieName = "refresh_token"

const authBearerPrefix = "Bearer "

func shouldUseSecureAuthCookie() bool {
	_, _, enabled := config.GetTLSConfig()
	return enabled
}

func shouldUseSecureAuthCookieForContext(c *gin.Context) bool {
	if shouldUseSecureAuthCookie() {
		return true
	}
	if c == nil || c.Request == nil {
		return false
	}
	if c.Request.TLS != nil {
		return true
	}
	return kit.IsTrustedForwardedHTTPS(c.Request)
}

func setRefreshTokenCookie(c *gin.Context, refreshToken string) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(
		refreshTokenCookieName,
		refreshToken,
		int(config.GetJWTRefreshTokenExpire().Seconds()),
		"/auth",
		"",
		shouldUseSecureAuthCookieForContext(c),
		true,
	)
}

func clearRefreshTokenCookie(c *gin.Context) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(
		refreshTokenCookieName,
		"",
		-1,
		"/auth",
		"",
		shouldUseSecureAuthCookieForContext(c),
		true,
	)
}

func getRefreshToken(c *gin.Context, fallback string) string {
	if cookieToken, err := c.Cookie(refreshTokenCookieName); err == nil && strings.TrimSpace(cookieToken) != "" {
		return cookieToken
	}
	return strings.TrimSpace(fallback)
}

func ensureActiveAgentClaims(claims *kit.Claims) (bool, int, string) {
	if claims.Role != models.UserRoleAgent {
		return true, http.StatusOK, ""
	}

	agent, err := serviceProvider().Auth().GetAgentProfile(claims.UserID)
	if err != nil {
		return false, http.StatusUnauthorized, authAgentNotFound
	}
	if agent.Status != models.AgentStatusActive {
		return false, http.StatusForbidden, authAgentInactive
	}
	return true, http.StatusOK, ""
}

const (
	loginParamErrorMessage  = "请检查输入的参数是否正确"
	loginBusyErrorMessage   = "系统繁忙，请稍后再试"
	loginCaptchaExpiredText = "图形验证码错误或已过期"
	authExpiredMessage      = "登录已过期，请重新登录"
	authAgentNotFound       = "代理商不存在，请检查后重试"
	authAgentInactive       = "您的账户未激活，请联系管理员"
	authInvalidEmail        = "邮箱格式不正确"
	authSaveFailed          = "保存失败，请稍后再试"
)

func rejectLoginCaptcha(c *gin.Context, status int, retryAfter int) {
	data := gin.H{"error": fmt.Sprintf("图形验证码错误次数过多，请%d秒后再试", retryAfter), "retry_after": retryAfter}
	if status == http.StatusBadRequest {
		data = gin.H{"error": loginCaptchaExpiredText}
	}
	c.JSON(status, data)
}

func checkAdminLoginCaptcha(c *gin.Context, username, ip, captcha string) bool {
	if !isLoginCaptchaEnabled() {
		return true
	}
	lockResult := checkLoginCaptchaLock(username, ip)
	if lockResult.Unavailable {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": loginBusyErrorMessage})
		return false
	}
	if lockResult.Locked {
		kit.Logger.Warn("登录失败：图形验证码已锁定", zap.String("username", username), zap.String("ip", ip), zap.Int("retry_after", lockResult.RetryAfter))
		rejectLoginCaptcha(c, http.StatusTooManyRequests, lockResult.RetryAfter)
		return false
	}
	if VerifyLoginCaptcha(c, captcha) {
		return true
	}
	lockResult = recordLoginCaptchaFailure(username, ip)
	kit.Logger.Warn("登录失败：图形验证码错误", zap.String("username", username), zap.String("ip", ip), zap.Bool("locked", lockResult.Locked), zap.Int("retry_after", lockResult.RetryAfter))
	if lockResult.Locked {
		rejectLoginCaptcha(c, http.StatusTooManyRequests, lockResult.RetryAfter)
	} else {
		rejectLoginCaptcha(c, http.StatusBadRequest, 0)
	}
	return false
}

func createAdminLoginTokens(c *gin.Context, authService *services.AuthService, loginResult *services.LoginResult, loginIP string) (string, string, bool) {
	accessToken, refreshToken, err := kit.GenerateTokenPair(loginResult.UserID, loginResult.Username, loginResult.Role)
	if err != nil {
		kit.Logger.Error("登录失败：Token生成失败", zap.String("username", loginResult.Username), zap.String("user_id", loginResult.UserID), zap.String("role", loginResult.Role), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": loginBusyErrorMessage})
		return "", "", false
	}
	if loginResult.IsAgent {
		return accessToken, refreshToken, true
	}
	refreshClaims, parseErr := kit.ParseRefreshToken(refreshToken)
	if parseErr != nil || refreshClaims.ID == "" {
		kit.Logger.Error("登录失败：后台会话标识生成失败", zap.String("username", loginResult.Username), zap.String("user_id", loginResult.UserID), zap.Error(parseErr))
		c.JSON(http.StatusInternalServerError, gin.H{"error": loginBusyErrorMessage})
		return "", "", false
	}
	previousTokenID := ""
	if oldRefreshToken, cookieErr := c.Cookie(refreshTokenCookieName); cookieErr == nil && strings.TrimSpace(oldRefreshToken) != "" {
		if oldClaims, err := kit.ParseRefreshToken(oldRefreshToken); err == nil && oldClaims.ID != "" {
			previousTokenID = oldClaims.ID
			if oldClaims.ExpiresAt != nil {
				_ = kit.AddTokenToBlacklistE(oldRefreshToken, oldClaims.ExpiresAt.Time)
			}
		}
	}
	if err := authService.CreateAdminSessionWithSupersede(loginResult.UserID, refreshClaims.ID, previousTokenID, loginIP, c.Request.UserAgent()); err != nil {
		kit.Logger.Error("登录失败：创建后台会话失败", zap.String("username", loginResult.Username), zap.String("user_id", loginResult.UserID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": loginBusyErrorMessage})
		return "", "", false
	}
	return accessToken, refreshToken, true
}

func Login(c *gin.Context) {
	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		kit.Logger.Warn("登录失败：参数错误",
			zap.String("ip", c.ClientIP()),
			zap.Error(err))
		c.JSON(http.StatusBadRequest, gin.H{"error": loginParamErrorMessage})
		return
	}

	loginIP := c.ClientIP()
	loginUsername := strings.TrimSpace(req.Username)

	// 验证码检查保留在 API 层，因为它依赖 HTTP 上下文。
	if !checkAdminLoginCaptcha(c, loginUsername, loginIP, req.Captcha) {
		return
	}

	// 使用 AuthService 进行登录验证
	authService := serviceProvider().Auth()
	loginResult, loginErr := authService.ValidateLoginWithContext(loginUsername, req.Password, loginIP)
	if loginErr != nil {
		c.JSON(loginErr.Code, gin.H{"error": loginErr.Message})
		return
	}

	clearLoginCaptchaFailureState(loginUsername, loginIP)

	mfaService := serviceProvider().MFA()
	if mfaService.IsTOTPEnabled(consolePrincipalFromLoginResult(loginResult)) {
		mfaToken, err := mfaService.IssueMFALoginChallenge(loginResult)
		if err != nil {
			kit.Logger.Error("登录失败：创建二次验证会话失败",
				zap.String("username", loginResult.Username),
				zap.String("user_id", loginResult.UserID),
				zap.Error(err))
			c.JSON(http.StatusInternalServerError, gin.H{"error": loginBusyErrorMessage})
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"mfa_required": true,
			"mfa_token":    mfaToken,
			"mfa_methods":  []string{"totp", "recovery_code"},
			"username":     loginResult.Username,
		})
		return
	}

	completeConsoleLoginResponse(c, authService, loginResult, loginIP)
}

// agentGrantedCfgView 返回游商的委托权限，没有时为空数组而不是 null
func agentGrantedCfgView(agent *models.Agent) []string {
	if agent == nil || agent.GrantedCfg == nil {
		return []string{}
	}
	return agent.GrantedCfg
}

// GetProfile 获取当前登录用户信息
func GetProfile(c *gin.Context) {
	tokenString := c.GetHeader("Authorization")
	if len(tokenString) > 7 && tokenString[:7] == authBearerPrefix {
		tokenString = tokenString[7:]
	}

	claims, err := kit.ParseAccessToken(tokenString)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": authExpiredMessage})
		return
	}

	authService := serviceProvider().Auth()
	if claims.Role == models.UserRoleAgent {
		agent, err := authService.GetAgentProfile(claims.UserID)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": authAgentNotFound})
			return
		}
		if agent.Status != models.AgentStatusActive {
			c.JSON(http.StatusForbidden, gin.H{"error": authAgentInactive})
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"id":          agent.AgentID,
			"username":    agent.Username,
			"role":        models.UserRoleAgent,
			"email":       agent.Email,
			"name":        agent.Name,
			"contact":     agent.Contact,
			"phone":       agent.Phone,
			"status":      agent.Status,
			"granted_cfg": agentGrantedCfgView(agent),
			"agent_kind":  agent.Kind,
			"created_at":  agent.CreatedAt,
			"updated_at":  agent.UpdatedAt,
		})
		return
	}

	user, ok := validateAdminRuntimeForAuthEndpoint(c, claims, false)
	if !ok {
		return
	}

	// 使用明确的 DTO 返回用户信息，防止敏感数据泄露
	profile := gin.H{
		"id":                    user.UserID,
		"username":              user.Username,
		"role":                  user.Role,
		"permissions":           models.PermissionsForRole(user.Role),
		"email":                 user.Email,
		"last_login":            user.LastLoginAt,
		"created_at":            user.CreatedAt,
		"updated_at":            user.UpdatedAt,
		"force_password_change": user.ForcePasswordChange,
	}
	if user.Role == models.UserRoleOrgAdmin {
		organization, ok := orgAdminProfileOrganization(c, user)
		if !ok {
			return
		}
		profile["organization"] = organization
	}
	c.JSON(http.StatusOK, profile)
}

// orgAdminProfileOrganization names the organization an enterprise admin manages, with its line, for
// the console header and the profile page.
func orgAdminProfileOrganization(c *gin.Context, user *models.User) (gin.H, bool) {
	org, err := middleware.OrgAdminOrganization(user)
	if err != nil {
		c.JSON(http.StatusForbidden, gin.H{"error": "所属企业已不存在"})
		return nil, false
	}
	lineName, err := serviceProvider().Organization().WithContext(c.Request.Context()).LineName(org.AppID)
	if err != nil {
		writeEnterpriseError(c, err)
		return nil, false
	}
	return gin.H{"id": org.OrganizationID, "name": org.Name, "status": org.Status, "line_name": lineName}, true
}

func validateAdminRuntimeForAuthEndpoint(c *gin.Context, claims *kit.Claims, allowForcePasswordChange bool) (*models.User, bool) {
	// The profile endpoints serve every console account, enterprise admins included.
	user, statusCode, message, err := middleware.ValidateConsoleRuntimeAccess(claims, allowForcePasswordChange)
	if err != nil {
		kit.Logger.Warn("后台认证接口运行时校验失败",
			zap.String("user_id", claims.UserID),
			zap.String("session_id", claims.SessionID),
			zap.String("ip", c.ClientIP()),
			zap.Error(err))
	}
	if user == nil {
		c.JSON(statusCode, gin.H{"error": message})
		return nil, false
	}
	return user, true
}

// validateEmail 验证邮箱格式
func validateEmail(email string) error {
	if email == "" {
		return nil // 邮箱是可选的
	}

	parsed, err := mail.ParseAddress(email)
	if err != nil || parsed.Address != email || strings.Count(email, "@") != 1 {
		return &ValidationError{Field: "email", Message: authInvalidEmail}
	}
	local, emailDomain, _ := strings.Cut(email, "@")
	if local == "" || emailDomain == "" || !strings.Contains(emailDomain, ".") || strings.ContainsAny(local, `,;<>():\\"[]`) {
		return &ValidationError{Field: "email", Message: authInvalidEmail}
	}

	// 邮箱长度验证
	if len(email) > 128 {
		return &ValidationError{Field: "email", Message: "邮箱长度不能超过128位"}
	}

	// 检查邮箱是否包含连续的点
	if regexp.MustCompile(`\.\.`).MatchString(email) {
		return &ValidationError{Field: "email", Message: authInvalidEmail}
	}

	// 检查邮箱是否以点开头或结尾
	if email[0] == '.' || email[len(email)-1] == '.' {
		return &ValidationError{Field: "email", Message: authInvalidEmail}
	}

	// 提取域名
	parts := strings.Split(email, "@")
	if len(parts) != 2 {
		return &ValidationError{Field: "email", Message: authInvalidEmail}
	}
	domain := strings.ToLower(parts[1])

	// 检查是否为一次性邮箱域名
	if isDisposableEmailDomain(domain) {
		return &ValidationError{Field: "email", Message: "不支持使用临时邮箱"}
	}

	return nil
}

// 一次性邮箱域名列表（常见临时邮箱服务）
var disposableEmailDomains = map[string]bool{
	"temp-mail.org":     true,
	"10minutemail.com":  true,
	"guerrillamail.com": true,
	"mailinator.com":    true,
	"trashmail.com":     true,
	"yopmail.com":       true,
	"sharklasers.com":   true,
	"getairmail.com":    true,
	"maildrop.cc":       true,
	"throwawaymail.com": true,
	"tempmail.net":      true,
	"tempmail.com":      true,
	"temp-mail.com":     true,
	"fakeinbox.com":     true,
	"incognitomail.com": true,
	"mailtemp.com":      true,
	"mytemp.email":      true,
	"spam4.me":          true,
	"spamavert.com":     true,
	"temp-mail.ru":      true,
	"tempmaildemo.com":  true,
}

// isDisposableEmailDomain 检查是否为一次性邮箱域名
func isDisposableEmailDomain(domain string) bool {
	return disposableEmailDomains[domain]
}

// UpdateProfile 更新个人资料
func UpdateProfile(c *gin.Context) {
	tokenString := c.GetHeader("Authorization")
	if len(tokenString) > 7 && tokenString[:7] == authBearerPrefix {
		tokenString = tokenString[7:]
	}

	claims, err := kit.ParseAccessToken(tokenString)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": authExpiredMessage})
		return
	}

	var req UpdateProfileRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": loginParamErrorMessage})
		return
	}

	req.Username = strings.TrimSpace(req.Username)
	req.Email = strings.TrimSpace(req.Email)

	if req.Username != "" {
		if err := validateProfileUsername(req.Username); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
	}

	if err := validateEmail(req.Email); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if claims.Role == models.UserRoleAgent {
		updateAgentProfile(c, tokenString, claims, req)
		return
	}

	updateAdminProfile(c, tokenString, claims, req)
}

func invalidateSessionAfterPasswordChange(c *gin.Context, authService *services.AuthService, tokenString string, claims *kit.Claims, isAdmin bool) {
	if tokenString != "" && claims != nil && claims.ExpiresAt != nil {
		_ = kit.AddTokenToBlacklistE(tokenString, claims.ExpiresAt.Time)
	}
	if cookieRefresh := getRefreshToken(c, ""); cookieRefresh != "" {
		if refreshClaims, err := kit.ParseRefreshToken(cookieRefresh); err == nil && refreshClaims.ExpiresAt != nil {
			_ = kit.AddTokenToBlacklistE(cookieRefresh, refreshClaims.ExpiresAt.Time)
		}
	}
	if isAdmin && claims != nil {
		if err := authService.RevokeAdminSessions(claims.UserID); err != nil {
			kit.Logger.Warn("改密成功但撤销后台活跃会话失败",
				zap.String("user_id", claims.UserID),
				zap.Error(err))
		}
	}
	clearRefreshTokenCookie(c)
}

func updateAgentProfile(c *gin.Context, tokenString string, claims *kit.Claims, req UpdateProfileRequest) {
	authService := serviceProvider().Auth()
	// Verify account existence and active status before checking uniqueness to avoid leaking
	// email/username existence to disabled or removed accounts.
	agent, err := authService.GetAgentProfile(claims.UserID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": authAgentNotFound})
		return
	}
	if agent.Status != models.AgentStatusActive {
		c.JSON(http.StatusForbidden, gin.H{"error": authAgentInactive})
		return
	}

	if req.Username != "" && req.Username != agent.Username {
		taken, err := authService.IsConsoleUsernameTaken(req.Username, "", agent.AgentID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": authSaveFailed})
			return
		}
		if taken {
			c.JSON(http.StatusConflict, gin.H{"error": "该用户名已被使用"})
			return
		}
	}

	if req.Email != "" {
		taken, err := authService.IsAgentEmailTaken(req.Email, claims.UserID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": authSaveFailed})
			return
		}
		if taken {
			c.JSON(http.StatusBadRequest, gin.H{"error": "该邮箱已被其他代理商使用"})
			return
		}
	}

	if req.Username != "" {
		agent.Username = req.Username
	}
	if req.Email != "" {
		agent.Email = req.Email
	}

	if passwordHash, ok := validateProfilePasswordChange(c, agent.PasswordHash, req); !ok {
		return
	} else if passwordHash != "" {
		agent.PasswordHash = passwordHash
	}

	if err := authService.SaveAgentProfile(agent); err != nil {
		kit.Logger.Error("代理商更新个人资料失败",
			zap.String("agent_id", agent.AgentID),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": authSaveFailed})
		return
	}

	if req.NewPassword != "" {
		invalidateSessionAfterPasswordChange(c, authService, tokenString, claims, false)
	}

	kit.Logger.Info("代理商更新个人资料成功",
		zap.String("agent_id", agent.AgentID),
		zap.String("username", agent.Username),
		zap.String("email", agent.Email),
		zap.Bool("password_changed", req.NewPassword != ""))

	c.JSON(http.StatusOK, gin.H{"message": "更新成功", "user": gin.H{
		"id":       agent.AgentID,
		"username": agent.Username,
		"role":     models.UserRoleAgent,
		"email":    agent.Email,
	}})
}

func updateAdminProfile(c *gin.Context, tokenString string, claims *kit.Claims, req UpdateProfileRequest) {
	authService := serviceProvider().Auth()
	// Validate runtime account and session eligibility before checking uniqueness so disabled or
	// revoked callers cannot probe emails or usernames.
	allowForcePasswordChange := req.NewPassword != ""
	if _, ok := validateAdminRuntimeForAuthEndpoint(c, claims, allowForcePasswordChange); !ok {
		return
	}

	user, err := authService.GetAdminProfile(claims.UserID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "用户不存在，请检查后重试"})
		return
	}

	if req.Username != "" && req.Username != user.Username {
		taken, err := authService.IsConsoleUsernameTaken(req.Username, user.UserID, "")
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": authSaveFailed})
			return
		}
		if taken {
			c.JSON(http.StatusConflict, gin.H{"error": "该用户名已被使用"})
			return
		}
	}

	if req.Email != "" {
		taken, err := authService.IsAdminEmailTaken(req.Email, claims.UserID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": authSaveFailed})
			return
		}
		if taken {
			c.JSON(http.StatusBadRequest, gin.H{"error": "该邮箱已被其他用户使用"})
			return
		}
	}

	if req.Username != "" {
		user.Username = req.Username
	}
	if req.Email != "" {
		if req.Email != user.Email {
			user.EmailState = models.EmailStateAfterEmailChange(req.Email)
		}
		user.Email = req.Email
	}

	if passwordHash, ok := validateProfilePasswordChange(c, user.PasswordHash, req); !ok {
		return
	} else if passwordHash != "" {
		user.PasswordHash = passwordHash
		user.ForcePasswordChange = false
	}

	if err := authService.SaveAdminProfile(user); err != nil {
		kit.Logger.Error("更新个人资料失败",
			zap.String("user_id", user.UserID),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": authSaveFailed})
		return
	}

	if req.NewPassword != "" {
		invalidateSessionAfterPasswordChange(c, authService, tokenString, claims, true)
	}

	kit.Logger.Info("用户更新个人资料成功",
		zap.String("user_id", user.UserID),
		zap.String("username", user.Username),
		zap.String("email", user.Email),
		zap.Bool("password_changed", req.NewPassword != ""))

	c.JSON(http.StatusOK, gin.H{"message": "更新成功", "user": user})
}

func validateProfilePasswordChange(c *gin.Context, currentPasswordHash string, req UpdateProfileRequest) (string, bool) {
	if req.NewPassword == "" {
		return "", true
	}
	if req.OldPassword == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "修改密码需要提供旧密码以验证身份"})
		return "", false
	}
	if err := bcrypt.CompareHashAndPassword([]byte(currentPasswordHash), []byte(req.OldPassword)); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "旧密码错误，请检查后重试"})
		return "", false
	}
	if req.NewPassword == req.OldPassword {
		c.JSON(http.StatusBadRequest, gin.H{"error": "新密码不能与当前密码相同"})
		return "", false
	}
	if err := kit.ValidateAccountPassword(req.NewPassword); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return "", false
	}
	hashedPassword, err := kit.HashPassword(req.NewPassword)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "密码加密失败"})
		return "", false
	}
	return hashedPassword, true
}

// RefreshToken 刷新 Token（实现 Refresh Token 轮换机制）
func RefreshToken(c *gin.Context) {
	var req RefreshTokenRequest
	if err := c.ShouldBindJSON(&req); err != nil && err != io.EOF {
		kit.Logger.Warn("刷新Token失败：参数错误",
			zap.String("ip", c.ClientIP()),
			zap.Error(err))
		c.JSON(http.StatusBadRequest, gin.H{"error": loginParamErrorMessage})
		return
	}

	refreshToken := getRefreshToken(c, req.RefreshToken)
	if refreshToken == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "refresh_token 不能为空"})
		return
	}

	claims, err := kit.ParseRefreshToken(refreshToken)
	if err != nil {
		kit.Logger.Warn("刷新Token失败：无效的Refresh Token",
			zap.String("ip", c.ClientIP()),
			zap.Error(err))
		clearRefreshTokenCookie(c)
		c.JSON(http.StatusUnauthorized, gin.H{"error": authExpiredMessage})
		return
	}

	if ok, statusCode, message := ensureActiveAgentClaims(claims); !ok {
		_ = kit.AddTokenToBlacklistE(refreshToken, claims.ExpiresAt.Time)
		clearRefreshTokenCookie(c)
		c.JSON(statusCode, gin.H{"error": message})
		return
	}

	newAccessToken, newRefreshToken, err := kit.RotateRefreshToken(refreshToken)
	if err != nil {
		kit.Logger.Warn("刷新Token失败：无效的Refresh Token",
			zap.String("ip", c.ClientIP()),
			zap.Error(err))
		clearRefreshTokenCookie(c)
		c.JSON(http.StatusUnauthorized, gin.H{"error": authExpiredMessage})
		return
	}

	if claims.Role != models.UserRoleAgent {
		newRefreshClaims, parseErr := kit.ParseRefreshToken(newRefreshToken)
		if parseErr != nil || newRefreshClaims.ID == "" {
			kit.Logger.Error("刷新Token失败：后台会话标识生成失败",
				zap.String("user_id", claims.UserID),
				zap.Error(parseErr))
			clearRefreshTokenCookie(c)
			c.JSON(http.StatusInternalServerError, gin.H{"error": loginBusyErrorMessage})
			return
		}
		activeSession, err := serviceProvider().Auth().RotateAdminSessionToken(claims.UserID, claims.ID, newRefreshClaims.ID, c.ClientIP(), c.Request.UserAgent())
		if err != nil {
			kit.Logger.Error("刷新Token失败：更新后台会话失败",
				zap.String("user_id", claims.UserID),
				zap.Error(err))
			clearRefreshTokenCookie(c)
			c.JSON(http.StatusInternalServerError, gin.H{"error": loginBusyErrorMessage})
			return
		}
		if !activeSession {
			kit.Logger.Warn("刷新Token失败：后台会话已失效",
				zap.String("user_id", claims.UserID))
			_ = kit.AddTokenToBlacklistE(refreshToken, claims.ExpiresAt.Time)
			clearRefreshTokenCookie(c)
			c.JSON(http.StatusUnauthorized, gin.H{"error": authExpiredMessage})
			return
		}
	}

	setRefreshTokenCookie(c, newRefreshToken)

	kit.Logger.Info("用户刷新Token成功",
		zap.String("ip", c.ClientIP()))

	c.JSON(http.StatusOK, gin.H{
		"access_token": newAccessToken,
		"expires_in":   int(config.GetJWTAccessTokenExpire().Seconds()),
	})
}

// Logout 登出当前登录用户
func normalizeBearerToken(value string) string {
	if len(value) > 7 && value[:7] == authBearerPrefix {
		return value[7:]
	}
	return value
}

func revokeLogoutTokens(c *gin.Context, tokenString, refreshToken string, refreshClaims *kit.Claims) bool {
	tokenString = strings.TrimSpace(tokenString)
	refreshToken = strings.TrimSpace(refreshToken)
	if tokenString == "" && refreshToken == "" {
		clearRefreshTokenCookie(c)
		c.JSON(http.StatusOK, gin.H{"message": "登出成功"})
		return false
	}
	if tokenString != "" {
		if accessClaims, err := kit.ParseAccessToken(tokenString); err == nil {
			if err := kit.AddTokenToBlacklistE(tokenString, accessClaims.ExpiresAt.Time); err != nil {
				kit.Logger.Warn("登出失败：访问令牌黑名单写入失败", zap.Error(err))
				c.JSON(http.StatusServiceUnavailable, gin.H{"error": "登出暂时不可用，请稍后重试"})
				return false
			}
		} else {
			// An expired or already-invalidated access token must not block revoking a still-valid
			// refresh token cookie and closing its server-side session.
			kit.Logger.Warn("登出时忽略已失效的访问令牌", zap.String("ip", c.ClientIP()), zap.Error(err))
		}
	}
	if refreshClaims != nil {
		if err := kit.AddTokenToBlacklistE(refreshToken, refreshClaims.ExpiresAt.Time); err != nil {
			kit.Logger.Warn("登出失败：刷新令牌黑名单写入失败", zap.Error(err))
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "登出暂时不可用，请稍后重试"})
			return false
		}
	}
	return true
}

func Logout(c *gin.Context) {
	tokenString := normalizeBearerToken(c.GetHeader("Authorization"))

	var req LogoutRequest
	if err := c.ShouldBindJSON(&req); err != nil && err != io.EOF {
		kit.Logger.Warn("登出失败：参数错误",
			zap.String("ip", c.ClientIP()),
			zap.Error(err))
		c.JSON(http.StatusBadRequest, gin.H{"error": loginParamErrorMessage})
		return
	}

	refreshToken := getRefreshToken(c, req.RefreshToken)
	var refreshClaims *kit.Claims
	if refreshToken != "" {
		if claims, err := kit.ParseRefreshToken(refreshToken); err == nil {
			refreshClaims = claims
		}
	}

	if !revokeLogoutTokens(c, tokenString, refreshToken, refreshClaims) {
		return
	}

	if refreshClaims != nil && refreshClaims.Role != models.UserRoleAgent {
		if err := serviceProvider().Auth().LogoutAdminSessionToken(refreshClaims.ID); err != nil {
			kit.Logger.Warn("登出成功但更新后台会话失败",
				zap.String("user_id", refreshClaims.UserID),
				zap.Error(err))
		}
	}

	clearRefreshTokenCookie(c)
	c.JSON(http.StatusOK, gin.H{"message": "登出成功"})
}

// GetCSRFToken 获取 CSRF Token
func GetCSRFToken(c *gin.Context) {
	pair, err := middleware.CSRFTokenPair(c)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "生成 CSRF token 失败"})
		return
	}
	c.JSON(http.StatusOK, pair)
}
