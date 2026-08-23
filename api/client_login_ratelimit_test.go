/******************************************************************************
 *  File: api/client_login_ratelimit_test.go
 *  Description: Unit tests for client_login_ratelimit module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-15
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package api

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestClientAccountLoginRateLimitUsesPressureTestOverrideOnlyForAllowedSource(t *testing.T) {
	t.Setenv("APP_ENV", "pressure_test")
	t.Setenv("PRESSURE_TEST_MODE", "capacity")
	t.Setenv("PRESSURE_TEST_ENABLED", "true")
	t.Setenv("PRESSURE_TEST_ALLOWED_IPS", "203.0.113.9")
	t.Setenv("PRESSURE_TEST_CLIENT_RATE", "200")
	t.Setenv("PRESSURE_TEST_CLIENT_BURST", "400")
	t.Setenv("PRESSURE_TEST_RUN_ID", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")

	rate, burst := clientAccountLoginRateLimitFor("203.0.113.9")

	require.Equal(t, 5*time.Millisecond, rate)
	require.Equal(t, 400, burst)

	rate, burst = clientAccountLoginRateLimitFor("203.0.113.10")
	require.Equal(t, 3*time.Second, rate)
	require.Equal(t, 10, burst)
}
