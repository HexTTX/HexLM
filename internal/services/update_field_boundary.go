/******************************************************************************
 *  File: internal/services/update_field_boundary.go
 *  Description: Business service for update field boundary, with helper functions
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-20
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package services

import (
	"fmt"
)

// ErrUnsupportedUpdateField prevents untrusted maps from changing ownership or
// server-maintained columns through a partial-update service method.
var ErrUnsupportedUpdateField = fmt.Errorf("unsupported update field")
