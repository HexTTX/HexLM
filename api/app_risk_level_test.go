package api

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGetAppInfoReturnsDefaultRiskLevel(t *testing.T) {
	db := setupLineDeviceSessionTest(t, "account,card")
	require.Equal(t, appRiskLevelStandard, reloadLineApp(t, db).RiskLevel)

	recorder := invokeAppInfoHandler(t, GetAppInfo, http.MethodGet, nil)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Equal(t, appRiskLevelStandard, decodeJSONBody(t, recorder)["risk_level"])
}

func TestUpdateAppInfoPersistsAndReturnsRiskLevel(t *testing.T) {
	db := setupLineDeviceSessionTest(t, "account,card")

	for _, level := range []string{appRiskLevelStrict, appRiskLevelRelaxed, appRiskLevelStandard} {
		recorder := putAppInfo(t, map[string]any{"risk_level": level})
		require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
		require.Equal(t, level, reloadLineApp(t, db).RiskLevel)

		recorder = invokeAppInfoHandler(t, GetAppInfo, http.MethodGet, nil)
		require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
		require.Equal(t, level, decodeJSONBody(t, recorder)["risk_level"])
	}
}

func TestUpdateAppInfoRejectsInvalidRiskLevel(t *testing.T) {
	cases := []struct {
		name  string
		level string
	}{
		{name: "unknown", level: "medium"},
		{name: "empty", level: ""},
		{name: "uppercase", level: "STRICT"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := setupLineDeviceSessionTest(t, "account,card")
			recorder := putAppInfo(t, map[string]any{"risk_level": appRiskLevelStrict})
			require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())

			recorder = putAppInfo(t, map[string]any{"risk_level": tc.level, "enterprise_enabled": true})
			require.Equal(t, http.StatusBadRequest, recorder.Code, recorder.Body.String())
			require.Equal(t, appRiskLevelInvalidMessage, decodeJSONBody(t, recorder)["error"])
			stored := reloadLineApp(t, db)
			require.Equal(t, appRiskLevelStrict, stored.RiskLevel)
			require.False(t, stored.EnterpriseEnabled)
		})
	}
}

func TestUpdateAppInfoKeepsRiskLevelWhenOmitted(t *testing.T) {
	db := setupLineDeviceSessionTest(t, "account,card")
	recorder := putAppInfo(t, map[string]any{"risk_level": appRiskLevelRelaxed})
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())

	recorder = putAppInfo(t, map[string]any{"enterprise_enabled": true})
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	stored := reloadLineApp(t, db)
	require.Equal(t, appRiskLevelRelaxed, stored.RiskLevel)
	require.True(t, stored.EnterpriseEnabled)
}
