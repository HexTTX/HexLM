/******************************************************************************
 *  File: internal/bootstrap/routes_admin_system.go
 *  Description: Route registration for administrative system routes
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
	systemapi "hexlm/api/system"

	"github.com/gin-gonic/gin"
)

func registerAdminSystemRoutes(adminAPI *gin.RouterGroup) {
	systemapi.RegisterAdminRoutes(adminAPI)
}
