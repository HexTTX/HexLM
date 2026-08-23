/******************************************************************************
 *  File: internal/kit/errors_status_test.go
 *  Description: Unit tests for errors_status module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-22
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package kit

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestErrorCodeToHTTPStatusRequestTooLarge(t *testing.T) {
	require.Equal(t, http.StatusRequestEntityTooLarge, ErrorCodeToHTTPStatus(CodeRequestTooLarge))
}
