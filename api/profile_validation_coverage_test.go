/******************************************************************************
 *  File: api/profile_validation_coverage_test.go
 *  Description: Supplementary coverage tests for profile_validation
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-26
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

	"github.com/stretchr/testify/require"
)

func TestValidateProfileUsernameEnforcesFormatAndLength(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		wantErr string
	}{
		{name: "empty", value: "  ", wantErr: "用户名不能为空"},
		{name: "too short", value: "ab", wantErr: "用户名长度必须在3-20位之间"},
		{name: "too long", value: "abcdefghijklmnopqrstu", wantErr: "用户名长度必须在3-20位之间"},
		{name: "invalid characters", value: "user name", wantErr: "用户名只能包含字母、数字、下划线和中划线"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateProfileUsername(tt.value)
			require.EqualError(t, err, tt.wantErr)
		})
	}
	require.NoError(t, validateProfileUsername("valid_user-1"))
}
