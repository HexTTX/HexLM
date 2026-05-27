package kit

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestBusinessErrorKeepsChineseWithoutLocaleMiddleware(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.GET("/error", func(c *gin.Context) {
		ParamError(c)
	})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/error", nil)
	request.Header.Set("Accept-Language", "en-US,en;q=0.9")
	router.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)

	var response BusinessResponse
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &response))
	require.Equal(t, CodeParamError, response.Code)
	require.Equal(t, "参数错误", response.Message)
}

func TestBusinessErrorUsesLocaleFromContextForRegistryMessage(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.GET("/error", func(c *gin.Context) {
		SetLocaleToContext(c, "en-US")
		ParamError(c)
	})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/error", nil)
	router.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)

	var response BusinessResponse
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &response))
	require.Equal(t, CodeParamError, response.Code)
	require.Equal(t, "Invalid parameters", response.Message)
}

func TestBusinessErrorDoesNotTranslateDynamicMessage(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.GET("/error", func(c *gin.Context) {
		SetLocaleToContext(c, "en-US")
		ParamErrorWithMessage(c, "缺少应用ID")
	})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/error", nil)
	router.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)

	var response BusinessResponse
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &response))
	require.Equal(t, CodeParamError, response.Code)
	require.Equal(t, "缺少应用ID", response.Message)
}

func TestBusinessErrorCodeIncludesReason(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.GET("/error", func(c *gin.Context) {
		SetLocaleToContext(c, "en-US")
		BusinessErrorCode(c, CodeAppAuthFailed)
	})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/error", nil)
	router.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)

	var response BusinessResponse
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &response))
	require.Equal(t, CodeAppAuthFailed, response.Code)
	require.Equal(t, "Application authentication failed", response.Message)
	require.Equal(t, ReasonAppAuthFailed, response.Reason)
}

func TestBusinessErrorTemplateUsesLocalizedSafeArgs(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.GET("/error", func(c *gin.Context) {
		SetLocaleToContext(c, "en-US")
		BusinessErrorTemplate(c, CodeParamError, "缺少%s", "Missing %s", LocalizedArg("应用ID", "app ID"))
	})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/error", nil)
	router.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)

	var response BusinessResponse
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &response))
	require.Equal(t, CodeParamError, response.Code)
	require.Equal(t, "Missing app ID", response.Message)
	require.Equal(t, ReasonInvalidParams, response.Reason)
}

func TestBusinessErrorTemplateDoesNotExposeRawErrorWhenUsingSafeArgs(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.GET("/error", func(c *gin.Context) {
		SetLocaleToContext(c, "en-US")
		rawProviderError := "smtp password=secret failed"
		BusinessErrorTemplate(c, CodeSendFailed, "%s", "%s", LocalizedArg("发送失败", "Send failed"))
		_ = rawProviderError
	})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/error", nil)
	router.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)

	var response BusinessResponse
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &response))
	require.Equal(t, CodeSendFailed, response.Code)
	require.Equal(t, "Send failed", response.Message)
	require.NotContains(t, response.Message, "secret")
	require.Equal(t, "SEND_FAILED", response.Reason)
}
