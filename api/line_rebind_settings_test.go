package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGetLineDeviceSessionReturnsRebindDefaults(t *testing.T) {
	setupLineDeviceSessionTest(t, "account")

	recorder := invokeLineHandler(t, GetLineDeviceSession, http.MethodGet, lineTestOwnerID, lineTestAppID, "")
	require.Equal(t, http.StatusOK, recorder.Code)

	var raw struct {
		Line map[string]json.RawMessage `json:"line"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &raw))
	line := raw.Line
	require.JSONEq(t, `2`, string(line["free_rebind_quota"]))
	require.JSONEq(t, `1`, string(line["rebind_reset_count"]))
	require.JSONEq(t, `"month"`, string(line["rebind_reset_unit"]))
	require.JSONEq(t, `"purchase"`, string(line["rebind_overflow"]))
	require.JSONEq(t, `0`, string(line["rebind_cost_points"]))
	require.JSONEq(t, `86400`, string(line["rebind_cost_seconds"]))
	require.JSONEq(t, `"reject"`, string(line["device_overflow"]))
	require.JSONEq(t, `10`, string(line["device_switch_count"]))
	require.JSONEq(t, `"day"`, string(line["device_switch_unit"]))
	require.JSONEq(t, `"mixed"`, string(line["rebind_strategy"]))
}

func TestUpdateLineDeviceSessionPersistsRebindSettings(t *testing.T) {
	db := setupLineDeviceSessionTest(t, "account")

	recorder := patchLine(t, `{"free_rebind_quota": 3, "rebind_reset_count": 2, "rebind_reset_unit": "quarter", "rebind_overflow": "deduct", "rebind_cost_points": 50, "rebind_cost_seconds": 86400, "device_overflow": "evict", "device_switch_count": 2, "device_switch_unit": "week"}`)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	response := decodeLineResponse(t, recorder)
	require.Equal(t, "evict", response.Line.DeviceOverflow)
	require.Equal(t, 2, response.Line.DeviceSwitchCount)
	require.Equal(t, "week", response.Line.DeviceSwitchUnit)
	require.Equal(t, 3, response.Line.FreeRebindQuota)
	require.Equal(t, 2, response.Line.RebindResetCount)
	require.Equal(t, "quarter", response.Line.RebindResetUnit)
	require.Equal(t, "deduct", response.Line.RebindOverflow)
	require.Equal(t, 50, response.Line.RebindCostPoints)
	require.Equal(t, 86400, response.Line.RebindCostSeconds)

	stored := reloadLineApp(t, db)
	require.Equal(t, 3, stored.FreeRebindQuota)
	require.Equal(t, 2, stored.RebindResetCount)
	require.Equal(t, "quarter", stored.RebindResetUnit)
	require.Equal(t, "deduct", stored.RebindOverflow)
	require.Equal(t, 50, stored.RebindCostPoints)
	require.Equal(t, 86400, stored.RebindCostSeconds)
	require.Equal(t, "evict", stored.DeviceOverflow)
	require.Equal(t, 2, stored.DeviceSwitchCount)
	require.Equal(t, "week", stored.DeviceSwitchUnit)
	require.Equal(t, int64(1), countLineAuditLogs(t, db))

	// Each field is persisted independently; absent keys keep their values.
	recorder = patchLine(t, `{"rebind_reset_unit": "year"}`)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	stored = reloadLineApp(t, db)
	require.Equal(t, "year", stored.RebindResetUnit)
	require.Equal(t, "deduct", stored.RebindOverflow)
	require.Equal(t, 3, stored.FreeRebindQuota)

	recorder = patchLine(t, `{"rebind_overflow": "purchase", "free_rebind_quota": 0, "rebind_strategy": "paid"}`)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	stored = reloadLineApp(t, db)
	require.Equal(t, "purchase", stored.RebindOverflow)
	require.Zero(t, stored.FreeRebindQuota)
	require.Equal(t, 86400, stored.RebindCostSeconds)
	require.Equal(t, int64(3), countLineAuditLogs(t, db))
}

func TestUpdateLineDeviceSessionValidatesRebindBoundaries(t *testing.T) {
	setupLineDeviceSessionTest(t, "account")
	// Paid-only, so a zero free count is valid on its own.
	require.Equal(t, http.StatusOK, patchLine(t, `{"rebind_strategy": "paid"}`).Code)

	tests := []struct {
		field string
		value string
		want  int
	}{
		{"free_rebind_quota", "-1", http.StatusBadRequest},
		{"free_rebind_quota", "0", http.StatusOK},
		{"free_rebind_quota", "1000", http.StatusOK},
		{"free_rebind_quota", "1001", http.StatusBadRequest},
		{"rebind_reset_count", "0", http.StatusBadRequest},
		{"rebind_reset_count", "1", http.StatusOK},
		{"rebind_reset_count", "120", http.StatusOK},
		{"rebind_reset_count", "121", http.StatusBadRequest},
		{"rebind_cost_seconds", "-1", http.StatusBadRequest},
		{"rebind_cost_seconds", "0", http.StatusOK},
		{"rebind_cost_seconds", "31536000", http.StatusOK},
		{"rebind_cost_seconds", "31536001", http.StatusBadRequest},
		{"rebind_cost_points", "-1", http.StatusBadRequest},
		{"rebind_cost_points", "1000000", http.StatusOK},
		{"rebind_cost_points", "1000001", http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.field+"="+tt.value, func(t *testing.T) {
			recorder := patchLine(t, `{"`+tt.field+`": `+tt.value+`}`)
			require.Equal(t, tt.want, recorder.Code, recorder.Body.String())
		})
	}
}

func TestUpdateLineDeviceSessionRejectsInvalidRebindValues(t *testing.T) {
	db := setupLineDeviceSessionTest(t, "account")

	tests := map[string]struct {
		body    string
		message string
	}{
		"unknown unit":          {`{"rebind_reset_unit": "week"}`, "重置周期单位只能是月、季或年"},
		"uppercase unit":        {`{"rebind_reset_unit": "MONTH"}`, "重置周期单位只能是月、季或年"},
		"numeric unit":          {`{"rebind_reset_unit": 1}`, "重置周期单位只能是月、季或年"},
		"null unit":             {`{"rebind_reset_unit": null}`, "重置周期单位只能是月、季或年"},
		"unknown overflow":      {`{"rebind_overflow": "block"}`, "超额转绑只能是扣费转绑或买卡转绑"},
		"empty overflow":        {`{"rebind_overflow": ""}`, "超额转绑只能是扣费转绑或买卡转绑"},
		"null overflow":         {`{"rebind_overflow": null}`, "超额转绑只能是扣费转绑或买卡转绑"},
		"null free quota":       {`{"free_rebind_quota": null}`, "免费换绑必须是 0 到 1000 之间的整数"},
		"string free quota":     {`{"free_rebind_quota": "2"}`, "免费换绑必须是 0 到 1000 之间的整数"},
		"null reset count":      {`{"rebind_reset_count": null}`, "重置周期必须是 1 到 120 之间的整数"},
		"fractional count":      {`{"rebind_reset_count": 1.5}`, "重置周期必须是 1 到 120 之间的整数"},
		"null cost points":      {`{"rebind_cost_points": null}`, "扣除点数必须是 0 到 1000000 之间的整数"},
		"null cost seconds":     {`{"rebind_cost_seconds": null}`, "扣除时长必须在 0 到 365 天之间"},
		"boolean cost seconds":  {`{"rebind_cost_seconds": true}`, "扣除时长必须在 0 到 365 天之间"},
		"unknown overflow mode": {`{"device_overflow": "queue"}`, "超出机制只能是拒绝新机或踢旧迎新"},
		"null overflow mode":    {`{"device_overflow": null}`, "超出机制只能是拒绝新机或踢旧迎新"},
		"switch count over max": {`{"device_switch_count": 366}`, "换机间隔必须是 0 到 365 之间的整数"},
		"negative switch count": {`{"device_switch_count": -1}`, "换机间隔必须是 0 到 365 之间的整数"},
		"null switch count":     {`{"device_switch_count": null}`, "换机间隔必须是 0 到 365 之间的整数"},
		"unknown switch unit":   {`{"device_switch_unit": "year"}`, "换机间隔单位只能是天、周或月"},
		"null switch unit":      {`{"device_switch_unit": null}`, "换机间隔单位只能是天、周或月"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			recorder := patchLine(t, tt.body)
			require.Equal(t, http.StatusBadRequest, recorder.Code, recorder.Body.String())
			require.Equal(t, tt.message, decodeJSONBody(t, recorder)["error"])
		})
	}

	stored := reloadLineApp(t, db)
	require.Equal(t, "month", stored.RebindResetUnit)
	require.Equal(t, "purchase", stored.RebindOverflow)
	require.Equal(t, 1, stored.RebindResetCount)
	require.Equal(t, "reject", stored.DeviceOverflow)
	require.Equal(t, 10, stored.DeviceSwitchCount)
	require.Equal(t, "day", stored.DeviceSwitchUnit)
	require.Zero(t, countLineAuditLogs(t, db))
}

func TestUpdateLineDeviceSessionRejectsSwitchIntervalLongerThanFreeSwitchesAllow(t *testing.T) {
	db := setupLineDeviceSessionTest(t, "account")

	// 3 free switches a month leave at most 10 days between two of them.
	recorder := patchLine(t, `{"rebind_strategy": "mixed", "free_rebind_quota": 3, "rebind_reset_count": 1, "rebind_reset_unit": "month", "device_switch_count": 11, "device_switch_unit": "day"}`)
	require.Equal(t, http.StatusBadRequest, recorder.Code, recorder.Body.String())
	require.Equal(t, "换机间隔不能超过 10 天，否则周期内的免费换绑用不完", decodeJSONBody(t, recorder)["error"])
	require.Zero(t, countLineAuditLogs(t, db))

	recorder = patchLine(t, `{"rebind_strategy": "mixed", "free_rebind_quota": 3, "rebind_reset_count": 1, "rebind_reset_unit": "month", "device_switch_count": 10, "device_switch_unit": "day"}`)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())

	// The check uses the stored values for fields the patch leaves out.
	recorder = patchLine(t, `{"device_switch_unit": "week"}`)
	require.Equal(t, http.StatusBadRequest, recorder.Code, recorder.Body.String())
	recorder = patchLine(t, `{"free_rebind_quota": 50}`)
	require.Equal(t, http.StatusBadRequest, recorder.Code, recorder.Body.String())
	require.Equal(t, "免费次数多于周期天数时，换机间隔只能填 0", decodeJSONBody(t, recorder)["error"])

	// A paid-only line has no free switches for the interval to limit.
	recorder = patchLine(t, `{"rebind_strategy": "paid", "device_switch_count": 12, "device_switch_unit": "month"}`)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	// Fields unrelated to the interval still save while it is out of range.
	recorder = patchLine(t, `{"pin_policy": "permit"}`)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
}

func TestUpdateLineDeviceSessionKeepsRebindStrategyConsistent(t *testing.T) {
	db := setupLineDeviceSessionTest(t, "account")

	recorder := patchLine(t, `{"rebind_strategy": "flat"}`)
	require.Equal(t, http.StatusBadRequest, recorder.Code, recorder.Body.String())
	require.Equal(t, "换机策略只能是免费、付费或混合", decodeJSONBody(t, recorder)["error"])

	// Free and mixed strategies need at least one free switch.
	for _, strategy := range []string{"free", "mixed"} {
		recorder = patchLine(t, `{"rebind_strategy": "`+strategy+`", "free_rebind_quota": 0}`)
		require.Equal(t, http.StatusBadRequest, recorder.Code, recorder.Body.String())
		require.Equal(t, "免费或混合策略的免费次数至少为 1", decodeJSONBody(t, recorder)["error"])
	}
	recorder = patchLine(t, `{"rebind_strategy": "mixed", "free_rebind_quota": 1}`)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Equal(t, "mixed", reloadLineApp(t, db).RebindStrategy)
	recorder = patchLine(t, `{"free_rebind_quota": 0}`)
	require.Equal(t, http.StatusBadRequest, recorder.Code, recorder.Body.String())

	// Evicting the oldest device on a multi-device line only goes with free switches.
	recorder = patchLine(t, `{"device_quota": 3, "device_overflow": "evict"}`)
	require.Equal(t, http.StatusBadRequest, recorder.Code, recorder.Body.String())
	require.Equal(t, "踢旧迎新只能搭配免费换机策略", decodeJSONBody(t, recorder)["error"])
	recorder = patchLine(t, `{"device_quota": 3, "device_overflow": "evict", "rebind_strategy": "free"}`)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	recorder = patchLine(t, `{"rebind_strategy": "paid"}`)
	require.Equal(t, http.StatusBadRequest, recorder.Code, recorder.Body.String())
	// Back on a single device the stored evict policy no longer applies.
	recorder = patchLine(t, `{"device_quota": 1, "rebind_strategy": "paid"}`)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	stored := reloadLineApp(t, db)
	require.Equal(t, "paid", stored.RebindStrategy)
	require.Equal(t, "evict", stored.DeviceOverflow)
}

func TestUpdateLineDeviceSessionUnchangedRebindSkipsAudit(t *testing.T) {
	db := setupLineDeviceSessionTest(t, "account")

	recorder := patchLine(t, `{"free_rebind_quota": 2, "rebind_strategy": "mixed", "rebind_reset_count": 1, "rebind_reset_unit": "month", "rebind_overflow": "purchase", "rebind_cost_points": 0, "rebind_cost_seconds": 86400, "device_overflow": "reject", "device_switch_count": 10, "device_switch_unit": "day"}`)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Equal(t, "month", decodeLineResponse(t, recorder).Line.RebindResetUnit)
	require.Zero(t, countLineAuditLogs(t, db))

	recorder = patchLine(t, `{"rebind_cost_points": 10}`)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Equal(t, int64(1), countLineAuditLogs(t, db))

	recorder = patchLine(t, `{"rebind_cost_points": 10, "rebind_overflow": "purchase"}`)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Equal(t, int64(1), countLineAuditLogs(t, db))
}
