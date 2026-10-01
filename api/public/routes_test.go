package public

import (
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// The store and its payment callbacks are gone; of the public shop paths only the announcement
// images stay, because the announcement editor links them.
func TestRegisterRoutesKeepsOnlyTheShopAnnouncementImages(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	RegisterRoutes(router)

	shopRoutes := []string{}
	for _, route := range router.Routes() {
		require.False(t, strings.HasPrefix(route.Path, "/payment/"), "no payment callback is registered: %s", route.Path)
		if strings.HasPrefix(route.Path, "/api/shop") {
			shopRoutes = append(shopRoutes, route.Method+" "+route.Path)
		}
	}
	require.Equal(t, []string{"GET /api/shop/announcement/asset/:app_id/:filename"}, shopRoutes)
}
