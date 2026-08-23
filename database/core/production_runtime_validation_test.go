/******************************************************************************
 *  File: database/core/production_runtime_validation_test.go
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

package core

import (
	"testing"
	"time"

	"hexlm/config"

	"github.com/stretchr/testify/require"
)

func TestProductionRuntimeValidationDatabasePoolProfiles(t *testing.T) {
	cases := []struct {
		name         string
		cfg          config.DatabaseConfig
		wantMaxOpen  int
		wantLifetime time.Duration
	}{
		{
			name:         "sqlite-light-mode",
			cfg:          config.DatabaseConfig{Type: "sqlite"},
			wantMaxOpen:  1,
			wantLifetime: 2 * time.Hour,
		},
		{
			name:         "mysql-server-profile",
			cfg:          config.DatabaseConfig{Type: "mysql"},
			wantMaxOpen:  25,
			wantLifetime: 30 * time.Minute,
		},
		{
			name:         "postgres-server-profile",
			cfg:          config.DatabaseConfig{Type: "postgres"},
			wantMaxOpen:  25,
			wantLifetime: 30 * time.Minute,
		},
		{
			name:         "explicit-user-profile",
			cfg:          config.DatabaseConfig{Type: "mysql", MaxOpenConns: 64, ConnMaxLifetime: 7200},
			wantMaxOpen:  64,
			wantLifetime: 2 * time.Hour,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			settings := databasePoolSettings(tc.cfg)

			require.Equal(t, tc.wantMaxOpen, settings.maxOpenConns)
			require.Equal(t, tc.wantLifetime, settings.connMaxLifetime)
		})
	}
}
