package api

import (
	"net/http"
	"net/url"
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func TestTelemetryAPISummarizesAndPagesTheLinesEvents(t *testing.T) {
	db := setupEndUserAPITest(t)
	now := time.Now().UTC()
	alice, org := "alice", "org-1"
	require.NoError(t, db.Create(&[]models.Credential{
		{CredentialID: "c-alice", AppID: "end-user-line", EndUserID: "eu-alice", UserName: &alice, CreatedAt: now, UpdatedAt: now},
		{CredentialID: "c-shared", AppID: "end-user-line", EndUserID: "eu-shared", OrganizationID: &org, CreatedAt: now, UpdatedAt: now},
	}).Error)
	event := func(id, user, eventType, feat string, at time.Time) models.TelemetryEvent {
		return models.TelemetryEvent{EventID: id, AppID: "end-user-line", EndUserID: user, EventType: eventType, FeatCode: feat, Extra: `{"format":"pdf"}`, OccurredAt: at, IngestedAt: at}
	}
	// Two events share their arrival time, so a page border between them leans on the event ID.
	tied := now.Add(-time.Minute)
	require.NoError(t, db.Create(&[]models.TelemetryEvent{
		event("e-1", "eu-alice", "export", "pro", now.Add(-3*time.Minute)),
		event("e-2", "eu-alice", "export", "pro", tied),
		event("e-3", "eu-shared", "export", "", tied),
		event("e-4", "eu-shared", "crash", "", now.Add(-2*time.Minute)),
		event("e-old", "eu-alice", "export", "", now.AddDate(0, 0, -40)),
	}).Error)

	summary := decodeJSONBody(t, callEnterpriseAPI(t, GetTelemetrySummary, http.MethodGet, "/?app_id=end-user-line&days=7", endUserTestOwner, nil, nil))
	require.EqualValues(t, 4, summary["total"], "the 40-day-old event is outside seven days")
	items := summary["items"].([]any)
	require.Equal(t, "export", items[0].(map[string]any)["event_type"])
	require.EqualValues(t, 3, items[0].(map[string]any)["events"])
	require.EqualValues(t, 2, items[0].(map[string]any)["users"])
	everything := decodeJSONBody(t, callEnterpriseAPI(t, GetTelemetrySummary, http.MethodGet, "/?app_id=end-user-line&days=0", endUserTestOwner, nil, nil))
	require.EqualValues(t, 5, everything["total"])
	require.Equal(t, http.StatusForbidden, callEnterpriseAPI(t, GetTelemetrySummary, http.MethodGet, "/?app_id=end-user-line", "someone-else", nil, nil).Code)

	var seen []string
	cursor := ""
	for page := 0; page < 3; page++ {
		path := "/?app_id=end-user-line&days=7&event_type=export&limit=1"
		if cursor != "" {
			path += "&cursor=" + url.QueryEscape(cursor)
		}
		body := decodeJSONBody(t, callEnterpriseAPI(t, GetTelemetryEvents, http.MethodGet, path, endUserTestOwner, nil, nil))
		for _, item := range body["items"].([]any) {
			seen = append(seen, item.(map[string]any)["event_id"].(string))
		}
		cursor, _ = body["next_cursor"].(string)
		if cursor == "" {
			break
		}
	}
	require.ElementsMatch(t, []string{"e-1", "e-2", "e-3"}, seen, "every export once, across the tied arrival time")
	require.Len(t, seen, 3)

	byName := decodeJSONBody(t, callEnterpriseAPI(t, GetTelemetryEvents, http.MethodGet, "/?app_id=end-user-line&days=7&q=alice", endUserTestOwner, nil, nil))
	require.Len(t, byName["items"], 2)
	first := byName["items"].([]any)[0].(map[string]any)
	require.Equal(t, "alice", first["user_label"])
	require.Equal(t, "pdf", first["extra"].(map[string]any)["format"])
	shared := decodeJSONBody(t, callEnterpriseAPI(t, GetTelemetryEvents, http.MethodGet, "/?app_id=end-user-line&days=7&q=eu-shared", endUserTestOwner, nil, nil))
	require.Len(t, shared["items"], 2)
	require.Equal(t, true, shared["items"].([]any)[0].(map[string]any)["shared"])
	byFeature := decodeJSONBody(t, callEnterpriseAPI(t, GetTelemetryEvents, http.MethodGet, "/?app_id=end-user-line&days=7&q=pro", endUserTestOwner, nil, nil))
	require.Len(t, byFeature["items"], 2)

	require.Equal(t, http.StatusBadRequest, callEnterpriseAPI(t, GetTelemetryEvents, http.MethodGet, "/?app_id=end-user-line&cursor=not-ours", endUserTestOwner, nil, nil).Code)
}
