/******************************************************************************
 *  File: internal/bootstrap/production_runtime_validation_test.go
 *  Description: Unit tests for production_runtime_validation module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-08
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
	"encoding/base64"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestProductionRuntimeValidationRedisReadinessMatrix(t *testing.T) {
	masterSalt := base64.StdEncoding.EncodeToString([]byte("01234567890123456789012345678901"))
	secureInput := func(required, ready bool) startupSecurityDiagnosticInput {
		return startupSecurityDiagnosticInput{
			Installed:      true,
			Environment:    "production",
			DatabaseType:   "mysql",
			JWTSecret:      "01234567890123456789012345678901",
			MasterSalt:     masterSalt,
			PublicKeyPath:  "public.pem",
			PrivateKeyPath: "private.pem",
			TLSEnabled:     true,
			HSTSEnabled:    true,
			RedisRequired:  required,
			RedisReady:     ready,
			AdminUser:      func() (bool, error) { return true, nil },
			DatabasePing:   func() error { return nil },
			FileExists: func(path string) bool {
				return path == "public.pem" || path == "private.pem"
			},
		}
	}

	cases := []struct {
		name      string
		required  bool
		ready     bool
		wantBlock bool
	}{
		{name: "required-ready", required: true, ready: true, wantBlock: false},
		{name: "required-unavailable", required: true, ready: false, wantBlock: true},
		{name: "lightweight-fallback", required: false, ready: false, wantBlock: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			report := buildStartupSecurityDiagnosticReport(secureInput(tc.required, tc.ready))
			items := diagnosticItemsByKey(report)

			require.Equal(t, tc.wantBlock, report.ShouldBlockStartup())
			if tc.wantBlock {
				require.Equal(t, securityDiagnosticStatusFatal, items["redis_required"].Status)
				return
			}
			require.Equal(t, securityDiagnosticStatusOK, items["redis_required"].Status)
		})
	}
}
