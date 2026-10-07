package termops_test

import (
	"testing"

	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func inviteInfo() *termv1.DailyPlain {
	return &termv1.DailyPlain{Action: termv1.Action_ACTION_INVITE_INFO, Body: &termv1.DailyPlain_InviteInfo{InviteInfo: &termv1.InviteInfoReq{}}}
}

func TestInviteInfoGivesTheSameCodeAndNothingWhileInvitesAreOff(t *testing.T) {
	h := newHarness(t)
	session := h.signIn(h.createAccount("alice", ""))

	result, body := h.act(session, inviteInfo())
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	require.False(t, body.GetInviteInfo().GetEnabled(), "a line without invites")
	require.Empty(t, body.GetInviteInfo().GetCode())

	require.NoError(t, h.db.AutoMigrate(&models.SignupPolicy{}, &models.InviteReward{}))
	require.NoError(t, h.db.Create(&models.SignupPolicy{AppID: lineID, SignupMode: models.SignupModeAccount, ScanIssuers: "wechat",
		AccountKinds: "email", InviteEnabled: true, InviteMinutes: 60, InviteMonthlyCap: 3}).Error)
	_, body = h.act(session, inviteInfo())
	info := body.GetInviteInfo()
	require.True(t, info.GetEnabled())
	require.Len(t, info.GetCode(), 8)
	require.EqualValues(t, 3, info.GetMonthLeft())
	require.Zero(t, info.GetInvited())
	require.Empty(t, info.GetCardCodes())

	_, body = h.act(session, inviteInfo())
	require.Equal(t, info.GetCode(), body.GetInviteInfo().GetCode(), "asking again gives the same code")
}
