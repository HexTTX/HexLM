/******************************************************************************
 *  File: internal/kit/response_i18n_boundary_test.go
 *  Description: Unit tests for response_i18n_boundary module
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

func TestContextualValidationErrorsUseEnglishTemplates(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)
	testCases := []struct {
		name    string
		handler gin.HandlerFunc
		code    ErrorCode
		message string
		reason  string
	}{
		{
			name:    "verification code",
			handler: func(c *gin.Context) { VerifyCodeInvalid(c) },
			code:    CodeVerificationCodeError,
			message: "Verification code is invalid or expired",
			reason:  ReasonCodeError,
		},
		{
			name:    "card owner",
			handler: func(c *gin.Context) { CardInvalidForUser(c) },
			code:    CodeCardInvalid,
			message: "Card is invalid or does not belong to this user",
			reason:  ReasonCardDisabled,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			router := gin.New()
			router.GET("/error", func(c *gin.Context) {
				SetLocaleToContext(c, "en-US")
				testCase.handler(c)
			})

			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/error", nil))

			var response BusinessResponse
			require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &response))
			require.Equal(t, testCase.code, response.Code)
			require.Equal(t, testCase.message, response.Message)
			require.Equal(t, testCase.reason, response.Reason)
		})
	}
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
