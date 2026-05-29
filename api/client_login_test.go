package api

import (
	"net/http"
	"testing"

	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
)

func TestClientLoginRejectsMissingAppContext(t *testing.T) {
	gin.SetMode(gin.TestMode)

	resp := invokeJSONHandler(t, ClientLogin, http.MethodPost, "/client/login", map[string]any{
		"authCode":  "account_user",
		"password":  "secret",
		"device_id": "device-login",
	}, nil)

	assertBusinessError(t, resp, kit.CodeAppAuthFailed, "应用认证失败")
}

func TestClientLoginRejectsMissingAuthCodeBeforeModeDispatch(t *testing.T) {
	_, app, _, _ := setupClientAuthTestEnv(t)

	resp := invokeJSONHandler(t, ClientLogin, http.MethodPost, "/client/login", map[string]any{
		"password":  "secret",
		"device_id": "device-login",
	}, func(c *gin.Context, _ *http.Request) {
		c.Set("app", &app)
	})

	assertBusinessError(t, resp, kit.CodeParamError, "参数错误")
}
