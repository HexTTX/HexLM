package api

import (
	"net/http"
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// TestPushSendsNameTheirSender checks a send comes back with the username of the account that
// made it, from the create, the list and the detail alike, that a send whose account is gone
// comes back with an empty name, and that a page looks the names up in one query.
func TestPushSendsNameTheirSender(t *testing.T) {
	db := setupEndUserAPITest(t)
	require.NoError(t, db.AutoMigrate(&models.User{}))
	require.NoError(t, db.Create(&models.User{UserID: endUserTestOwner, Username: "owner-alice", PasswordHash: "unused"}).Error)
	seedTerminalSessions(t)
	target := createEndUserThroughAPI(t, map[string]any{"app_id": "end-user-line", "user_name": "henry", "password": "Correct-Horse-9"})

	created := callEndUserAPI(t, CreatePushSend, http.MethodPost, "/cloud/pushes", "", endUserTestOwner, map[string]any{
		"app_id": "end-user-line", "end_user_id": target, "priority": models.PushPriorityMandatory, "content": "Maintenance tonight.",
	})
	require.Equal(t, http.StatusOK, created.Code, created.Body.String())
	send := decodeJSONBody(t, created)
	require.Equal(t, "owner-alice", send["sender_name"])
	sendID := send["send_id"].(string)

	earlier := time.Now().Add(-time.Hour)
	require.NoError(t, db.Create(&[]models.PushSend{
		{SendID: "second-owner-send", AppID: "end-user-line", SenderAccountID: endUserTestOwner, Priority: models.PushPriorityPromo, Content: "Sale.", CreatedAt: earlier},
		{SendID: "gone-sender-send", AppID: "end-user-line", SenderAccountID: "deleted-admin", Priority: models.PushPriorityPromo, Content: "Old news.", CreatedAt: earlier.Add(-time.Minute)},
	}).Error)

	userQueries := 0
	const callbackName = "test:count-push-sender-queries"
	require.NoError(t, db.Callback().Query().After("gorm:query").Register(callbackName, func(tx *gorm.DB) {
		if tx.Statement.Schema != nil && tx.Statement.Schema.Table == "users" {
			userQueries++
		}
	}))
	list := callEndUserAPI(t, GetPushSends, http.MethodGet, "/cloud/pushes?app_id=end-user-line", "", endUserTestOwner, nil)
	require.NoError(t, db.Callback().Query().Remove(callbackName))
	require.Equal(t, http.StatusOK, list.Code, list.Body.String())
	require.Equal(t, 1, userQueries, "one page looks its senders up in one query")

	names := map[string]any{}
	for _, item := range decodeJSONBody(t, list)["items"].([]any) {
		row := item.(map[string]any)
		names[row["send_id"].(string)] = row["sender_name"]
	}
	require.Equal(t, map[string]any{sendID: "owner-alice", "second-owner-send": "owner-alice", "gone-sender-send": ""}, names)

	detail := callEndUserAPI(t, GetPushSend, http.MethodGet, "/cloud/pushes/"+sendID, sendID, endUserTestOwner, nil)
	require.Equal(t, http.StatusOK, detail.Code, detail.Body.String())
	require.Equal(t, "owner-alice", decodeJSONBody(t, detail)["sender_name"])
}
