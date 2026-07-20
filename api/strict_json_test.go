package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestBindStrictJSONRejectsUnknownFields(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)
	context.Request = httptest.NewRequest(http.MethodPut, "/", strings.NewReader(`{"name":"updated","user_id":"other-owner"}`))
	context.Request.Header.Set("Content-Type", "application/json")

	var request struct {
		Name *string `json:"name"`
	}
	err := bindStrictJSON(context, &request)

	require.Error(t, err)
	require.ErrorContains(t, err, "unknown field")
}

func TestBindStrictJSONRejectsMultipleValues(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)
	context.Request = httptest.NewRequest(http.MethodPut, "/", strings.NewReader(`{"name":"updated"}{"name":"second"}`))
	context.Request.Header.Set("Content-Type", "application/json")

	var request struct {
		Name *string `json:"name"`
	}
	err := bindStrictJSON(context, &request)

	require.Error(t, err)
}

func TestBindStrictJSONRequiresJSONObject(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, body := range []string{"null", "[]", `"value"`} {
		t.Run(body, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			context, _ := gin.CreateTestContext(recorder)
			context.Request = httptest.NewRequest(http.MethodPut, "/", strings.NewReader(body))
			context.Request.Header.Set("Content-Type", "application/json")

			var request struct {
				Name *string `json:"name"`
			}
			require.Error(t, bindStrictJSON(context, &request))
		})
	}
}
