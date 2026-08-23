/******************************************************************************
 *  File: internal/middleware/locale_test.go
 *  Description: Unit tests for locale module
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

package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"hexlm/internal/i18n"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestLocaleMiddlewareResolvesAcceptLanguage(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(LocaleMiddleware())
	router.GET("/locale", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"locale": string(kit.LocaleFromContext(c))})
	})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/locale", nil)
	request.Header.Set("Accept-Language", "en-US,en;q=0.9")
	router.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)
	require.JSONEq(t, `{"locale":"en"}`, recorder.Body.String())
}

func TestLocaleMiddlewareKeepsConcurrentRequestsIsolated(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.Use(LocaleMiddleware())
	router.GET("/error", func(c *gin.Context) {
		kit.ParamError(c)
	})

	type result struct {
		message string
		err     error
	}
	runRequest := func(lang string) result {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, "/error", nil)
		request.Header.Set("Accept-Language", lang)
		router.ServeHTTP(recorder, request)
		var response kit.BusinessResponse
		err := json.Unmarshal(recorder.Body.Bytes(), &response)
		return result{message: response.Message, err: err}
	}

	var wg sync.WaitGroup
	results := make(chan result, 20)
	for i := 0; i < 10; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			results <- runRequest("en-US,en;q=0.9")
		}()
		go func() {
			defer wg.Done()
			results <- runRequest("zh-CN,zh;q=0.9")
		}()
	}
	wg.Wait()
	close(results)

	seen := map[string]int{}
	for result := range results {
		require.NoError(t, result.err)
		seen[result.message]++
	}
	require.Equal(t, 10, seen[i18n.GetMessage(i18n.LocaleEn, "invalid_params")])
	require.Equal(t, 10, seen["参数错误"])
}
