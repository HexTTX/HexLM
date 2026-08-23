package api

import (
	"net/http"
	"testing"

	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
)

func TestClientReportScriptErrorRejectsWhitespaceMessage(t *testing.T) {
	_, app, _, _ := setupClientAuthTestEnv(t)
	response := invokeJSONHandler(t, ClientReportScriptError, http.MethodPost, "/client/script-error", map[string]any{
		"message": " \t\n ",
	}, func(c *gin.Context, _ *http.Request) {
		c.Set("app", &app)
	})

	assertBusinessError(t, response, kit.CodeParamError, "参数错误")
}
