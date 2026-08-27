package bootstrap

import (
	cloudapi "hexlm/api/cloud"

	"github.com/gin-gonic/gin"
)

func registerAdminCloudRoutes(adminAPI *gin.RouterGroup) {
	cloudapi.RegisterAdminRoutes(adminAPI)
}
