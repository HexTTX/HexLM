/******************************************************************************
 *  File: api/client_auth_support_coverage_test.go
 *  Description: Supplementary coverage tests for client_auth_support
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-24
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

	"hexlm/database/models"
	"hexlm/internal/services"

	"github.com/stretchr/testify/require"
)

func TestClientAuthSupportDelegatesTrialAndLoginHelpers(t *testing.T) {
	db := setupSecurityCenterAPITest(t)
	require.NoError(t, db.AutoMigrate(&models.TrialRecord{}, &models.LoginLog{}, &models.UnbindLog{}))

	allowed, err := CheckTrialLimit(nil, "device", "127.0.0.1")
	require.Error(t, err)
	require.False(t, allowed)

	allowed, err = CheckTrialLimit(&models.App{AppID: "app", TrialLimitEnabled: false}, "device", "127.0.0.1")
	require.NoError(t, err)
	require.True(t, allowed)

	require.NoError(t, CreateTrialRecord("app", "device", "127.0.0.1", "user", "user@example.com", ""))
	CreateLoginLog(services.LoginLogInput{
		AppID: "app", UserID: "user", Username: "user", DeviceID: "device", IP: "127.0.0.1", Status: "success",
	})

	var trial models.TrialRecord
	require.NoError(t, db.Where("app_id = ? AND device_id = ?", "app", "device").First(&trial).Error)
	var login models.LoginLog
	require.NoError(t, db.Where("app_id = ? AND user_id = ?", "app", "user").First(&login).Error)
}

func TestClientAuthSupportDelegatesDeviceGuards(t *testing.T) {
	db := setupSecurityCenterAPITest(t)
	require.NoError(t, db.AutoMigrate(&models.LicenseUser{}, &models.Session{}, &models.UnbindLog{}))

	allowed, err := CheckDeviceUnbindLimit(&models.App{AppID: "app", MaxUnbindsDaily: 0}, "user")
	require.NoError(t, err)
	require.True(t, allowed)

	allowed, err = CheckDeviceUnbindLimit(nil, "user")
	require.Error(t, err)
	require.False(t, allowed)

	err = UnbindDeviceInternal(nil, nil, "new-device", "manual")
	require.Error(t, err)
}
