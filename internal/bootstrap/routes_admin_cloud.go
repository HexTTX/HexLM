/******************************************************************************
 *  File: internal/bootstrap/routes_admin_cloud.go
 *  Description: Route registration for administrative cloud routes
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-27
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package bootstrap

import (
	cloudapi "hexlm/api/cloud"

	"github.com/gin-gonic/gin"
)

func registerAdminCloudRoutes(adminAPI *gin.RouterGroup) {
	cloudapi.RegisterAdminRoutes(adminAPI)
}
