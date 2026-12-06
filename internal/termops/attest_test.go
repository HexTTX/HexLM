package termops_test

import (
	"bytes"
	"testing"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termclient"
	"github.com/HexTTX/HexLM/sdk/go/termcrypto"
	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"hexlm/database/models"
	"hexlm/internal/services"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
)

func attestReq(hostNonce []byte) *termv1.DailyPlain {
	return &termv1.DailyPlain{
		Action: termv1.Action_ACTION_ATTEST,
		Body:   &termv1.DailyPlain_Attest{Attest: &termv1.AttestReq{HostNonce: hostNonce}},
	}
}

func TestAttestIssuesServerSignedEntitlementLease(t *testing.T) {
	h := newHarness(t)
	require.NoError(t, h.db.AutoMigrate(&models.Version{}))
	version, err := services.NewVersionService(h.db).PublishVersion(lineID, services.PublishVersionInput{
		VersionNumber: "1.0.0", VersionCode: 1,
	}, h.now)
	require.NoError(t, err)
	signPub, _, err := termcrypto.ParsePublicKey(version.PublicKey)
	require.NoError(t, err)

	// Attestation is a core entitlement check, so disabling the cloud switch must not pause it.
	require.NoError(t, h.db.Model(&models.App{}).Where("app_id = ?", lineID).Update("cloud_enabled", false).Error)
	require.NoError(t, h.db.Create(&models.EditionBase{AppID: lineID, FeatCodes: "basic,export"}).Error)

	alice := h.createAccount("alice", "")
	_, err = services.NewEntitlementService(h.db).ApplyGrant(lineID, alice.EndUser.EndUserID, services.Grant{
		Kind: services.GrantTime, Tier: models.TimeTierMonth, Seconds: 30 * 86400,
	}, h.now)
	require.NoError(t, err)
	session := h.signInOn(alice, version)

	// Host nonce up to 64 bytes is echoed verbatim inside the signed EntitlementLease.
	nonce32 := bytes.Repeat([]byte{0x5A}, 32)
	result, body := h.act(session, attestReq(nonce32))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	require.True(t, result.Authenticated)
	resp := body.GetAttest()
	require.NotNil(t, resp)
	require.True(t, termcrypto.VerifyLease(signPub, resp.GetLease(), resp.GetLeaseSig()))

	var lease termv1.EntitlementLease
	require.NoError(t, proto.Unmarshal(resp.GetLease(), &lease))
	require.Equal(t, termclient.WireID(lineID), lease.GetSoftwareId())
	require.Equal(t, termclient.WireID(version.VersionID), lease.GetVersionId())
	require.Equal(t, alice.EndUser.EndUserID, lease.GetEndUserId())
	require.Equal(t, session.ID, lease.GetSessionId())
	require.Equal(t, nonce32, lease.GetHostNonce())
	require.EqualValues(t, h.now.UnixMilli(), lease.GetIssuedAtMs())
	require.GreaterOrEqual(t, lease.GetExpiresAtMs(), uint64(h.now.Add(5*time.Minute).UnixMilli()))
	require.True(t, lease.GetRights().GetTimeValid())
	require.Equal(t, termv1.TimeTier_TIME_TIER_MONTH, lease.GetRights().GetActiveTier())
	require.Equal(t, []string{"basic", "export"}, lease.GetRights().GetFeatCodes())

	// Empty nonce and 64-byte nonce both succeed; 65-byte nonce is rejected with FRAME_MALFORMED.
	resEmpty, bodyEmpty := h.act(session, attestReq(nil))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, resEmpty.Status)
	require.True(t, termcrypto.VerifyLease(signPub, bodyEmpty.GetAttest().GetLease(), bodyEmpty.GetAttest().GetLeaseSig()))

	res64, _ := h.act(session, attestReq(bytes.Repeat([]byte{0x01}, 64)))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, res64.Status)

	res65, _ := h.act(session, attestReq(bytes.Repeat([]byte{0x02}, 65)))
	require.Equal(t, termv1.Status_STATUS_FRAME_MALFORMED, res65.Status)
	require.True(t, res65.Authenticated, "in-session rejection must carry session ResponseMAC")

	// When entitlement expires sooner than max(sessionTTL, 5m), lease expiry clamps to it.
	shortExp := h.now.Add(90 * time.Second)
	require.NoError(t, h.db.Model(&models.Entitlement{}).Where("end_user_id = ?", alice.EndUser.EndUserID).
		Update("expires_at", shortExp).Error)
	resClamp, bodyClamp := h.act(session, attestReq([]byte("clamp")))
	require.Equal(t, termv1.Status_STATUS_SUCCESS, resClamp.Status)
	var clamped termv1.EntitlementLease
	require.NoError(t, proto.Unmarshal(bodyClamp.GetAttest().GetLease(), &clamped))
	require.EqualValues(t, shortExp.UnixMilli(), clamped.GetExpiresAtMs())

	// A revoked version must not obtain a fresh signed lease.
	require.NoError(t, h.db.Model(&models.Version{}).Where("version_id = ?", version.VersionID).
		Update("status", models.VersionStatusRevoked).Error)
	resRevoked, _ := h.act(session, attestReq([]byte("revoked")))
	require.Equal(t, termv1.Status_STATUS_VERSION_REVOKED, resRevoked.Status)
	require.True(t, resRevoked.Authenticated)
}
