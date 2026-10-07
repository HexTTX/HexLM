package termops_test

import (
	"testing"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func appealSubmit(recordID, reason string) *termv1.DailyPlain {
	return &termv1.DailyPlain{Action: termv1.Action_ACTION_APPEAL_SUBMIT, Body: &termv1.DailyPlain_AppealSubmit{AppealSubmit: &termv1.AppealSubmitReq{RecordId: recordID, Reason: reason}}}
}

func TestAppealSubmitFilesOnceAndAnswersWhereItStands(t *testing.T) {
	h := newHarness(t)
	require.NoError(t, h.db.AutoMigrate(&models.Appeal{}, &models.RiskSignal{}))
	alice := h.createAccount("alice", "")
	session := h.signIn(alice)
	owner, ends := alice.EndUser.EndUserID, h.now.Add(24*time.Hour)
	for _, record := range []models.EnforcementRecord{
		{RecordID: "quota-1", Action: models.EnforceRestrictDevice, TriggeredByTag: models.EnforceTagQuotaAbuse},
		{RecordID: "anomaly-1", Action: models.EnforceRestrictDevice, TriggeredByTag: models.EnforceTagProtocolAnomaly},
	} {
		record.EndUserID, record.AppID, record.OccurredAt, record.ExpiresAt, record.Status = &owner, lineID, h.now, &ends, models.EnforceStatusActive
		require.NoError(t, h.db.Create(&record).Error)
	}

	result, body := h.act(session, appealSubmit("quota-1", "家里两台电脑在用"))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	filed := body.GetAppealSubmit()
	require.Len(t, filed.GetAppealId(), 8)
	require.NotZero(t, filed.GetSubmittedAt())
	require.Zero(t, filed.GetAcceptedAt())
	require.Empty(t, filed.GetVerdict(), "no verdict before the result is sent")

	_, body = h.act(session, appealSubmit("quota-1", ""))
	require.Equal(t, filed.GetAppealId(), body.GetAppealSubmit().GetAppealId(), "sending it again reads the one filed")

	result, _ = h.act(session, appealSubmit("anomaly-1", "误判"))
	require.Equal(t, termv1.Status_STATUS_APPEAL_NOT_ALLOWED, result.Status)
	result, _ = h.act(session, appealSubmit("missing", "误判"))
	require.Equal(t, termv1.Status_STATUS_RESOURCE_NOT_FOUND, result.Status)
}
