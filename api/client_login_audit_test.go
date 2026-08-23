/******************************************************************************
 *  File: api/client_login_audit_test.go
 *  Description: Unit tests for client_login_audit module
 *  
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-27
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
	"hexlm/internal/services"
)

func TestClientLoginAuditRecorderBuildsInput(t *testing.T) {
	recorder := clientLoginAuditRecorder{
		authService:   nil,
		appID:         "app-1",
		ip:            "203.0.113.10",
		userAgent:     "test-agent",
		deviceInfo:    "desktop",
		clientIP:      "203.0.113.10",
		clientVersion: "1.2.3",
		loginMethod:   "password",
	}

	input := recorder.input("user-1", "alice", "device-1", "failed", "invalid password")

	require.Equal(t, services.LoginLogInput{
		AppID:         "app-1",
		UserID:        "user-1",
		Username:      "alice",
		DeviceID:      "device-1",
		IP:            "203.0.113.10",
		UserAgent:     "test-agent",
		DeviceInfo:    "desktop",
		ClientIP:      "203.0.113.10",
		ClientVersion: "1.2.3",
		LoginMethod:   "password",
		Status:        "failed",
		ErrorMsg:      "invalid password",
	}, input)
}
