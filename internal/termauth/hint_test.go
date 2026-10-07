package termauth_test

import (
	"testing"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"hexlm/database/models"
	"hexlm/internal/services"

	"github.com/stretchr/testify/require"
)

func TestANewSessionStartsWithTheHintOfItsQueue(t *testing.T) {
	h := newHarness(t, nil)
	alice := h.createAccount("alice")

	first := h.mustSignIn(accountIdentity("alice", password, "pc-1"))
	session, err := h.store.Get(first.Session.ID, h.now)
	require.NoError(t, err)
	require.False(t, session.Hint, "nothing is waiting")

	_, err = services.NewPushService(h.db).Enqueue(services.PushInput{
		AppID: lineID, EndUserID: alice.EndUser.EndUserID, Priority: models.PushPriorityMandatory, Content: "维护通知", Now: h.now,
	})
	require.NoError(t, err)

	// The session built next reads the queue and starts with the hint on.
	h.now = h.now.Add(time.Minute)
	result, rebuilt := h.rebuild(first)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status, "reject %v", result.Reject)
	session, err = h.store.Get(rebuilt.Session.ID, h.now)
	require.NoError(t, err)
	require.True(t, session.Hint)
}
