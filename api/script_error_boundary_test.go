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

func TestClientReportScriptErrorRejectsInvalidSourceCoordinates(t *testing.T) {
	_, app, _, _ := setupClientAuthTestEnv(t)
	for _, coordinates := range []map[string]any{
		{"line_no": -1, "column_no": 1},
		{"line_no": 1, "column_no": -1},
		{"line_no": 1_000_001, "column_no": 1},
		{"line_no": 1, "column_no": 1_000_001},
	} {
		response := invokeJSONHandler(t, ClientReportScriptError, http.MethodPost, "/client/script-error", map[string]any{
			"message":   "script failure",
			"line_no":   coordinates["line_no"],
			"column_no": coordinates["column_no"],
		}, func(c *gin.Context, _ *http.Request) {
			c.Set("app", &app)
		})
		assertBusinessError(t, response, kit.CodeParamError, "参数错误")
	}
}
