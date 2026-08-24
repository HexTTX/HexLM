/******************************************************************************
 *  File: api/system_docs_sdk_coverage_test.go
 *  Description: Coverage tests for SDK documentation metadata responses
 ******************************************************************************/

package api

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGetSdkDocsReturnsStructuredDownloadMetadata(t *testing.T) {
	response := invokeJSONHandler(t, GetSdkDocs, http.MethodGet, "/api/docs/sdk", nil, nil)
	require.Equal(t, http.StatusOK, response.Code)

	body := decodeJSONBody(t, response)
	sdkList, ok := body["sdk_list"].([]any)
	require.True(t, ok)
	require.Len(t, sdkList, 4)
	installCommands, ok := body["install_commands"].([]any)
	require.True(t, ok)
	require.Len(t, installCommands, 4)
	changelog, ok := body["changelog"].([]any)
	require.True(t, ok)
	require.Len(t, changelog, 4)

	for _, item := range sdkList {
		entry, ok := item.(map[string]any)
		require.True(t, ok)
		require.NotEmpty(t, entry["id"])
		require.NotEmpty(t, entry["name"])
		require.Contains(t, entry, "download_url")
	}
}
