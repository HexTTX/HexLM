/******************************************************************************
 *  File: api/strict_json_test.go
 *  Description: Unit tests for strict_json module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-20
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

func TestBindStrictJSONRejectsDuplicateKeys(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)
	context.Request = httptest.NewRequest(http.MethodPut, "/", strings.NewReader(`{"name":null,"name":"updated"}`))
	var request struct {
		Name *string `json:"name"`
	}
	require.ErrorContains(t, bindStrictJSON(context, &request), "duplicate field")
}

func TestBindStrictJSONRejectsNestedDuplicateKeys(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)
	context.Request = httptest.NewRequest(http.MethodPut, "/", strings.NewReader(`{"name":"updated","metadata":{"code":"first","code":"second"}}`))
	var request struct {
		Name     *string `json:"name"`
		Metadata any     `json:"metadata"`
	}
	require.ErrorContains(t, bindStrictJSON(context, &request), "duplicate field")
}

func TestBindStrictJSONUsesEncodingJSONFieldResolution(t *testing.T) {
	type Embedded struct {
		Name string `json:"name"`
	}
	type request struct {
		Embedded
		Ignored string `json:"-"`
		private string
	}
	gin.SetMode(gin.TestMode)
	for _, body := range []string{`{"NAME":"updated"}`, `{"name":"updated"}`} {
		recorder := httptest.NewRecorder()
		context, _ := gin.CreateTestContext(recorder)
		context.Request = httptest.NewRequest(http.MethodPut, "/", strings.NewReader(body))
		var payload request
		_ = payload.private // Keep the unexported field to verify strict unknown-field handling.
		require.NoError(t, bindStrictJSON(context, &payload))
		require.Equal(t, "updated", payload.Name)
	}

	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)
	context.Request = httptest.NewRequest(http.MethodPut, "/", strings.NewReader(`{"private":"ignored"}`))
	require.ErrorContains(t, bindStrictJSON(context, &request{}), "unknown field")
}
