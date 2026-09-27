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

const challengeTestOwner = "challenge-owner"

func TestChallengeChannelAndTargetSelection(t *testing.T) {
	db := setupSecurityCenterAPITest(t)
	require.NoError(t, db.AutoMigrate(&models.VerificationCode{}, &models.VerificationCodeDeliveryLock{}, &models.SenderConfig{}))

	require.False(t, hasChallengeChannel(challengeTestOwner))
	require.Empty(t, pickChallengeTarget(challengeTestOwner, "user@example.com", ""))
	require.False(t, challengeTargetAvailable(challengeTestOwner, "user@example.com", "13800138000"))

	seedEnabledSender(t, db, challengeTestOwner, models.SenderChannelEmail)
	require.True(t, hasChallengeChannel(challengeTestOwner))
	require.Equal(t, "user@example.com", pickChallengeTarget(challengeTestOwner, " user@example.com ", ""))
	require.True(t, challengeTargetAvailable(challengeTestOwner, "user@example.com", ""))
	// Another owner's service does not count.
	require.False(t, hasChallengeChannel("other-owner"))

	seedEnabledSender(t, db, challengeTestOwner, models.SenderChannelSMS)
	require.Equal(t, "", pickChallengeTarget(challengeTestOwner, "user@example.com", "13800138000"))
	require.True(t, challengeTargetAvailable(challengeTestOwner, "user@example.com", "13800138000"))
}

func TestResolveChallengeTargetRejectsUnavailableAndInvalidMethods(t *testing.T) {
	db := setupSecurityCenterAPITest(t)
	require.NoError(t, db.AutoMigrate(&models.SenderConfig{}))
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
			_, err := resolveChallengeTarget(challengeTestOwner, tc.method, tc.email, tc.phone)
			require.Error(t, err)
			var validationErr *ValidationError
			require.ErrorAs(t, err, &validationErr)
		})
	}

	seedEnabledSender(t, db, challengeTestOwner, models.SenderChannelEmail)
	target, err := resolveChallengeTarget(challengeTestOwner, " EMAIL ", "user@example.com", "")
	require.NoError(t, err)
	require.Equal(t, challengeTarget{Method: "email", Target: "user@example.com"}, target)
}

func TestPrepareAndVerifyChallengeCode(t *testing.T) {
	db := setupSecurityCenterAPITest(t)
	require.NoError(t, db.AutoMigrate(&models.VerificationCode{}, &models.VerificationCodeDeliveryLock{}, &models.SenderConfig{}))
	seedEnabledSender(t, db, challengeTestOwner, models.SenderChannelEmail)
	seedEnabledSender(t, db, challengeTestOwner, models.SenderChannelSMS)

	_, err := prepareChallengeCodeConsumption(challengeTestOwner, "app", "register", "user@example.com", "", "")
	require.Error(t, err)
	var validationErr *ValidationError
	require.ErrorAs(t, err, &validationErr)

	input, err := prepareChallengeCodeConsumption(challengeTestOwner, "app", "register", "", "13800138000", "sms")
	require.NoError(t, err)
	require.Equal(t, "13800138000", input.Target)

	salt, verifier, err := kit.NewCredentialVerifier("123456")
	require.NoError(t, err)
	require.NoError(t, db.Create(&models.VerificationCode{
		AppID: "app", Type: "register", Target: "user@example.com", Code: verifier, CodeSalt: salt,
		CodeVersion: kit.CredentialVerifierVersion, Status: models.VerificationCodeStatusSuccess,
		ExpiresAt: time.Now().Add(10 * time.Minute),
	}).Error)

	require.NoError(t, verifyChallengeCode(challengeTestOwner, "app", "register", "user@example.com", "", "123456"))
	err = verifyChallengeCode(challengeTestOwner, "app", "register", "user@example.com", "", "123456")
	require.Error(t, err)
	require.ErrorAs(t, err, &validationErr)

	err = verifyChallengeCode(challengeTestOwner, "app", "register", "user@example.com", "", "000000")
	require.Error(t, err)
	require.ErrorAs(t, err, &validationErr)
}
