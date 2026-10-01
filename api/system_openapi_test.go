/******************************************************************************
 *  File: api/system_openapi_test.go
 *  Description: Unit tests for system_openapi module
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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestBuildOpenAPIDocumentIncludesCoreStructure(t *testing.T) {
	t.Parallel()

	document := BuildOpenAPIDocument()

	require.Equal(t, openAPIVersion, document["openapi"])
	info := requireGinH(t, document["info"])
	require.Equal(t, "HexLM API", info["title"])
	require.NotEmpty(t, info["version"])

	components := requireGinH(t, document["components"])
	securitySchemes := requireGinH(t, components["securitySchemes"])
	require.Contains(t, securitySchemes, "BearerAuth")
	require.NotContains(t, securitySchemes, "ClientSessionToken")
}

func TestBuildOpenAPIDocumentMapsPathsParametersAndSecurity(t *testing.T) {
	t.Parallel()

	paths := requireGinH(t, BuildOpenAPIDocument()["paths"])

	productsPath := requireGinH(t, paths["/api/shop/products"])
	productsGet := requireGinH(t, productsPath["get"])
	require.Equal(t, "获取商城商品", productsGet["summary"])
	require.Nil(t, productsGet["security"])

	withdrawPath := requireGinH(t, paths["/api/v1/cloud/pushes/{id}/withdraw"])
	withdrawPost := requireGinH(t, withdrawPath["post"])
	requireOpenAPIParameter(t, requireGinHList(t, withdrawPost["parameters"]), "id", "path", true)
	require.Equal(t, []gin.H{{"BearerAuth": []string{}}}, withdrawPost["security"])

	openAPIPath := requireGinH(t, paths["/api/v1/openapi.yaml"])
	openAPIGet := requireGinH(t, openAPIPath["get"])
	require.Equal(t, []gin.H{{"BearerAuth": []string{}}}, openAPIGet["security"])
}

func TestBuildOpenAPIDocumentMapsRequestAndResponseSchemas(t *testing.T) {
	t.Parallel()

	paths := requireGinH(t, BuildOpenAPIDocument()["paths"])
	updatePath := requireGinH(t, paths["/api/v1/cloud/functions/{id}"])
	updatePut := requireGinH(t, updatePath["put"])

	requestBody := requireGinH(t, updatePut["requestBody"])
	requestContent := requireGinH(t, requestBody["content"])
	requestJSON := requireGinH(t, requestContent["application/json"])
	requestSchema := requireGinH(t, requestJSON["schema"])
	require.Equal(t, "object", requestSchema["type"])
	require.Contains(t, requireGinH(t, requestSchema["properties"]), "code")
	require.Equal(t, "plain", updatePut["x-hexlm-request-payload-mode"])

	responses := requireGinH(t, updatePut["responses"])
	okResponse := requireGinH(t, responses["200"])
	responseContent := requireGinH(t, okResponse["content"])
	responseJSON := requireGinH(t, responseContent["application/json"])
	require.NotNil(t, responseJSON["schema"])
	require.Equal(t, "plain", updatePut["x-hexlm-response-payload-mode"])
	require.Nil(t, okResponse["headers"])
}

func TestGetOpenAPIYAMLReturnsYAMLDocument(t *testing.T) {
	gin.SetMode(gin.TestMode)

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)

	GetOpenAPIYAML(c)

	require.Equal(t, http.StatusOK, recorder.Code)
	require.True(t, strings.HasPrefix(recorder.Header().Get("Content-Type"), "application/yaml"))
	require.Equal(t, "no-store", recorder.Header().Get("Cache-Control"))

	var document map[string]any
	require.NoError(t, yaml.Unmarshal(recorder.Body.Bytes(), &document))
	require.Equal(t, openAPIVersion, document["openapi"])
	require.Contains(t, document, "paths")
}

func requireOpenAPIParameter(t *testing.T, parameters []gin.H, name, location string, required bool) {
	t.Helper()

	for _, parameter := range parameters {
		if parameter["name"] != name || parameter["in"] != location {
			continue
		}
		require.Equal(t, required, parameter["required"])
		return
	}

	t.Fatalf("OpenAPI parameter not found: %s in %s", name, location)
}

func requireGinH(t *testing.T, value any) gin.H {
	t.Helper()

	mapped, ok := value.(gin.H)
	require.True(t, ok, "expected gin.H, got %T", value)
	return mapped
}

func requireGinHList(t *testing.T, value any) []gin.H {
	t.Helper()

	items, ok := value.([]gin.H)
	require.True(t, ok, "expected []gin.H, got %T", value)
	return items
}
