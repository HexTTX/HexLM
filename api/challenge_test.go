/******************************************************************************
 *  File: api/challenge_test.go
 *  Description: Unit tests for challenge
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

	"github.com/stretchr/testify/require"
)

func TestGetChallengeScenesFallsBackForEmptyConfiguration(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  []string
	}{
		{name: "missing", want: []string{"register"}},
		{name: "whitespace", value: "  \t\n", want: []string{"register"}},
		{name: "empty entries", value: " , , ", want: []string{"register"}},
		{name: "configured", value: " register, login ", want: []string{"register", "login"}},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			db := setupSecurityCenterAPITest(t)
			if testCase.value != "" {
				require.NoError(t, db.Create(&models.SystemConfig{
					ID:       "config-challenge-scenes-" + testCase.name,
					Key:      models.ConfigChallengeScenes,
					Value:    testCase.value,
					Category: "security",
				}).Error)
			}

			require.Equal(t, testCase.want, getChallengeScenes())
		})
	}
}

func TestResolveChallengeTargetRequiresExplicitMethodForDualContacts(t *testing.T) {
	db := setupSecurityCenterAPITest(t)
	seedEnabledSender(t, db, challengeTestOwner, models.SenderChannelEmail)
	seedEnabledSender(t, db, challengeTestOwner, models.SenderChannelSMS)

	target, err := resolveChallengeTarget(challengeTestOwner, "", "user@example.com", "13800138000")
	require.Error(t, err)
	require.Empty(t, target.Target)

	target, err = resolveChallengeTarget(challengeTestOwner, "sms", "user@example.com", "13800138000")
	require.NoError(t, err)
	require.Equal(t, challengeTarget{Method: "sms", Target: "13800138000"}, target)

	target, err = resolveChallengeTarget(challengeTestOwner, "", "user@example.com", "")
	require.NoError(t, err)
	require.Equal(t, challengeTarget{Method: "email", Target: "user@example.com"}, target)
	require.True(t, challengeTargetAvailable(challengeTestOwner, "user@example.com", "13800138000"))
}
