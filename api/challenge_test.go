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
