package kit

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestShopSensitiveJSONAlwaysSetsNoStoreHeaders(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)
	context.Request = httptest.NewRequest(http.MethodGet, "/shop/order", nil)
	context.Header("Referrer-Policy", "strict-origin-when-cross-origin")

	ShopSensitiveJSON(context, http.StatusOK, gin.H{"card_code": "secret"})

	require.Equal(t, ShopSensitiveCacheControl, recorder.Header().Get("Cache-Control"))
	require.Equal(t, ShopSensitivePragma, recorder.Header().Get("Pragma"))
	require.Equal(t, ShopSensitiveReferrerPolicy, recorder.Header().Get("Referrer-Policy"))
}

func TestShopSensitiveJSONAcceptsNilContext(t *testing.T) {
	require.NotPanics(t, func() {
		ShopSensitiveJSON(nil, http.StatusOK, gin.H{"card_code": "secret"})
	})
}
