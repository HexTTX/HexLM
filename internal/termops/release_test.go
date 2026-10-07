package termops_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"strings"
	"testing"
	"time"

	"github.com/HexTTX/HexLM/sdk/go/codesign"
	"github.com/HexTTX/HexLM/sdk/go/termclient"
	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"hexlm/database/models"
	"hexlm/internal/services"
	"hexlm/internal/termsession"

	"github.com/stretchr/testify/require"
)

func releaseCheck() *termv1.DailyPlain {
	return &termv1.DailyPlain{Action: termv1.Action_ACTION_RELEASE_CHECK, Body: &termv1.DailyPlain_ReleaseCheck{ReleaseCheck: &termv1.ReleaseCheckReq{}}}
}

// signInOn puts a session of the identity on a build straight into the store.
func (h *harness) signInOn(identity *services.Identity, version *models.Version) *termclient.Session {
	h.t.Helper()
	sessionKey, signKey := make([]byte, 32), make([]byte, 32)
	_, _ = rand.Read(sessionKey)
	_, _ = rand.Read(signKey)
	id := "session-" + identity.EndUser.EndUserID
	_, err := h.store.Create(termsession.Session{
		SessionID: id, AppID: lineID, EndUserID: identity.EndUser.EndUserID, ChainID: "chain-" + id, VersionID: version.VersionID,
		SessionKey: sessionKey, SignKey: signKey,
		CreatedAt: h.now, LastSeenAt: h.now, ExpiresAt: h.now.Add(time.Hour), HardExpiresAt: h.now.Add(24 * time.Hour),
	}, 0, h.now)
	require.NoError(h.t, err)
	session, err := termclient.NewSession(id, sessionKey, signKey)
	require.NoError(h.t, err)
	return session
}

func TestReleaseCheckAnswersWithTheNewestInstallableBuild(t *testing.T) {
	h := newHarness(t)
	require.NoError(t, h.db.AutoMigrate(&models.Version{}))
	public, private, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	versions := services.NewVersionService(h.db)
	_, _, err = versions.SetCodeSignKey(lineID, codesign.EncodePublicKey(public))
	require.NoError(t, err)
	running, err := versions.PublishVersion(lineID, services.PublishVersionInput{VersionNumber: "1.0.0", VersionCode: 1}, h.now)
	require.NoError(t, err)
	// The cloud switch pauses the cloud primitives only; checking for a build is not one of them.
	require.NoError(t, h.db.Model(&models.App{}).Where("app_id = ?", lineID).Update("cloud_enabled", false).Error)
	session := h.signInOn(h.createAccount("alice", ""), running)

	result, body := h.act(session, releaseCheck())
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	require.Empty(t, body.GetReleaseCheck().GetLatestVersionId(), "nothing newer yet")

	newer, err := versions.PublishVersion(lineID, services.PublishVersionInput{VersionNumber: "1.1.0", VersionCode: 2, Title: "Faster", Notes: "Sync is faster."}, h.now)
	require.NoError(t, err)
	raw, err := codesign.Encode(&codesign.Manifest{
		Format: codesign.Format, SoftwareID: lineID, VersionID: newer.VersionID, VersionNumber: "1.1.0", VersionCode: 2,
		Platform: newer.Platform, DownloadURL: "https://cdn.example.com/1.1.0.exe", SizeBytes: 10, SHA256: strings.Repeat("aa", 32),
	})
	require.NoError(t, err)
	_, err = versions.SubmitManifest(newer.VersionID, raw, codesign.Sign(private, raw))
	require.NoError(t, err)

	result, body = h.act(session, releaseCheck())
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	offer := body.GetReleaseCheck()
	require.Equal(t, termclient.WireID(newer.VersionID), offer.GetLatestVersionId())
	require.Equal(t, "Faster", offer.GetLatestTitle())
	require.Equal(t, "Sync is faster.", offer.GetLatestNotes())
	require.True(t, codesign.Verify(public, offer.GetManifest(), offer.GetManifestSig()))
}
