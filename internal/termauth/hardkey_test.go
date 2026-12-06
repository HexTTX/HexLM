package termauth_test

import (
	"bytes"
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/termclient"
	"github.com/HexTTX/HexLM/sdk/go/termcrypto"
	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"hexlm/database/models"
	"hexlm/internal/services"
	"hexlm/internal/termtest"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
)

func servesDogs(h *harness) {
	h.app.LoginMode = "account,card,hardkey"
}

func (h *harness) newDog(keyVer, serial string) (*termclient.SoftDog, *services.Identity) {
	h.t.Helper()
	dog, err := termtest.NewSoftDog(keyVer)
	require.NoError(h.t, err)
	identity, err := services.NewIdentityService(h.db).CreateEndUser(services.CreateEndUserInput{
		AppID: lineID, Mode: models.EndUserModeHardKey, DogSerial: serial, DogID: dog.PublicKey, DogKeyVer: dog.KeyVer, Now: h.now,
	})
	require.NoError(h.t, err)
	return dog, identity
}

// dogSignIn signs in with identity, which the frame builder signs through sign.
func (h *harness) dogSignIn(identity *termv1.IdentityPlain, sign func([]byte) ([]byte, error)) (*termclient.Result, *termclient.Bootstrap) {
	h.t.Helper()
	req, err := termclient.NewHardKeyAuth(h.wireVersion(), identity, h.now, sign)
	require.NoError(h.t, err)
	return h.send(req)
}

func TestHardwareKeysSignInWithEveryAlgorithm(t *testing.T) {
	h := newHarness(t, servesDogs)
	for _, tc := range []struct{ keyVer, serial string }{
		{termcrypto.DogKeyEd25519, "HK-ED"}, {termcrypto.DogKeyP256, "HK-P256"}, {termcrypto.DogKeySM2, "HK-SM2"},
	} {
		dog, identity := h.newDog(tc.keyVer, tc.serial)
		result, boot := h.dogSignIn(labelled(dog.Identity(), "Lab PC"), dog.Sign)
		require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status, "%s: %v", tc.keyVer, result.Reject)
		require.Equal(t, termv1.Status_STATUS_SUCCESS, h.heartbeat(boot.Session))
		chain := h.chainOf(boot.Session.ID)
		require.Equal(t, identity.EndUser.EndUserID, chain.EndUserID)
		require.Equal(t, "Lab PC", chain.DeviceLabel, "the label names the machine the dog is in")

		logs := h.loginLogs()
		last := logs[len(logs)-1]
		require.Equal(t, "hardkey", last.LoginMethod)
		require.Equal(t, tc.serial, last.Username, "the log names the dog by its serial")
		require.Equal(t, "success", last.Status)
	}
}

func TestAHardwareKeyChainFollowsTheDog(t *testing.T) {
	h := newHarness(t, func(h *harness) {
		servesDogs(h)
		h.app.GraceWindowSeconds = 3600
	})
	dog, identity := h.newDog(termcrypto.DogKeyEd25519, "HK-1")
	result, first := h.dogSignIn(labelled(dog.Identity(), "Home PC"), dog.Sign)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	require.EqualValues(t, 3600*1000, first.GraceWindowMs, "a dog gets the line's offline grace")

	// The dog moves to another machine: its one chain moves with it, the device quota never counts.
	h.now = h.now.Add(time.Minute)
	result, second := h.dogSignIn(labelled(dog.Identity(), "Office PC"), dog.Sign)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	require.EqualValues(t, 1, h.liveChains(identity.EndUser.EndUserID))
	require.Equal(t, "Office PC", h.chainOf(second.Session.ID).DeviceLabel)
	result, _ = h.rebuild(first)
	require.Equal(t, termv1.Status_STATUS_REISSUE_KEY_INVALID, result.Status, "the machine it left cannot rebuild")
}

func TestHardwareKeysThatCannotProveThemselvesAnswerAuthFailed(t *testing.T) {
	h := newHarness(t, servesDogs)
	dog, identity := h.newDog(termcrypto.DogKeyEd25519, "HK-1")
	stranger, err := termtest.NewSoftDog(termcrypto.DogKeyEd25519)
	require.NoError(t, err)

	status := func(identity *termv1.IdentityPlain, sign func([]byte) ([]byte, error)) termv1.Status {
		result, _ := h.dogSignIn(identity, sign)
		return result.Status
	}
	require.Equal(t, termv1.Status_STATUS_AUTH_FAILED, status(stranger.Identity(), stranger.Sign), "a dog nobody registered")
	require.Equal(t, termv1.Status_STATUS_AUTH_FAILED, status(dog.Identity(), stranger.Sign), "a copied dog ID without the key")
	wrongVersion := dog.Identity()
	wrongVersion.GetHardKey().DogKeyVer = termcrypto.DogKeyP256
	require.Equal(t, termv1.Status_STATUS_AUTH_FAILED, status(wrongVersion, dog.Sign), "the caller does not pick the lock")
	require.Equal(t, termv1.Status_STATUS_FRAME_MALFORMED, status(dog.Identity(), nil), "no signature at all")

	reasons := map[string]int{}
	for _, entry := range h.loginLogs() {
		reasons[entry.ErrorMsg]++
	}
	require.Equal(t, 1, reasons["unknown_dog"])
	require.Equal(t, 2, reasons["dog_signature"])

	// A lost dog signs nobody in; the dog swapped in does.
	identities := services.NewIdentityService(h.db)
	require.NoError(t, identities.ReportLostDog(lineID, identity.EndUser.EndUserID, h.now))
	require.Equal(t, termv1.Status_STATUS_AUTH_FAILED, status(dog.Identity(), dog.Sign))
	replacement, err := termtest.NewSoftDog(termcrypto.DogKeySM2)
	require.NoError(t, err)
	_, err = identities.SwapDog(lineID, identity.EndUser.EndUserID, services.DogInput{Serial: "HK-2", PublicKey: replacement.PublicKey, KeyVer: replacement.KeyVer}, h.now)
	require.NoError(t, err)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, status(replacement.Identity(), replacement.Sign))
}

func TestLinesThatServeNoDogsTurnThemAway(t *testing.T) {
	h := newHarness(t, nil)
	dog, _ := h.newDog(termcrypto.DogKeyEd25519, "HK-1")
	result, _ := h.dogSignIn(dog.Identity(), dog.Sign)
	require.Equal(t, termv1.Status_STATUS_AUTH_FAILED, result.Status)
	logs := h.loginLogs()
	require.Equal(t, "mode_closed", logs[len(logs)-1].ErrorMsg)
}

func TestHardwareKeyV2LegacyV1AndCrossLineBinding(t *testing.T) {
	h := newHarness(t, servesDogs)
	dog, _ := h.newDog(termcrypto.DogKeyEd25519, "HK-V2")

	// Default NewHardKeyAuth signs v2 and succeeds.
	res, boot := h.dogSignIn(dog.Identity(), dog.Sign)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, res.Status)
	require.NotNil(t, boot)

	// Legacy v1 (SigVersion=1) stays accepted for older terminals.
	legacyID := dog.Identity()
	legacyID.GetHardKey().SigVersion = 1
	h.now = h.now.Add(time.Second)
	res, _ = h.dogSignIn(legacyID, dog.Sign)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, res.Status)

	// Unsupported sig_version > 2 is refused with STATUS_AUTH_FAILED.
	futureID := dog.Identity()
	futureID.GetHardKey().SigVersion = 3
	h.now = h.now.Add(time.Second)
	res, _ = h.dogSignIn(futureID, dog.Sign)
	require.Equal(t, termv1.Status_STATUS_AUTH_FAILED, res.Status)

	// A v2 signature produced for a different software line must not verify here.
	h.now = h.now.Add(time.Second)
	wrongLineSign := func(msg []byte) ([]byte, error) {
		// Replace the embedded wire software ID before signing to mimic cross-line replay.
		other := bytes.Replace(msg, []byte(termclient.WireID(lineID)), []byte("Hex99999999"), 1)
		return dog.Sign(other)
	}
	res, _ = h.dogSignIn(dog.Identity(), wrongLineSign)
	require.Equal(t, termv1.Status_STATUS_AUTH_FAILED, res.Status)
}

func TestHardwareKeyGraceGrantOnBootstrapReissueAndHeartbeat(t *testing.T) {
	h := newHarness(t, func(h *harness) {
		servesDogs(h)
		h.app.GraceWindowSeconds = 3600
	})
	dog, _ := h.newDog(termcrypto.DogKeyEd25519, "HK-GRACE")
	signPub, _, err := termcrypto.ParsePublicKey(h.version.PublicKey)
	require.NoError(t, err)

	// FirstAuth returns a signed GraceGrant anchored at h.now.
	res, boot := h.dogSignIn(dog.Identity(), dog.Sign)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, res.Status)
	require.True(t, termcrypto.VerifyGraceGrant(signPub, boot.GraceGrant, boot.GraceGrantSig))
	var g1 termv1.GraceGrant
	require.NoError(t, proto.Unmarshal(boot.GraceGrant, &g1))
	require.Equal(t, termclient.WireID(lineID), g1.GetSoftwareId())
	require.Equal(t, termclient.WireID(h.version.VersionID), g1.GetVersionId())
	require.Equal(t, dog.PublicKey, g1.GetDogId())
	require.EqualValues(t, h.now.UnixMilli(), g1.GetAnchorMs())
	require.EqualValues(t, 3600*1000, g1.GetGraceWindowMs())
	require.NotEmpty(t, g1.GetChainId())

	// Heartbeat refreshes GraceGrant with the new server timestamp.
	h.now = h.now.Add(5 * time.Minute)
	hbReq, err := boot.Session.Heartbeat(h.now)
	require.NoError(t, err)
	status, hbFrame := h.server.Serve(context.Background(), source, bytes.NewReader(hbReq.Frame))
	require.Equal(t, http.StatusOK, status)
	hbRes, err := boot.Session.ReadHeartbeat(hbReq, hbFrame)
	require.NoError(t, err)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, hbRes.Status)
	require.True(t, termcrypto.VerifyGraceGrant(signPub, hbRes.GraceGrant, hbRes.GraceGrantSig))
	var g2 termv1.GraceGrant
	require.NoError(t, proto.Unmarshal(hbRes.GraceGrant, &g2))
	require.Equal(t, g1.GetChainId(), g2.GetChainId())
	require.Equal(t, dog.PublicKey, g2.GetDogId())
	require.EqualValues(t, h.now.UnixMilli(), g2.GetAnchorMs())

	// Reissue (even carrying a machine device_id) succeeds for hard_key and refreshes GraceGrant.
	h.now = h.now.Add(5 * time.Minute)
	reReq, err := termclient.NewReissueWithDevice(h.wireVersion(), boot.ReissueKeyID, "different-host-pc", boot.ReissueKey, h.now)
	require.NoError(t, err)
	reRes, rebuilt := h.sendReissue(reReq)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, reRes.Status)
	require.True(t, termcrypto.VerifyGraceGrant(signPub, rebuilt.GraceGrant, rebuilt.GraceGrantSig))
	var g3 termv1.GraceGrant
	require.NoError(t, proto.Unmarshal(rebuilt.GraceGrant, &g3))
	require.Equal(t, g1.GetChainId(), g3.GetChainId())
	require.EqualValues(t, h.now.UnixMilli(), g3.GetAnchorMs())

	// Account identities on the same line never receive a GraceGrant on heartbeat either.
	h.createAccount("alice")
	acctBoot := h.mustSignIn(accountIdentity("alice", password, "pc-1"))
	require.Empty(t, acctBoot.GraceGrant)
	acctHB, err := acctBoot.Session.Heartbeat(h.now)
	require.NoError(t, err)
	_, acctFrame := h.server.Serve(context.Background(), source, bytes.NewReader(acctHB.Frame))
	acctRes, err := acctBoot.Session.ReadHeartbeat(acctHB, acctFrame)
	require.NoError(t, err)
	require.Empty(t, acctRes.GraceGrant)
}
