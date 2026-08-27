package bootstrap

import (
	systemapi "hexlm/api/system"

	"github.com/gin-gonic/gin"
)

func registerAdminSystemRoutes(adminAPI *gin.RouterGroup) {
	systemapi.RegisterAdminRoutes(adminAPI)
}
