/******************************************************************************
 *  File: api/challenge_coverage_test.go
 *  Description: Supplementary coverage tests for challenge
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
	"time"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/stretchr/testify/require"
)

func TestChallengeChannelAndTargetSelection(t *testing.T) {
	db := setupSecurityCenterAPITest(t)
	require.NoError(t, db.AutoMigrate(&models.VerificationCode{}, &models.VerificationCodeDeliveryLock{}))

	require.False(t, hasChallengeChannel())
	require.Empty(t, pickChallengeTarget("user@example.com", ""))
	require.False(t, challengeTargetAvailable("user@example.com", "13800138000"))

	require.NoError(t, db.Where("key = ?", models.ConfigEmailEnabled).Assign(models.SystemConfig{
		ID: models.ConfigEmailEnabled, Key: models.ConfigEmailEnabled, Value: "true", Category: "security",
	}).FirstOrCreate(&models.SystemConfig{}).Error)
	require.True(t, hasChallengeChannel())
	require.Equal(t, "user@example.com", pickChallengeTarget(" user@example.com ", ""))
	require.True(t, challengeTargetAvailable("user@example.com", ""))

	require.NoError(t, db.Where("key = ?", models.ConfigSMSEnabled).Assign(models.SystemConfig{
		ID: models.ConfigSMSEnabled, Key: models.ConfigSMSEnabled, Value: "true", Category: "security",
	}).FirstOrCreate(&models.SystemConfig{}).Error)
	require.Equal(t, "", pickChallengeTarget("user@example.com", "13800138000"))
	require.True(t, challengeTargetAvailable("user@example.com", "13800138000"))
}

func TestResolveChallengeTargetRejectsUnavailableAndInvalidMethods(t *testing.T) {
	db := setupSecurityCenterAPITest(t)
	cases := []struct {
		name   string
		method string
		email  string
		phone  string
	}{
		{name: "email disabled", method: "email", email: "user@example.com"},
		{name: "sms disabled", method: "sms", phone: "13800138000"},
		{name: "invalid method", method: "push", email: "user@example.com"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := resolveChallengeTarget(tc.method, tc.email, tc.phone)
			require.Error(t, err)
			var validationErr *ValidationError
			require.ErrorAs(t, err, &validationErr)
		})
	}

	require.NoError(t, db.Where("key = ?", models.ConfigEmailEnabled).Assign(models.SystemConfig{
		ID: models.ConfigEmailEnabled, Key: models.ConfigEmailEnabled, Value: "true", Category: "security",
	}).FirstOrCreate(&models.SystemConfig{}).Error)
	target, err := resolveChallengeTarget(" EMAIL ", "user@example.com", "")
	require.NoError(t, err)
	require.Equal(t, challengeTarget{Method: "email", Target: "user@example.com"}, target)
}

func TestPrepareAndVerifyChallengeCode(t *testing.T) {
	db := setupSecurityCenterAPITest(t)
	require.NoError(t, db.AutoMigrate(&models.VerificationCode{}, &models.VerificationCodeDeliveryLock{}))
	require.NoError(t, db.Where("key = ?", models.ConfigEmailEnabled).Assign(models.SystemConfig{
		ID: models.ConfigEmailEnabled, Key: models.ConfigEmailEnabled, Value: "true", Category: "security",
	}).FirstOrCreate(&models.SystemConfig{}).Error)
	require.NoError(t, db.Where("key = ?", models.ConfigSMSEnabled).Assign(models.SystemConfig{
		ID: models.ConfigSMSEnabled, Key: models.ConfigSMSEnabled, Value: "true", Category: "security",
	}).FirstOrCreate(&models.SystemConfig{}).Error)

	_, err := prepareChallengeCodeConsumption("app", "register", "user@example.com", "", "")
	require.Error(t, err)
	var validationErr *ValidationError
	require.ErrorAs(t, err, &validationErr)

	input, err := prepareChallengeCodeConsumption("app", "register", "", "13800138000", "sms")
	require.NoError(t, err)
	require.Equal(t, "13800138000", input.Target)

	salt, verifier, err := kit.NewCredentialVerifier("123456")
	require.NoError(t, err)
	require.NoError(t, db.Create(&models.VerificationCode{
		AppID: "app", Type: "register", Target: "user@example.com", Code: verifier, CodeSalt: salt,
		CodeVersion: kit.CredentialVerifierVersion, Status: models.VerificationCodeStatusSuccess,
		ExpiresAt: time.Now().Add(10 * time.Minute),
	}).Error)

	require.NoError(t, verifyChallengeCode("app", "register", "user@example.com", "", "123456"))
	err = verifyChallengeCode("app", "register", "user@example.com", "", "123456")
	require.Error(t, err)
	require.ErrorAs(t, err, &validationErr)

	err = verifyChallengeCode("app", "register", "user@example.com", "", "000000")
	require.Error(t, err)
	require.ErrorAs(t, err, &validationErr)
}
