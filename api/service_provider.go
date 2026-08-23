/******************************************************************************
 *  File: api/service_provider.go
 *  Description: HTTP API handlers for service, with helper functions
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package api

import "hexlm/internal/services"

func serviceProvider() services.Provider {
	return services.DefaultProvider()
}
