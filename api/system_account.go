/******************************************************************************
 *  File: api/system_account.go
 *  Description: HTTP API handlers for system, providing systemAccountCreateRequest and related types
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-06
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
	"errors"
	"net/http"
	"strconv"
	"time"

	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
)

type systemAccountCreateRequest struct {
	Username    string `json:"username"`
	Password    string `json:"password"`
	DisplayName string `json:"display_name"`
	Email       string `json:"email"`
	Role        string `json:"role"`
	Status      string `json:"status"`
	Note        string `json:"note"`
}

type systemAccountUpdateRequest struct {
	DisplayName *string `json:"display_name"`
	Email       *string `json:"email"`
	Role        *string `json:"role"`
	Status      *string `json:"status"`
	Note        *string `json:"note"`
}

type systemAccountResetPasswordRequest struct {
	NewPassword string `json:"new_password"`
}

type systemAccountForcePasswordChangeRequest struct {
	Force bool `json:"force"`
}

type systemAccountMCPTokenCreateRequest struct {
	Name            string    `json:"name"`
	PermissionLevel string    `json:"permission_level"`
	ExpiresAt       time.Time `json:"expires_at"`
}

const systemAccountInvalidRequestMessage = "请求参数无效"

func GetSystemAccounts(c *gin.Context) {
	result, err := serviceProvider().AdminAccount().ListAccounts(services.AdminAccountListFilters{
		Keyword: c.Query("keyword"),
		Role:    c.Query("role"),
		Status:  c.Query("status"),
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取账户列表失败"})
		return
	}

	c.JSON(http.StatusOK, result)
}

func GetSystemAccount(c *gin.Context) {
	account, err := serviceProvider().AdminAccount().GetAccount(c.Param("id"))
	if err != nil {
		writeSystemAccountError(c, err, "获取账户详情失败")
		return
	}

	c.JSON(http.StatusOK, account)
}

func GetSystemAccountAuditLogs(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "10"))
	result, err := serviceProvider().AdminAccount().ListAccountAuditLogs(c.Param("id"), limit, systemAccountOperationContext(c))
	if err != nil {
		writeSystemAccountError(c, err, "获取账户审计记录失败")
		return
	}

	c.JSON(http.StatusOK, result)
}

func GetSystemAccountMCPTokens(c *gin.Context) {
	if _, ok := requireSystemAccountSuperAdmin(c); !ok {
		return
	}

	tokens, err := serviceProvider().AdminAccount().ListMCPTokenMetadata(c.Param("id"), systemAccountOperationContext(c))
	if err != nil {
		writeSystemAccountError(c, err, "获取 MCP Token 列表失败")
		return
	}

	c.JSON(http.StatusOK, gin.H{"items": tokens, "total": len(tokens)})
}

func CreateSystemAccountMCPToken(c *gin.Context) {
	if _, ok := requireSystemAccountSuperAdmin(c); !ok {
		return
	}
	var req systemAccountMCPTokenCreateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": systemAccountInvalidRequestMessage})
		return
	}

	issued, err := serviceProvider().AdminAccount().IssueMCPToken(c.Param("id"), services.MCPTokenIssueInput{
		Name:            req.Name,
		PermissionLevel: req.PermissionLevel,
		ExpiresAt:       req.ExpiresAt,
	}, systemAccountOperationContext(c))
	if err != nil {
		writeSystemAccountError(c, err, "创建 MCP Token 失败")
		return
	}

	c.JSON(http.StatusOK, gin.H{"token": issued.Plaintext, "metadata": issued.Token})
}

func RevokeSystemAccountMCPToken(c *gin.Context) {
	if _, ok := requireSystemAccountSuperAdmin(c); !ok {
		return
	}

	token, err := serviceProvider().AdminAccount().RevokeMCPToken(c.Param("id"), c.Param("token_id"), systemAccountOperationContext(c))
	if err != nil {
		writeSystemAccountError(c, err, "撤销 MCP Token 失败")
		return
	}

	c.JSON(http.StatusOK, token)
}

func CreateSystemAccount(c *gin.Context) {
	if _, ok := requireSystemAccountSuperAdmin(c); !ok {
		return
	}
	var req systemAccountCreateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": systemAccountInvalidRequestMessage})
		return
	}

	account, err := serviceProvider().AdminAccount().CreateAccount(services.AdminAccountCreateInput{
		Username:    req.Username,
		Password:    req.Password,
		DisplayName: req.DisplayName,
		Email:       req.Email,
		Role:        req.Role,
		Status:      req.Status,
		Note:        req.Note,
	}, systemAccountOperationContext(c))
	if err != nil {
		writeSystemAccountError(c, err, "创建账户失败")
		return
	}

	c.JSON(http.StatusOK, account)
}

func UpdateSystemAccount(c *gin.Context) {
	if _, ok := requireSystemAccountSuperAdmin(c); !ok {
		return
	}
	var req systemAccountUpdateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": systemAccountInvalidRequestMessage})
		return
	}

	account, err := serviceProvider().AdminAccount().UpdateAccount(c.Param("id"), services.AdminAccountUpdateInput{
		DisplayName: req.DisplayName,
		Email:       req.Email,
		Role:        req.Role,
		Status:      req.Status,
		Note:        req.Note,
	}, systemAccountOperationContext(c))
	if err != nil {
		writeSystemAccountError(c, err, "更新账户失败")
		return
	}

	c.JSON(http.StatusOK, account)
}

func DeleteSystemAccount(c *gin.Context) {
	_, ok := requireSystemAccountSuperAdmin(c)
	if !ok {
		return
	}

	if err := serviceProvider().AdminAccount().DeleteAccount(c.Param("id"), systemAccountOperationContext(c)); err != nil {
		writeSystemAccountError(c, err, "删除账户失败")
		return
	}

	c.JSON(http.StatusOK, gin.H{"success": true})
}

func ResetSystemAccountPassword(c *gin.Context) {
	if _, ok := requireSystemAccountSuperAdmin(c); !ok {
		return
	}
	var req systemAccountResetPasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": systemAccountInvalidRequestMessage})
		return
	}

	if err := serviceProvider().AdminAccount().ResetPassword(c.Param("id"), req.NewPassword, systemAccountOperationContext(c)); err != nil {
		writeSystemAccountError(c, err, "重置密码失败")
		return
	}

	c.JSON(http.StatusOK, gin.H{"success": true})
}

func SetSystemAccountForcePasswordChange(c *gin.Context) {
	if _, ok := requireSystemAccountSuperAdmin(c); !ok {
		return
	}
	var req systemAccountForcePasswordChangeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": systemAccountInvalidRequestMessage})
		return
	}

	if err := serviceProvider().AdminAccount().SetForcePasswordChange(c.Param("id"), req.Force, systemAccountOperationContext(c)); err != nil {
		writeSystemAccountError(c, err, "设置强制改密失败")
		return
	}

	c.JSON(http.StatusOK, gin.H{"success": true})
}

func UnlockSystemAccount(c *gin.Context) {
	if _, ok := requireSystemAccountSuperAdmin(c); !ok {
		return
	}
	if err := serviceProvider().AdminAccount().UnlockAccount(c.Param("id"), systemAccountOperationContext(c)); err != nil {
		writeSystemAccountError(c, err, "解锁账户失败")
		return
	}

	c.JSON(http.StatusOK, gin.H{"success": true})
}

func SendSystemAccountVerificationEmail(c *gin.Context) {
	if _, ok := requireSystemAccountSuperAdmin(c); !ok {
		return
	}
	if err := serviceProvider().AdminAccount().SendVerificationEmail(c.Param("id"), systemAccountOperationContext(c)); err != nil {
		writeSystemAccountError(c, err, "发送验证邮件失败")
		return
	}

	c.JSON(http.StatusOK, gin.H{"success": true})
}

func GetSystemAccountSessions(c *gin.Context) {
	sessions, err := serviceProvider().AdminAccount().ListAccountSessions(c.Param("id"), systemAccountOperationContext(c))
	if err != nil {
		writeSystemAccountError(c, err, "获取账户会话失败")
		return
	}

	c.JSON(http.StatusOK, gin.H{"items": sessions, "total": len(sessions)})
}

func RevokeSystemAccountSessions(c *gin.Context) {
	if _, ok := requireSystemAccountSuperAdmin(c); !ok {
		return
	}
	revoked, err := serviceProvider().AdminAccount().RevokeAllAccountSessions(c.Param("id"), systemAccountOperationContext(c))
	if err != nil {
		writeSystemAccountError(c, err, "撤销账户会话失败")
		return
	}

	c.JSON(http.StatusOK, gin.H{"success": true, "revoked": revoked})
}

func RevokeSystemAccountSession(c *gin.Context) {
	if _, ok := requireSystemAccountSuperAdmin(c); !ok {
		return
	}
	if err := serviceProvider().AdminAccount().RevokeAccountSession(c.Param("id"), c.Param("session_id"), systemAccountOperationContext(c)); err != nil {
		writeSystemAccountError(c, err, "撤销账户会话失败")
		return
	}

	c.JSON(http.StatusOK, gin.H{"success": true})
}

func requireSystemAccountSuperAdmin(c *gin.Context) (string, bool) {
	userID, err := getUserID(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "登录已过期，请重新登录"})
		return "", false
	}
	if err := serviceProvider().AdminAccount().RequireSuperAdmin(userID); err != nil {
		writeSystemAccountError(c, err, "验证账户管理权限失败")
		return "", false
	}
	return userID, true
}

func systemAccountOperationContext(c *gin.Context) services.AdminAccountOperationContext {
	userID, _ := getUserID(c)
	return services.AdminAccountOperationContext{
		UserID:    userID,
		IP:        c.ClientIP(),
		UserAgent: c.GetHeader("User-Agent"),
	}
}

func writeSystemAccountError(c *gin.Context, err error, fallback string) {
	switch {
	case errors.Is(err, services.ErrAdminAccountNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "账户不存在"})
	case errors.Is(err, services.ErrAdminAccountForbidden):
		c.JSON(http.StatusForbidden, gin.H{"error": "仅超级管理员可管理系统账户"})
	case errors.Is(err, services.ErrAdminAccountInvalidInput):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, services.ErrAdminAccountCannotDeleteSelf):
		c.JSON(http.StatusConflict, gin.H{"error": "不能删除当前登录账户"})
	case errors.Is(err, services.ErrAdminAccountCannotDeleteLastAdmin):
		c.JSON(http.StatusConflict, gin.H{"error": "不能删除最后一个可登录管理员账户"})
	case errors.Is(err, services.ErrAdminAccountCannotRemoveLastSuperAdmin):
		c.JSON(http.StatusConflict, gin.H{"error": "不能移除最后一个可登录超级管理员"})
	case errors.Is(err, services.ErrAdminAccountEmailMissing):
		c.JSON(http.StatusBadRequest, gin.H{"error": "账户邮箱未配置"})
	case errors.Is(err, services.ErrAdminAccountEmailVerificationUnavailable):
		c.JSON(http.StatusNotImplemented, gin.H{"error": "账户邮箱验证发送暂未接入"})
	case errors.Is(err, services.ErrMCPTokenNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "MCP Token 不存在"})
	case errors.Is(err, services.ErrMCPTokenInvalidInput), errors.Is(err, services.ErrMCPTokenOwnerNotFound):
		c.JSON(http.StatusBadRequest, gin.H{"error": "MCP Token 参数无效"})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": fallback})
	}
}
