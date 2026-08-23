/******************************************************************************
 *  File: api/system_process_test.go
 *  Description: Unit tests for system_process module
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
	"math"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNormalizeProcessIDRejectsOutOfRangeValues(t *testing.T) {
	testCases := []struct {
		name  string
		pid   int
		valid bool
	}{
		{name: "current range", pid: 1234, valid: true},
		{name: "negative", pid: -1, valid: false},
		{name: "above int32", pid: math.MaxInt32 + 1, valid: false},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			_, valid := normalizeProcessID(testCase.pid)
			require.Equal(t, testCase.valid, valid)
		})
	}
}
