/******************************************************************************
 *  File: api/client_auth_validation_test.go
 *  Description: Unit tests for client_auth_validation module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-14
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

	"github.com/stretchr/testify/require"
)

func TestValidateClientVersionHonorsForcedMinimum(t *testing.T) {
	app := &models.App{ForceUpdate: true, MinVersion: "2.0.0"}
	require.NoError(t, ValidateClientVersion(app, "2.0.0"))
	require.NoError(t, ValidateClientVersion(app, "2.1.0"))
	require.EqualError(t, ValidateClientVersion(app, "1.9.9"), "客户端版本过低，最低要求：2.0.0")
	require.NoError(t, ValidateClientVersion(&models.App{ForceUpdate: false, MinVersion: "2.0.0"}, "1.0.0"))
	require.NoError(t, ValidateClientVersion(&models.App{ForceUpdate: true}, "1.0.0"))
}

func TestValidateClientVersionRejectsNilApp(t *testing.T) {
	require.EqualError(t, ValidateClientVersion(nil, "1.0.0"), "应用配置不能为空")
}

func TestValidateClientVersionComparesNumericComponents(t *testing.T) {
	app := &models.App{ForceUpdate: true, MinVersion: "1.2.0"}
	require.NoError(t, ValidateClientVersion(app, "1.10.0"))
	require.EqualError(t, ValidateClientVersion(app, "1.1.99"), "客户端版本过低，最低要求：1.2.0")
	require.NoError(t, ValidateClientVersion(&models.App{ForceUpdate: true, MinVersion: "1.2"}, "1.2.0"))
}

func TestValidateLoginDataRequiresMatchingConfiguration(t *testing.T) {
	app := &models.App{AppID: "client-app", LoginMode: "password", EncryptionMode: "aes"}
	valid := map[string]interface{}{"app_id": "client-app", "login_mode": "password", "encryption_mode": "aes"}
	require.NoError(t, ValidateLoginData(app, valid))
	for _, key := range []string{"app_id", "login_mode", "encryption_mode"} {
		missing := map[string]interface{}{}
		for existingKey, value := range valid {
			missing[existingKey] = value
		}
		delete(missing, key)
		require.EqualError(t, ValidateLoginData(app, missing), "缺少必要参数："+key)
	}
	mismatches := []map[string]interface{}{
		{"app_id": "other-app", "login_mode": "password", "encryption_mode": "aes"},
		{"app_id": "client-app", "login_mode": "token", "encryption_mode": "aes"},
		{"app_id": "client-app", "login_mode": "password", "encryption_mode": "rsa"},
	}
	for _, mismatch := range mismatches {
		require.Error(t, ValidateLoginData(app, mismatch))
	}
}

func TestValidateLoginDataRejectsNonStringRequiredFields(t *testing.T) {
	app := &models.App{AppID: "client-app", LoginMode: "password", EncryptionMode: "aes"}
	for _, field := range []string{"app_id", "login_mode", "encryption_mode"} {
		t.Run(field, func(t *testing.T) {
			payload := map[string]interface{}{"app_id": "client-app", "login_mode": "password", "encryption_mode": "aes"}
			payload[field] = 1

			require.EqualError(t, ValidateLoginData(app, payload), "参数类型无效："+field)
		})
	}
}

func TestValidateLoginDataRejectsNilApp(t *testing.T) {
	valid := map[string]interface{}{"app_id": "client-app", "login_mode": "password", "encryption_mode": "aes"}
	require.EqualError(t, ValidateLoginData(nil, valid), "应用配置不能为空")
}
