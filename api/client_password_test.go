/******************************************************************************
 *  File: api/client_password_test.go
 *  Description: Unit tests for client_password module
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
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"net/http/httptest"
	"net/smtp"
	"os"
	"testing"
	"time"

	"hexlm/database/models"
	"hexlm/internal/biztime"
	"hexlm/internal/kit"
	"hexlm/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
)

func clientPasswordFunctionBody(t *testing.T, functionName string) string {
	t.Helper()

	for _, path := range []string{
		"client_password_reset.go",
		"client_password_verification.go",
		"client_password_change.go",
		"client_password_forget.go",
	} {
		source, err := os.ReadFile(path)
		require.NoError(t, err)

		fileSet := token.NewFileSet()
		file, err := parser.ParseFile(fileSet, path, source, parser.ParseComments)
		require.NoError(t, err)

		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Name.Name != functionName {
				continue
			}

			start := fileSet.Position(fn.Pos()).Offset
			end := fileSet.Position(fn.End()).Offset
			return string(source[start:end])
		}
	}

	require.Fail(t, functionName+" function not found")
	return ""
}

func TestClientChangePasswordUsesServiceAndKeepsResponseShape(t *testing.T) {
	db, app, user, _ := setupClientAuthTestEnv(t)

	resp := invokeJSONHandler(t, ClientChangePassword, http.MethodPost, "/client/change-password", map[string]any{
		"username":       user.Username,
		"email_or_phone": user.Email,
		"old_password":   "secret",
		"new_password":   "NewSecret123",
		"device_id":      "device-change-password",
		"device_info":    "Windows 11",
		"client_version": "1.0.0",
	}, func(c *gin.Context, req *http.Request) {
		req.RemoteAddr = "127.0.0.40:12345"
		req.Header.Set("User-Agent", "HexLM-Test")
		c.Set("app", &app)
	})

	body := decodeJSONBody(t, resp)
	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, float64(100), body["code"])
	require.Equal(t, "改密成功", body["message"])

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.NoError(t, bcrypt.CompareHashAndPassword([]byte(storedUser.PasswordHash), []byte("NewSecret123")))
	require.Error(t, bcrypt.CompareHashAndPassword([]byte(storedUser.PasswordHash), []byte("secret")))

	var changeLog models.ChangePasswordLog
	require.NoError(t, db.Where("app_id = ? AND username = ? AND success = ?", app.AppID, user.Username, true).First(&changeLog).Error)
	require.Equal(t, user.Email, changeLog.EmailOrPhone)
	require.Equal(t, "device-change-password", changeLog.DeviceID)
	require.Equal(t, "Windows 11", changeLog.DeviceInfo)
	require.Equal(t, "127.0.0.40", changeLog.IP)
	require.Equal(t, "HexLM-Test", changeLog.UserAgent)
	require.Equal(t, "1.0.0", changeLog.ClientVersion)
	require.Empty(t, changeLog.FailReason)
}

func TestClientChangePasswordRejectsWeakNewPassword(t *testing.T) {
	db, app, user, _ := setupClientAuthTestEnv(t)

	resp := invokeJSONHandler(t, ClientChangePassword, http.MethodPost, "/client/change-password", map[string]any{
		"username":     user.Username,
		"old_password": "secret",
		"new_password": "secret123",
	}, func(c *gin.Context, req *http.Request) {
		c.Set("app", &app)
	})

	require.Contains(t, resp.Body.String(), "8-16 位")

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.NoError(t, bcrypt.CompareHashAndPassword([]byte(storedUser.PasswordHash), []byte("secret")))
}

func TestClientChangePasswordWrongOldPasswordKeepsResponseShape(t *testing.T) {
	db, app, user, _ := setupClientAuthTestEnv(t)

	resp := invokeJSONHandler(t, ClientChangePassword, http.MethodPost, "/client/change-password", map[string]any{
		"username":       user.Username,
		"email_or_phone": user.Email,
		"old_password":   "wrong-secret",
		"new_password":   "NewSecret123",
		"device_id":      "device-change-password",
		"device_info":    "Windows 11",
		"client_version": "1.0.0",
	}, func(c *gin.Context, req *http.Request) {
		req.RemoteAddr = "127.0.0.41:12345"
		req.Header.Set("User-Agent", "HexLM-Test")
		c.Set("app", &app)
	})

	body := decodeJSONBody(t, resp)
	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, float64(202), body["code"])
	require.Equal(t, "旧密码不正确", body["message"])

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.NoError(t, bcrypt.CompareHashAndPassword([]byte(storedUser.PasswordHash), []byte("secret")))

	var changeLog models.ChangePasswordLog
	require.NoError(t, db.Where("app_id = ? AND username = ? AND success = ?", app.AppID, user.Username, false).First(&changeLog).Error)
	require.Equal(t, "旧的密码不正确", changeLog.FailReason)
	require.Equal(t, "device-change-password", changeLog.DeviceID)
}

func TestClientChangePasswordDoesNotDirectlyUseCoreDBForServiceWork(t *testing.T) {
	body := clientPasswordFunctionBody(t, "ClientChangePassword")
	require.Contains(t, body, "CheckChangePassword")
	require.Contains(t, body, "UpdateChangePassword")
	require.NotContains(t, body, `core.DB.Where("app_id = ? AND username = ?"`)
	require.NotContains(t, body, `core.DB.Where("user_id = ?"`)
	require.NotContains(t, body, `"password_hash": string(hashedPassword)`)
	require.NotContains(t, body, "bcrypt.CompareHashAndPassword")
	require.NotContains(t, body, "bcrypt.GenerateFromPassword")
}

func TestCreateChangePasswordLogUsesService(t *testing.T) {
	body := clientPasswordFunctionBody(t, "CreateChangePasswordLog")
	require.Contains(t, body, "CreateChangePasswordLog")
	require.Contains(t, body, "serviceProvider().ClientAuth()")
	require.NotContains(t, body, "core.DB.Create")
}

func TestClientForgetPasswordUsesServiceAndKeepsResponseShape(t *testing.T) {
	db, app, user, _ := setupClientAuthTestEnv(t)

	resp := invokeJSONHandler(t, ClientForgetPassword, http.MethodPost, "/client/forget-password", map[string]any{
		"username":       user.Username,
		"email_or_phone": user.Email,
		"new_password":   "ForgetSecret123",
		"device_id":      "device-forget-password",
		"device_info":    "Windows 11",
		"client_version": "1.0.0",
	}, func(c *gin.Context, req *http.Request) {
		req.RemoteAddr = "127.0.0.42:12345"
		req.Header.Set("User-Agent", "HexLM-Test")
		c.Set("app", &app)
	})

	body := decodeJSONBody(t, resp)
	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, float64(100), body["code"])
	require.Equal(t, "忘密成功", body["message"])

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.NoError(t, bcrypt.CompareHashAndPassword([]byte(storedUser.PasswordHash), []byte("ForgetSecret123")))
	require.Error(t, bcrypt.CompareHashAndPassword([]byte(storedUser.PasswordHash), []byte("secret")))

	var forgetLog models.ForgetPasswordLog
	require.NoError(t, db.Where("app_id = ? AND username = ? AND success = ?", app.AppID, user.Username, true).First(&forgetLog).Error)
	require.Equal(t, user.Email, forgetLog.EmailOrPhone)
	require.Equal(t, "device-forget-password", forgetLog.DeviceID)
	require.Equal(t, "Windows 11", forgetLog.DeviceInfo)
	require.Equal(t, "127.0.0.42", forgetLog.IP)
	require.Equal(t, "HexLM-Test", forgetLog.UserAgent)
	require.Equal(t, "1.0.0", forgetLog.ClientVersion)
	require.Empty(t, forgetLog.FailReason)
}

func TestClientForgetPasswordRejectsWeakNewPassword(t *testing.T) {
	db, app, user, _ := setupClientAuthTestEnv(t)

	resp := invokeJSONHandler(t, ClientForgetPassword, http.MethodPost, "/client/forget-password", map[string]any{
		"username":       user.Username,
		"email_or_phone": user.Email,
		"new_password":   "secret123",
	}, func(c *gin.Context, req *http.Request) {
		c.Set("app", &app)
	})

	require.Contains(t, resp.Body.String(), "8-16 位")

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.NoError(t, bcrypt.CompareHashAndPassword([]byte(storedUser.PasswordHash), []byte("secret")))
}

func TestClientForgetPasswordWrongContactKeepsResponseShape(t *testing.T) {
	db, app, user, _ := setupClientAuthTestEnv(t)

	resp := invokeJSONHandler(t, ClientForgetPassword, http.MethodPost, "/client/forget-password", map[string]any{
		"username":       user.Username,
		"email_or_phone": "wrong@example.com",
		"new_password":   "ForgetSecret123",
		"device_id":      "device-forget-password",
		"device_info":    "Windows 11",
		"client_version": "1.0.0",
	}, func(c *gin.Context, req *http.Request) {
		req.RemoteAddr = "127.0.0.43:12345"
		req.Header.Set("User-Agent", "HexLM-Test")
		c.Set("app", &app)
	})

	body := decodeJSONBody(t, resp)
	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, float64(818), body["code"])
	require.Equal(t, "邮箱/手机不存在", body["message"])

	var storedUser models.LicenseUser
	require.NoError(t, db.Where("user_id = ?", user.UserID).First(&storedUser).Error)
	require.NoError(t, bcrypt.CompareHashAndPassword([]byte(storedUser.PasswordHash), []byte("secret")))

	var forgetLog models.ForgetPasswordLog
	require.NoError(t, db.Where("app_id = ? AND username = ? AND success = ?", app.AppID, user.Username, false).First(&forgetLog).Error)
	require.Equal(t, "邮箱/手机不存在", forgetLog.FailReason)
	require.Equal(t, "device-forget-password", forgetLog.DeviceID)
}

func TestClientForgetPasswordDoesNotDirectlyUseCoreDBForServiceWork(t *testing.T) {
	body := clientPasswordFunctionBody(t, "ClientForgetPassword")
	require.Contains(t, body, "CheckForgetPassword")
	require.Contains(t, body, "ValidateForgetPasswordContact")
	require.Contains(t, body, "UpdateForgetPassword")
	require.NotContains(t, body, `core.DB.Where("app_id = ? AND username = ?"`)
	require.NotContains(t, body, `"password_hash": string(hashedPassword)`)
	require.NotContains(t, body, "bcrypt.GenerateFromPassword")
}

func TestCreateForgetPasswordLogUsesService(t *testing.T) {
	body := clientPasswordFunctionBody(t, "CreateForgetPasswordLog")
	require.Contains(t, body, "CreateForgetPasswordLog")
	require.Contains(t, body, "serviceProvider().ClientAuth()")
	require.NotContains(t, body, "core.DB.Create")
}

func TestClientResetRequestUsesServiceAndKeepsResponseShape(t *testing.T) {
	_, app, user, _ := setupClientAuthTestEnv(t)
	app.AuthMethods = "manual"
	app.ResetDailyLimit = 5

	resp := invokeJSONHandler(t, ClientResetRequest, http.MethodPost, "/client/reset/request", map[string]any{
		"username": user.Username,
	}, func(c *gin.Context, req *http.Request) {
		c.Set("app", &app)
	})

	body := decodeJSONBody(t, resp)
	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, float64(100), body["code"])
	data, ok := body["data"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, user.UserID, data["user_id"])
	require.Equal(t, user.Username, data["username"])
	methods, ok := data["methods"].([]any)
	require.True(t, ok)
	require.Len(t, methods, 1)
	method, ok := methods[0].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "manual", method["method"])
}

func TestClientResetRequestMissingUserKeepsResponseShape(t *testing.T) {
	_, app, _, _ := setupClientAuthTestEnv(t)
	app.AuthMethods = "manual"
	app.ResetDailyLimit = 5

	resp := invokeJSONHandler(t, ClientResetRequest, http.MethodPost, "/client/reset/request", map[string]any{
		"username": "missing_user",
	}, func(c *gin.Context, req *http.Request) {
		c.Set("app", &app)
	})

	body := decodeJSONBody(t, resp)
	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, float64(406), body["code"])
	require.Equal(t, "用户不存在", body["message"])
}

func TestClientResetRequestLockedUserKeepsResponseShape(t *testing.T) {
	db, app, user, _ := setupClientAuthTestEnv(t)
	app.AuthMethods = "manual"
	app.ResetDailyLimit = 5
	lockedUntil := time.Now().Add(31 * time.Minute)
	require.NoError(t, db.Model(&models.LicenseUser{}).
		Where("user_id = ?", user.UserID).
		Update("locked_until", lockedUntil).Error)

	resp := invokeJSONHandler(t, ClientResetRequest, http.MethodPost, "/client/reset/request", map[string]any{
		"username": user.Username,
	}, func(c *gin.Context, req *http.Request) {
		c.Set("app", &app)
	})

	body := decodeJSONBody(t, resp)
	require.Equal(t, http.StatusForbidden, resp.Code)
	require.Equal(t, float64(810), body["code"])
	require.Equal(t, "操作过于频繁，请稍后再试", body["error"])
	data, ok := body["data"].(map[string]any)
	require.True(t, ok)
	require.GreaterOrEqual(t, data["locked_minutes"], float64(29))
}

func TestClientResetRequestDoesNotDirectlyUseCoreDBForServiceWork(t *testing.T) {
	body := clientPasswordFunctionBody(t, "ClientResetRequest")
	require.Contains(t, body, "CheckResetRequest")
	require.NotContains(t, body, `core.DB.Where("app_id = ? AND username = ?"`)
	require.NotContains(t, body, "models.UserStatusBanned")
	require.NotContains(t, body, "LockedUntil")
	require.NotContains(t, body, "app.ResetDailyLimit")
}

func TestClientSendResetCodeUsesServiceAndKeepsResponseShape(t *testing.T) {
	env := setupManualResetTestEnv(t)
	configureEmailResetTest(t, env, nil)

	resp := invokeJSONHandler(t, ClientSendResetCode, http.MethodPost, "/client/reset/send-code", map[string]any{
		"username": env.user.Username,
		"method":   "email",
	}, func(c *gin.Context, req *http.Request) {
		c.Set("app", &env.app)
	})

	body := decodeJSONBody(t, resp)
	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, float64(100), body["code"])
	require.Equal(t, "验证码已发送", body["message"])

	var emailLog models.EmailLog
	require.NoError(t, env.db.Where("to_user_id = ? AND to_email = ?", env.user.UserID, env.user.Email).First(&emailLog).Error)
	require.Equal(t, env.app.AppID, emailLog.AppID)
	require.Equal(t, env.user.Username, emailLog.ToUsername)
	require.Equal(t, models.EmailStatusSuccess, emailLog.Status)
	require.Equal(t, "password_reset", emailLog.Template)
	require.NotEmpty(t, emailLog.VerifyCode)
}

func TestClientSendResetCodeReservesPendingDeliveryBeforeCallingProvider(t *testing.T) {
	env := setupManualResetTestEnv(t)
	configureEmailResetTest(t, env, nil)
	env.app.ResetCodeCooldown = 60

	providerEntered := make(chan struct{}, 2)
	releaseProvider := make(chan struct{})
	previousSendMail := smtpSendMail
	smtpSendMail = func(addr string, auth smtp.Auth, from string, to []string, msg []byte) error {
		providerEntered <- struct{}{}
		<-releaseProvider
		return previousSendMail(addr, auth, from, to, msg)
	}
	t.Cleanup(func() { smtpSendMail = previousSendMail })

	responses := make(chan *httptest.ResponseRecorder, 2)
	invokeSend := func() {
		responses <- invokeJSONHandler(t, ClientSendResetCode, http.MethodPost, "/client/reset/send-code", map[string]any{
			"username": env.user.Username,
			"method":   "email",
		}, func(c *gin.Context, req *http.Request) {
			c.Set("app", &env.app)
		})
	}

	go invokeSend()
	select {
	case <-providerEntered:
	case <-time.After(time.Second):
		t.Fatal("first reset-code request did not reach the provider")
	}

	go invokeSend()
	select {
	case <-providerEntered:
		close(releaseProvider)
		<-responses
		<-responses
		t.Fatal("second reset-code request reached the provider despite the pending reservation")
	case secondResponse := <-responses:
		secondBody := decodeJSONBody(t, secondResponse)
		require.Equal(t, http.StatusTooManyRequests, secondResponse.Code)
		require.Equal(t, float64(kit.CodeRateLimited), secondBody["code"])
		close(releaseProvider)
		firstResponse := <-responses
		require.Equal(t, http.StatusOK, firstResponse.Code)
	}
}

func TestSEC002DisabledResetMethodDoesNotSendCode(t *testing.T) {
	env := setupManualResetTestEnv(t)

	resp := invokeJSONHandler(t, ClientSendResetCode, http.MethodPost, "/client/reset/send-code", map[string]any{
		"username": env.user.Username,
		"method":   "email",
	}, func(c *gin.Context, req *http.Request) {
		c.Set("app", &env.app)
	})

	body := decodeJSONBody(t, resp)
	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, float64(kit.CodeUnsupportedVerification), body["code"])
	require.Equal(t, "不支持的验证方式", body["message"])

	var emailLogCount int64
	require.NoError(t, env.db.Model(&models.EmailLog{}).
		Where("app_id = ? AND to_user_id = ?", env.app.AppID, env.user.UserID).
		Count(&emailLogCount).Error)
	require.Zero(t, emailLogCount)
}

func TestClientSendResetCodeRejectsEnabledNonSendableMethod(t *testing.T) {
	env := setupManualResetTestEnv(t)
	env.app.AuthMethods = "device"

	resp := invokeJSONHandler(t, ClientSendResetCode, http.MethodPost, "/client/reset/send-code", map[string]any{
		"username": env.user.Username,
		"method":   "device",
	}, func(c *gin.Context, req *http.Request) {
		c.Set("app", &env.app)
	})

	body := decodeJSONBody(t, resp)
	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, float64(kit.CodeUnsupportedVerification), body["code"])
	require.Equal(t, "不支持的验证方式", body["message"])

	var emailLogCount int64
	require.NoError(t, env.db.Model(&models.EmailLog{}).
		Where("app_id = ? AND to_user_id = ?", env.app.AppID, env.user.UserID).
		Count(&emailLogCount).Error)
	require.Zero(t, emailLogCount)

	var smsLogCount int64
	require.NoError(t, env.db.Model(&models.SMSLog{}).
		Where("app_id = ? AND to_user_id = ?", env.app.AppID, env.user.UserID).
		Count(&smsLogCount).Error)
	require.Zero(t, smsLogCount)
}

func TestSEC002EmptyResetMethodDoesNotSendCode(t *testing.T) {
	env := setupManualResetTestEnv(t)

	resp := invokeJSONHandler(t, ClientSendResetCode, http.MethodPost, "/client/reset/send-code", map[string]any{
		"username": env.user.Username,
		"method":   "",
	}, func(c *gin.Context, req *http.Request) {
		c.Set("app", &env.app)
	})

	body := decodeJSONBody(t, resp)
	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, float64(kit.CodeUnsupportedVerification), body["code"])
	require.Equal(t, "不支持的验证方式", body["message"])

	var emailLogCount int64
	require.NoError(t, env.db.Model(&models.EmailLog{}).
		Where("app_id = ? AND to_user_id = ?", env.app.AppID, env.user.UserID).
		Count(&emailLogCount).Error)
	require.Zero(t, emailLogCount)

	var smsLogCount int64
	require.NoError(t, env.db.Model(&models.SMSLog{}).
		Where("app_id = ? AND to_user_id = ?", env.app.AppID, env.user.UserID).
		Count(&smsLogCount).Error)
	require.Zero(t, smsLogCount)
}

func TestClientSendResetCodeCooldownKeepsResponseShape(t *testing.T) {
	env := setupManualResetTestEnv(t)
	env.app.AuthMethods = "email"
	env.app.ResetCodeCooldown = 60
	require.NoError(t, env.db.Create(&models.EmailLog{
		AppID:      env.app.AppID,
		ToUserID:   env.user.UserID,
		ToUsername: env.user.Username,
		ToEmail:    env.user.Email,
		Subject:    "code",
		Status:     models.EmailStatusSuccess,
		CreatedAt:  time.Now().Add(-10 * time.Second),
	}).Error)

	resp := invokeJSONHandler(t, ClientSendResetCode, http.MethodPost, "/client/reset/send-code", map[string]any{
		"username": env.user.Username,
		"method":   "email",
	}, func(c *gin.Context, req *http.Request) {
		c.Set("app", &env.app)
	})

	body := decodeJSONBody(t, resp)
	require.Equal(t, http.StatusTooManyRequests, resp.Code)
	require.Equal(t, float64(109), body["code"])
	require.Equal(t, "请求过于频繁", body["error"])
	data, ok := body["data"].(map[string]any)
	require.True(t, ok)
	require.GreaterOrEqual(t, data["cooldown"], float64(45))
}

func TestClientSendResetCodeMissingUserKeepsResponseShape(t *testing.T) {
	env := setupManualResetTestEnv(t)
	env.app.AuthMethods = "email"

	resp := invokeJSONHandler(t, ClientSendResetCode, http.MethodPost, "/client/reset/send-code", map[string]any{
		"username": "missing_user",
		"method":   "email",
	}, func(c *gin.Context, req *http.Request) {
		c.Set("app", &env.app)
	})

	body := decodeJSONBody(t, resp)
	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, float64(406), body["code"])
	require.Equal(t, "用户不存在", body["message"])
}

func TestClientSendResetCodeDoesNotDirectlyUseCoreDBForServiceWork(t *testing.T) {
	body := clientPasswordFunctionBody(t, "ClientSendResetCode")
	require.Contains(t, body, "ReserveResetCodeSend")
	require.NotContains(t, body, `core.DB.Where("app_id = ? AND username = ?"`)
	require.NotContains(t, body, "models.UserStatusBanned")
	require.NotContains(t, body, "LockedUntil")
	require.NotContains(t, body, "checkSendCooldown")
	require.NotContains(t, body, "checkDailyLimit")
}

func TestClientResetPasswordDelegatesAtomicTokenClaimToService(t *testing.T) {
	body := clientPasswordFunctionBody(t, "ClientResetPassword")
	require.Contains(t, body, "authService.ResetPassword(")
	require.NotContains(t, body, "CheckResetPassword(")
	require.NotContains(t, body, "CommitResetPassword(")
}

func TestClientVerifyResetUsesServiceAndKeepsResponseShape(t *testing.T) {
	env := setupManualResetTestEnv(t)
	expiresAt := time.Now().Add(1 * time.Hour)
	require.NoError(t, env.db.Model(&env.user).Updates(map[string]any{
		"pending_verify_code":    mustEncodePendingCredential(t, "MANUAL", "manual-code"),
		"pending_verify_expires": expiresAt,
		"reset_fail_count":       2,
	}).Error)

	resp := invokeJSONHandler(t, ClientVerifyReset, http.MethodPost, "/client/reset/verify", map[string]any{
		"username": env.user.Username,
		"method":   "manual",
		"code":     "manual-code",
	}, func(c *gin.Context, req *http.Request) {
		c.Set("app", &env.app)
	})

	body := decodeJSONBody(t, resp)
	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, float64(100), body["code"])
	require.Equal(t, "验证成功", body["message"])
	data, ok := body["data"].(map[string]any)
	require.True(t, ok)
	resetToken, ok := data["reset_token"].(string)
	require.True(t, ok)
	require.NotEmpty(t, resetToken)
	require.Equal(t, float64(900), data["expires_in"])

	var storedUser models.LicenseUser
	require.NoError(t, env.db.Where("user_id = ?", env.user.UserID).First(&storedUser).Error)
	require.NotContains(t, storedUser.PendingVerifyCode, resetToken)
	require.True(t, kit.VerifyEncodedCredential(storedUser.PendingVerifyCode, "RESET", resetToken))
	require.NotNil(t, storedUser.PendingVerifyExpires)
	require.Zero(t, storedUser.ResetFailCount)
}

func TestSEC002DisabledResetMethodDoesNotIssueToken(t *testing.T) {
	env := setupManualResetTestEnv(t)
	env.app.AuthMethods = "email"
	expiresAt := time.Now().Add(time.Hour)
	pendingCode := mustEncodePendingCredential(t, "MANUAL", "manual-code")
	require.NoError(t, env.db.Model(&env.user).Updates(map[string]any{
		"pending_verify_code":    pendingCode,
		"pending_verify_expires": expiresAt,
		"reset_fail_count":       2,
	}).Error)

	resp := invokeJSONHandler(t, ClientVerifyReset, http.MethodPost, "/client/reset/verify", map[string]any{
		"username": env.user.Username,
		"method":   "manual",
		"code":     "manual-code",
	}, func(c *gin.Context, req *http.Request) {
		c.Set("app", &env.app)
	})

	body := decodeJSONBody(t, resp)
	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, float64(kit.CodeUnsupportedVerification), body["code"])
	require.Equal(t, "不支持的验证方式", body["message"])

	var storedUser models.LicenseUser
	require.NoError(t, env.db.Where("user_id = ?", env.user.UserID).First(&storedUser).Error)
	require.Equal(t, pendingCode, storedUser.PendingVerifyCode)
	require.NotNil(t, storedUser.PendingVerifyExpires)
	require.Equal(t, 2, storedUser.ResetFailCount)
}

func TestSEC002EmptyResetMethodDoesNotIssueToken(t *testing.T) {
	env := setupManualResetTestEnv(t)
	expiresAt := time.Now().Add(time.Hour)
	pendingCode := mustEncodePendingCredential(t, "MANUAL", "empty-method")
	require.NoError(t, env.db.Model(&env.user).Updates(map[string]any{
		"pending_verify_code":    pendingCode,
		"pending_verify_expires": expiresAt,
		"reset_fail_count":       2,
	}).Error)

	resp := invokeJSONHandler(t, ClientVerifyReset, http.MethodPost, "/client/reset/verify", map[string]any{
		"username": env.user.Username,
		"method":   "",
	}, func(c *gin.Context, req *http.Request) {
		c.Set("app", &env.app)
	})

	body := decodeJSONBody(t, resp)
	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, float64(kit.CodeUnsupportedVerification), body["code"])
	require.Equal(t, "不支持的验证方式", body["message"])

	var storedUser models.LicenseUser
	require.NoError(t, env.db.Where("user_id = ?", env.user.UserID).First(&storedUser).Error)
	require.Equal(t, pendingCode, storedUser.PendingVerifyCode)
	require.NotNil(t, storedUser.PendingVerifyExpires)
	require.WithinDuration(t, expiresAt, *storedUser.PendingVerifyExpires, time.Second)
	require.Equal(t, 2, storedUser.ResetFailCount)
}

func TestClientVerifyResetMissingUserKeepsResponseShape(t *testing.T) {
	env := setupManualResetTestEnv(t)

	resp := invokeJSONHandler(t, ClientVerifyReset, http.MethodPost, "/client/reset/verify", map[string]any{
		"username": "missing_user",
		"method":   "manual",
		"code":     "manual-code",
	}, func(c *gin.Context, req *http.Request) {
		c.Set("app", &env.app)
	})

	body := decodeJSONBody(t, resp)
	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, float64(kit.CodeUserNotExist), body["code"])
	require.Equal(t, "用户不存在", body["message"])
}

func TestClientVerifyResetCardInvalidKeepsResponseShape(t *testing.T) {
	env := setupManualResetTestEnv(t)
	env.app.AuthMethods = "card"
	otherUserID := "other-card-owner"
	require.NoError(t, env.db.Create(&models.Card{
		AppID:     env.app.AppID,
		Code:      "CARD-NOT-MINE",
		Type:      "month",
		UsageType: models.CardUsageLogin,
		Status:    models.CardStatusBound,
		UsedBy:    &otherUserID,
	}).Error)

	resp := invokeJSONHandler(t, ClientVerifyReset, http.MethodPost, "/client/reset/verify", map[string]any{
		"username":  env.user.Username,
		"method":    "card",
		"card_code": "CARD-NOT-MINE",
	}, func(c *gin.Context, req *http.Request) {
		c.Set("app", &env.app)
	})

	body := decodeJSONBody(t, resp)
	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, float64(kit.CodeCardInvalid), body["code"])
	require.Equal(t, "卡密无效或不属于该用户", body["message"])
}

func TestClientVerifyResetDoesNotDirectlyUseCoreDBForServiceWork(t *testing.T) {
	body := clientPasswordFunctionBody(t, "ClientVerifyReset")
	require.Contains(t, body, "CheckResetVerifyGate")
	require.Contains(t, body, "ValidateResetVerifyCard")
	require.Contains(t, body, "StoreResetToken")
	require.NotContains(t, body, `core.DB.Where("app_id = ? AND username = ?"`)
	require.NotContains(t, body, `core.DB.Where("app_id = ? AND code = ? AND used_by = ?"`)
	require.NotContains(t, body, `"pending_verify_code":`)
	require.NotContains(t, body, "models.UserStatusBanned")
	require.NotContains(t, body, "models.Card")
}

func TestResolveResetVerifyGateRejectsMalformedResults(t *testing.T) {
	tests := []struct {
		name   string
		result *services.ResetVerifyGateResult
		code   kit.ErrorCode
	}{
		{name: "nil result", result: nil, code: kit.CodeSystemError},
		{name: "unsupported failure", result: &services.ResetVerifyGateResult{Failure: services.ResetVerifyGateFailureUnsupportedMethod}, code: kit.CodeUnsupportedVerification},
		{name: "unknown failure", result: &services.ResetVerifyGateResult{Failure: services.ResetVerifyGateFailure("future_failure")}, code: kit.CodeUnsupportedVerification},
		{name: "missing user", result: &services.ResetVerifyGateResult{Failure: services.ResetVerifyGateFailureNone}, code: kit.CodeUnsupportedVerification},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(response)

			user, ok := resolveResetVerifyGate(c, tt.result)
			require.False(t, ok)
			require.Nil(t, user)
			assertBusinessError(t, response, tt.code, kit.GetErrorMessage(tt.code))
		})
	}
}

func TestClientResetPasswordUsesServiceAndKeepsResponseShape(t *testing.T) {
	env := setupManualResetTestEnv(t)
	session := createOnlineSession(t, env.db, env.app.AppID, env.user.UserID)
	expiresAt := time.Now().Add(15 * time.Minute)
	resetLockedUntil := time.Now().Add(30 * time.Minute)
	require.NoError(t, env.db.Model(&env.user).Updates(map[string]any{
		"pending_verify_code":    mustEncodePendingCredential(t, "RESET", "valid-token"),
		"pending_verify_expires": expiresAt,
		"reset_fail_count":       2,
		"reset_locked_until":     resetLockedUntil,
	}).Error)

	resp := invokeJSONHandler(t, ClientResetPassword, http.MethodPost, "/client/reset/password", map[string]any{
		"username":     env.user.Username,
		"reset_token":  "valid-token",
		"new_password": "Reset123A",
	}, func(c *gin.Context, req *http.Request) {
		c.Set("app", &env.app)
	})

	body := decodeJSONBody(t, resp)
	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, float64(100), body["code"])
	require.Equal(t, "密码重置成功，请重新登录", body["message"])

	var storedUser models.LicenseUser
	require.NoError(t, env.db.Where("user_id = ?", env.user.UserID).First(&storedUser).Error)
	require.NoError(t, bcrypt.CompareHashAndPassword([]byte(storedUser.PasswordHash), []byte("Reset123A")))
	require.Empty(t, storedUser.PendingVerifyCode)
	require.Nil(t, storedUser.PendingVerifyExpires)
	require.Zero(t, storedUser.ResetFailCount)
	require.Nil(t, storedUser.ResetLockedUntil)
	require.NotNil(t, storedUser.LastResetAt)

	sessionAfterReset := reloadSession(t, env.db, session.SessionID)
	require.Equal(t, models.SessionStatusOffline, sessionAfterReset.Status)
}

func TestClientResetPasswordRejectsWeakNewPassword(t *testing.T) {
	env := setupManualResetTestEnv(t)
	expiresAt := time.Now().Add(15 * time.Minute)
	require.NoError(t, env.db.Model(&env.user).Updates(map[string]any{
		"pending_verify_code":    mustEncodePendingCredential(t, "RESET", "valid-token"),
		"pending_verify_expires": expiresAt,
	}).Error)

	resp := invokeJSONHandler(t, ClientResetPassword, http.MethodPost, "/client/reset/password", map[string]any{
		"username":     env.user.Username,
		"reset_token":  "valid-token",
		"new_password": "secret123",
	}, func(c *gin.Context, req *http.Request) {
		c.Set("app", &env.app)
	})

	require.Contains(t, resp.Body.String(), "8-16 位")

	user := reloadLicenseUser(t, env.db, env.user.UserID)
	require.NoError(t, bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte("OldPass123")))
}

func TestClientResetPasswordInvalidTokenKeepsResponseShape(t *testing.T) {
	env := setupManualResetTestEnv(t)
	expiresAt := time.Now().Add(15 * time.Minute)
	require.NoError(t, env.db.Model(&env.user).Updates(map[string]any{
		"pending_verify_code":    mustEncodePendingCredential(t, "RESET", "valid-token"),
		"pending_verify_expires": expiresAt,
	}).Error)

	resp := invokeJSONHandler(t, ClientResetPassword, http.MethodPost, "/client/reset/password", map[string]any{
		"username":     env.user.Username,
		"reset_token":  "wrong-token",
		"new_password": "Reset123A",
	}, func(c *gin.Context, req *http.Request) {
		c.Set("app", &env.app)
	})

	body := decodeJSONBody(t, resp)
	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, float64(kit.CodeResetTokenInvalid), body["code"])
	require.Equal(t, "重置令牌无效", body["message"])
}

func TestClientResetPasswordPrioritizesInvalidTokenOverPasswordValidation(t *testing.T) {
	env := setupManualResetTestEnv(t)
	expiresAt := time.Now().Add(15 * time.Minute)
	require.NoError(t, env.db.Model(&models.LicenseUser{}).Where("user_id = ?", env.user.UserID).Updates(map[string]any{
		"pending_verify_code":    mustEncodePendingCredential(t, "RESET", "valid-token"),
		"pending_verify_expires": expiresAt,
	}).Error)

	resp := invokeJSONHandler(t, ClientResetPassword, http.MethodPost, "/client/reset/password", map[string]any{
		"username":     env.user.Username,
		"reset_token":  "wrong-token",
		"new_password": "weak",
	}, func(c *gin.Context, req *http.Request) {
		c.Set("app", &env.app)
	})

	body := decodeJSONBody(t, resp)
	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, float64(kit.CodeResetTokenInvalid), body["code"])
	require.Equal(t, "重置令牌无效", body["message"])
}

func TestClientResetPasswordDoesNotDirectlyUseCoreDBForServiceWork(t *testing.T) {
	body := clientPasswordFunctionBody(t, "ClientResetPassword")
	require.Contains(t, body, "ResetPassword")
	require.NotContains(t, body, "CheckResetPassword")
	require.NotContains(t, body, "CommitResetPassword")
	require.NotContains(t, body, "ValidateAccountPassword")
	require.NotContains(t, body, `core.DB.Where("app_id = ? AND username = ?"`)
	require.NotContains(t, body, `"password_hash":`)
	require.NotContains(t, body, `"pending_verify_code":`)
	require.NotContains(t, body, "models.Session")
	require.NotContains(t, body, "SessionStatusOffline")
}

func TestSendVerificationCodeCooldownKeepsResponseShape(t *testing.T) {
	env := setupManualResetTestEnv(t)
	env.app.CaptchaScenes = "register"
	env.app.ResetCodeCooldown = 60
	env.app.ResetCodeDailyLimit = 5
	require.NoError(t, env.db.Where("key = ?", models.ConfigEmailEnabled).Assign(models.SystemConfig{
		ID:       models.ConfigEmailEnabled,
		Key:      models.ConfigEmailEnabled,
		Value:    "true",
		Category: "email",
	}).FirstOrCreate(&models.SystemConfig{}).Error)
	require.NoError(t, env.db.Create(&models.VerificationCode{
		AppID:     env.app.AppID,
		Code:      "123456",
		Type:      "register",
		Target:    "cooldown@example.com",
		ExpiresAt: time.Now().Add(10 * time.Minute),
		CreatedAt: time.Now().Add(-10 * time.Second),
	}).Error)

	resp := invokeJSONHandler(t, SendVerificationCode, http.MethodPost, "/client/verification/send", map[string]any{
		"type":   "register",
		"target": "cooldown@example.com",
	}, func(c *gin.Context, req *http.Request) {
		c.Set("app", &env.app)
	})

	body := decodeJSONBody(t, resp)
	require.Equal(t, http.StatusTooManyRequests, resp.Code)
	require.Equal(t, float64(kit.CodeRateLimited), body["code"])
	require.Equal(t, "验证码发送过于频繁，请60秒后再试", body["error"])
	data, ok := body["data"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, float64(60), data["cooldown"])
}

func TestSendVerificationCodeDailyLimitKeepsResponseShape(t *testing.T) {
	env := setupManualResetTestEnv(t)
	env.app.CaptchaScenes = "register"
	env.app.ResetCodeCooldown = 0
	env.app.ResetCodeDailyLimit = 1
	require.NoError(t, env.db.Where("key = ?", models.ConfigEmailEnabled).Assign(models.SystemConfig{
		ID:       models.ConfigEmailEnabled,
		Key:      models.ConfigEmailEnabled,
		Value:    "true",
		Category: "email",
	}).FirstOrCreate(&models.SystemConfig{}).Error)

	now := time.Now()
	createdAt := now.Add(-time.Minute)
	todayStart := biztime.GetBizDayStart(now).In(now.Location())
	if createdAt.Before(todayStart) {
		createdAt = todayStart
	}
	require.NoError(t, env.db.Create(&models.VerificationCode{
		AppID:     env.app.AppID,
		Code:      "123456",
		Type:      "register",
		Target:    "daily@example.com",
		ExpiresAt: now.Add(10 * time.Minute),
		CreatedAt: createdAt,
	}).Error)

	resp := invokeJSONHandler(t, SendVerificationCode, http.MethodPost, "/client/verification/send", map[string]any{
		"type":   "register",
		"target": "daily@example.com",
	}, func(c *gin.Context, req *http.Request) {
		c.Set("app", &env.app)
	})

	body := decodeJSONBody(t, resp)
	require.Equal(t, http.StatusTooManyRequests, resp.Code)
	require.Equal(t, float64(kit.CodeVerificationDailyLimit), body["code"])
	require.Equal(t, "今日验证码发送次数已达上限（1次）", body["error"])
	data, ok := body["data"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, float64(1), data["daily_limit"])
}

func TestSendVerificationCodeDoesNotDirectlyUseCoreDBForServiceWork(t *testing.T) {
	body := clientPasswordFunctionBody(t, "SendVerificationCode")
	require.Contains(t, body, "ReserveVerificationCode")
	require.Contains(t, body, "PublishVerificationCode")
	require.Contains(t, body, "FailVerificationCode")
	require.NotContains(t, body, "core.DB")
	require.NotContains(t, body, "models.VerificationCode")
	require.NotContains(t, body, "recentCount")
	require.NotContains(t, body, "dailyCount")
}

func TestVerifyVerificationCodeDoesNotDirectlyUseCoreDBForServiceWork(t *testing.T) {
	body := clientPasswordFunctionBody(t, "VerifyVerificationCode")
	require.Contains(t, body, "ConsumeVerificationCode")
	require.NotContains(t, body, "core.DB")
	require.NotContains(t, body, "models.VerificationCode")
	require.NotContains(t, body, "Order(")
	require.NotContains(t, body, `"used":`)
}
