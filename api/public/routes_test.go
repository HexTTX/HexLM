package public

import (
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// The store and its old payment callbacks are gone; of the public shop paths only the announcement
// images stay, because the announcement editor links them. Payments call back on one path that
// names the merchant config.
func TestRegisterRoutesKeepsOnlyTheShopAnnouncementImages(t *testing.T) {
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
	require.Equal(t, []string{"GET /api/shop/announcement/asset/:app_id/:filename"}, shopRoutes)
	require.Equal(t, []string{"POST /pay/notify/:merchant_config_id"}, payRoutes)
}
