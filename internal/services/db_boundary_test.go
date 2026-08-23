/******************************************************************************
 *  File: internal/services/db_boundary_test.go
 *  Description: Unit tests for db_boundary module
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

package services

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestServicesOnlyUseCoreDBThroughSelector(t *testing.T) {
	t.Parallel()

	entries, err := os.ReadDir(".")
	require.NoError(t, err)

	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		if name == "service_db.go" {
			continue
		}

		source, err := os.ReadFile(filepath.Clean(name))
		require.NoError(t, err)
		require.NotContains(t, string(source), "core.DB", "%s must use selectServiceDB instead of core.DB", name)
	}
}

func TestNoArgServiceConstructorsOnlyRemainInCompatibilityHelpers(t *testing.T) {
	t.Parallel()

	allowed := map[string]map[string]int{
		"channel_health.go": {
			"NewChannelHealthService()": 1,
		},
		"cloud_push.go": {
			"NewCloudPushDispatchService()": 1,
		},
		"order_timeout.go": {
			"NewOrderTimeoutService()": 1,
		},
		"reconciliation.go": {
			"NewReconciliationService()": 1,
		},
		"refund_retry.go": {
			"NewRefundRetryService()": 1,
		},
	}
	pattern := regexp.MustCompile(`\bNew[A-Za-z0-9]+Service\(\)`)

	entries, err := os.ReadDir(".")
	require.NoError(t, err)

	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}

		source, err := os.ReadFile(filepath.Clean(name))
		require.NoError(t, err)

		actual := map[string]int{}
		for _, match := range pattern.FindAllString(string(source), -1) {
			actual[match]++
		}

		expected := allowed[name]
		if expected == nil {
			expected = map[string]int{}
		}
		require.Equal(t, expected, actual, "%s must not add no-arg service constructors outside registered compatibility helpers", name)
	}
}
