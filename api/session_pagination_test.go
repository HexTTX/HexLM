package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestParseSessionPaginationRejectsMalformedValues(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, query := range []string{"?page=abc", "?page_size=overflow"} {
		t.Run(query, func(t *testing.T) {
			context, _ := gin.CreateTestContext(httptest.NewRecorder())
			context.Request = httptest.NewRequest(http.MethodGet, "/sessions"+query, nil)
			_, _, err := parseSessionPagination(context)
			require.Error(t, err)
		})
	}
}

func TestParseSessionPaginationAcceptsNumericExtremesForNormalization(t *testing.T) {
	gin.SetMode(gin.TestMode)
	context, _ := gin.CreateTestContext(httptest.NewRecorder())
	context.Request = httptest.NewRequest(http.MethodGet, "/sessions?page=-1&page_size=0", nil)
	page, pageSize, err := parseSessionPagination(context)
	require.NoError(t, err)
	require.Equal(t, -1, page)
	require.Equal(t, 0, pageSize)
}
