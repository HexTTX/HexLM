package public

import (
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// The old shop paths and payment callbacks are gone; the store notice pictures moved to the buyer
// pages. Payments call back on one path that names the merchant config.
func TestRegisterRoutesKeepsNoOldShopPaths(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	RegisterRoutes(router)

	shopRoutes, payRoutes := []string{}, []string{}
	for _, route := range router.Routes() {
		require.False(t, strings.HasPrefix(route.Path, "/payment/"), "no old payment callback is registered: %s", route.Path)
		if strings.HasPrefix(route.Path, "/api/shop") {
			shopRoutes = append(shopRoutes, route.Method+" "+route.Path)
		}
		if strings.HasPrefix(route.Path, "/pay/") {
			payRoutes = append(payRoutes, route.Method+" "+route.Path)
		}
	}
	require.Empty(t, shopRoutes)
	require.Equal(t, []string{"POST /pay/notify/:merchant_config_id"}, payRoutes)
}
