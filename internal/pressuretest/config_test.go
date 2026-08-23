/******************************************************************************
 *  File: internal/pressuretest/config_test.go
 *  Description: Unit tests for config module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-17
 *  
 *  Dependencies: none
 *  
 *  Notes:
 *    - (see code for details)
 *  
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package pressuretest

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestLoadConfigAcceptsOneDiscoveredAddressInCapacityMode(t *testing.T) {
	t.Setenv("APP_ENV", "pressure_test")
	t.Setenv("PRESSURE_TEST_MODE", "capacity")
	t.Setenv("PRESSURE_TEST_ENABLED", "true")
	t.Setenv("PRESSURE_TEST_ALLOWED_IPS", "203.0.113.9")
	t.Setenv("PRESSURE_TEST_CLIENT_RATE", "200")
	t.Setenv("PRESSURE_TEST_CLIENT_BURST", "400")
	t.Setenv("PRESSURE_TEST_RUN_TTL_SECONDS", "900")
	t.Setenv("PRESSURE_TEST_RUN_ID", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")

	config := LoadConfig()

	require.True(t, config.Enabled)
	require.Equal(t, ModeCapacity, config.Mode)
	require.Equal(t, "203.0.113.9", config.AllowedIP.String())
	require.Equal(t, 200, config.Rate)
	require.Equal(t, 400, config.Burst)
	require.Equal(t, 15*time.Minute, config.TTL)
	require.True(t, config.MatchesPreflightRunID("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"))
}

func TestLoadConfigEnablesPrivateDiagnosticsOnlyForACompleteCapacityRunWithValidToken(t *testing.T) {
	configureCapacityRun := func(t *testing.T) {
		t.Setenv("APP_ENV", "pressure_test")
		t.Setenv("PRESSURE_TEST_MODE", "capacity")
		t.Setenv("PRESSURE_TEST_ENABLED", "true")
		t.Setenv("PRESSURE_TEST_ALLOWED_IPS", "203.0.113.9")
		t.Setenv("PRESSURE_TEST_CLIENT_RATE", "200")
		t.Setenv("PRESSURE_TEST_CLIENT_BURST", "400")
		t.Setenv("PRESSURE_TEST_RUN_ID", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
	}

	for _, test := range []struct {
		name  string
		token string
		mode  string
		want  bool
	}{
		{name: "valid capacity token", token: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", mode: "capacity", want: true},
		{name: "missing token", mode: "capacity", want: false},
		{name: "malformed token", token: "not-hex", mode: "capacity", want: false},
		{name: "protection mode", token: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", mode: "protection", want: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			configureCapacityRun(t)
			t.Setenv("PRESSURE_TEST_MODE", test.mode)
			t.Setenv("PRESSURE_TEST_DIAGNOSTIC_TOKEN", test.token)

			config := LoadConfig()
			require.Equal(t, test.want, config.DiagnosticsEnabled)
			if test.want {
				require.Equal(t, test.token, config.DiagnosticsToken)
			} else {
				require.Empty(t, config.DiagnosticsToken)
			}
		})
	}
}

func TestLoadConfigFailsClosedOutsideACompletePressureTestCapacityConfiguration(t *testing.T) {
	tests := []struct {
		name string
		set  func(t *testing.T)
	}{
		{
			name: "production environment",
			set: func(t *testing.T) {
				t.Setenv("APP_ENV", "production")
				t.Setenv("PRESSURE_TEST_MODE", "capacity")
				t.Setenv("PRESSURE_TEST_ENABLED", "true")
				t.Setenv("PRESSURE_TEST_ALLOWED_IPS", "203.0.113.9")
				t.Setenv("PRESSURE_TEST_CLIENT_RATE", "200")
				t.Setenv("PRESSURE_TEST_CLIENT_BURST", "400")
			},
		},
		{
			name: "multiple source addresses",
			set: func(t *testing.T) {
				t.Setenv("APP_ENV", "pressure_test")
				t.Setenv("PRESSURE_TEST_MODE", "capacity")
				t.Setenv("PRESSURE_TEST_ENABLED", "true")
				t.Setenv("PRESSURE_TEST_ALLOWED_IPS", "203.0.113.9,203.0.113.10")
				t.Setenv("PRESSURE_TEST_CLIENT_RATE", "200")
				t.Setenv("PRESSURE_TEST_CLIENT_BURST", "400")
			},
		},
		{
			name: "burst exceeds bounded maximum",
			set: func(t *testing.T) {
				t.Setenv("APP_ENV", "pressure_test")
				t.Setenv("PRESSURE_TEST_MODE", "capacity")
				t.Setenv("PRESSURE_TEST_ENABLED", "true")
				t.Setenv("PRESSURE_TEST_ALLOWED_IPS", "203.0.113.9")
				t.Setenv("PRESSURE_TEST_CLIENT_RATE", "200")
				t.Setenv("PRESSURE_TEST_CLIENT_BURST", "801")
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			test.set(t)
			require.False(t, LoadConfig().Enabled)
		})
	}
}

func TestLoadConfigProtectionModeNeverEnablesAnOverride(t *testing.T) {
	t.Setenv("APP_ENV", "pressure_test")
	t.Setenv("PRESSURE_TEST_MODE", "protection")
	t.Setenv("PRESSURE_TEST_RUN_ID", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
	t.Setenv("PRESSURE_TEST_ENABLED", "true")
	t.Setenv("PRESSURE_TEST_ALLOWED_IPS", "203.0.113.9")
	t.Setenv("PRESSURE_TEST_CLIENT_RATE", "200")
	t.Setenv("PRESSURE_TEST_CLIENT_BURST", "400")

	config := LoadConfig()

	require.False(t, config.Enabled)
	require.Equal(t, ModeProtection, config.Mode)
	require.True(t, config.MatchesPreflightRunID("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"))
}

func TestLoadConfigRejectsCapacityModeWithoutAValidRunID(t *testing.T) {
	t.Setenv("APP_ENV", "pressure_test")
	t.Setenv("PRESSURE_TEST_MODE", "capacity")
	t.Setenv("PRESSURE_TEST_ENABLED", "true")
	t.Setenv("PRESSURE_TEST_ALLOWED_IPS", "203.0.113.9")
	t.Setenv("PRESSURE_TEST_CLIENT_RATE", "200")
	t.Setenv("PRESSURE_TEST_CLIENT_BURST", "400")
	t.Setenv("PRESSURE_TEST_RUN_ID", "not-a-256-bit-run-id")

	require.False(t, LoadConfig().Enabled)
}

func TestConfigAppliesTheOverrideOnlyToTheDiscoveredSource(t *testing.T) {
	t.Setenv("APP_ENV", "pressure_test")
	t.Setenv("PRESSURE_TEST_MODE", "capacity")
	t.Setenv("PRESSURE_TEST_ENABLED", "true")
	t.Setenv("PRESSURE_TEST_ALLOWED_IPS", "203.0.113.9")
	t.Setenv("PRESSURE_TEST_CLIENT_RATE", "200")
	t.Setenv("PRESSURE_TEST_CLIENT_BURST", "400")
	t.Setenv("PRESSURE_TEST_RUN_ID", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")

	config := LoadConfig()

	rate, burst := config.RateLimitFor("203.0.113.9", time.Second, 60)
	require.Equal(t, 5*time.Millisecond, rate)
	require.Equal(t, 400, burst)

	rate, burst = config.RateLimitFor("203.0.113.10", time.Second, 60)
	require.Equal(t, time.Second, rate)
	require.Equal(t, 60, burst)
}

func TestConfigNormalizesMappedIPv4SourceAddress(t *testing.T) {
	t.Setenv("APP_ENV", "pressure_test")
	t.Setenv("PRESSURE_TEST_MODE", "capacity")
	t.Setenv("PRESSURE_TEST_ENABLED", "true")
	t.Setenv("PRESSURE_TEST_ALLOWED_IPS", "203.0.113.9")
	t.Setenv("PRESSURE_TEST_CLIENT_RATE", "200")
	t.Setenv("PRESSURE_TEST_CLIENT_BURST", "400")
	t.Setenv("PRESSURE_TEST_RUN_ID", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")

	config := LoadConfig()
	rate, burst := config.RateLimitFor("::ffff:203.0.113.9", time.Second, 60)
	require.Equal(t, 5*time.Millisecond, rate)
	require.Equal(t, 400, burst)
}
