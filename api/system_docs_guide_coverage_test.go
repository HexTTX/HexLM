/******************************************************************************
 *  File: api/system_docs_guide_coverage_test.go
 *  Description: Coverage tests for the integration guide response
 ******************************************************************************/

package api

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGetGuideDocsReturnsIntegrationSections(t *testing.T) {
	response := invokeJSONHandler(t, GetGuideDocs, http.MethodGet, "/api/docs/guide", nil, nil)
	require.Equal(t, http.StatusOK, response.Code)

	body := decodeJSONBody(t, response)
	steps, ok := body["steps"].([]any)
	require.True(t, ok)
	require.Len(t, steps, 6)
	codeExamples, ok := body["code_examples"].([]any)
	require.True(t, ok)
	require.Len(t, codeExamples, 3)
	faqs, ok := body["faqs"].([]any)
	require.True(t, ok)
	require.Len(t, faqs, 6)

	for _, step := range steps {
		entry, ok := step.(map[string]any)
		require.True(t, ok)
		require.NotEmpty(t, entry["title"])
		require.NotEmpty(t, entry["desc"])
	}
}
