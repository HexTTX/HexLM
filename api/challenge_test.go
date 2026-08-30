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
	require.NoError(t, db.Where("key = ?", models.ConfigEmailEnabled).Assign(models.SystemConfig{
		ID: "challenge-email-enabled", Key: models.ConfigEmailEnabled, Value: "true", Category: "security",
	}).FirstOrCreate(&models.SystemConfig{}).Error)
	require.NoError(t, db.Where("key = ?", models.ConfigSMSEnabled).Assign(models.SystemConfig{
		ID: "challenge-sms-enabled", Key: models.ConfigSMSEnabled, Value: "true", Category: "security",
	}).FirstOrCreate(&models.SystemConfig{}).Error)

	target, err := resolveChallengeTarget("", "user@example.com", "13800138000")
	require.Error(t, err)
	require.Empty(t, target.Target)

	target, err = resolveChallengeTarget("sms", "user@example.com", "13800138000")
	require.NoError(t, err)
	require.Equal(t, challengeTarget{Method: "sms", Target: "13800138000"}, target)

	target, err = resolveChallengeTarget("", "user@example.com", "")
	require.NoError(t, err)
	require.Equal(t, challengeTarget{Method: "email", Target: "user@example.com"}, target)
	require.True(t, challengeTargetAvailable("user@example.com", "13800138000"))
}
