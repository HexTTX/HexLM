package termauth_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"strings"
	"testing"

	"github.com/HexTTX/HexLM/sdk/go/codesign"
	"github.com/HexTTX/HexLM/sdk/go/termclient"
	"github.com/HexTTX/HexLM/sdk/go/termv1"
	"hexlm/database/models"
	"hexlm/internal/services"
	"hexlm/internal/termsession"

	"github.com/stretchr/testify/require"
)

// releaseHarness is a line with a registered code signing key; the build the harness publishes
// embeds it.
func releaseHarness(t *testing.T) (*harness, ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	public, private, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	h := newHarness(t, func(h *harness) { h.app.CodeSignKey = codesign.EncodePublicKey(public) })
	t.Cleanup(termsession.SetDefault(h.store))
	return h, public, private
}

// releaseBuild publishes a newer build and hands in its signed manifest.
func (h *harness) releaseBuild(private ed25519.PrivateKey, number string, code int64) *models.Version {
	h.t.Helper()
	versions := services.NewVersionService(h.db)
	version, err := versions.PublishVersion(lineID, services.PublishVersionInput{
		VersionNumber: number, VersionCode: code, Title: "Build " + number, Notes: "What changed in " + number,
	}, h.now)
	require.NoError(h.t, err)
	raw, err := codesign.Encode(&codesign.Manifest{
		Format: codesign.Format, SoftwareID: termclient.WireID(lineID), VersionID: termclient.WireID(version.VersionID),
		VersionNumber: number, VersionCode: code, Platform: version.Platform,
		DownloadURL: "https://cdn.example.com/" + number + ".exe", SizeBytes: 4096, SHA256: strings.Repeat("1e", 32),
	})
	require.NoError(h.t, err)
	_, err = versions.SubmitManifest(version.VersionID, raw, codesign.Sign(private, raw))
	require.NoError(h.t, err)
	return version
}

func TestBootstrapsOfferTheNewestInstallableBuild(t *testing.T) {
	h, public, private := releaseHarness(t)
	h.createAccount("alice")
	identity := accountIdentity("alice", password, "pc-1")
	require.Nil(t, h.mustSignIn(identity).Release, "nothing newer yet")

	newer := h.releaseBuild(private, "1.1.0", 2)
	boot := h.mustSignIn(identity)
	offer := boot.Release
	require.NotNil(t, offer, "the signed response carries the build")
	require.Equal(t, termclient.WireID(newer.VersionID), offer.GetLatestVersionId())
	require.Equal(t, "https://cdn.example.com/1.1.0.exe", offer.GetDownloadUrl())
	require.Equal(t, "Build 1.1.0", offer.GetLatestTitle())
	require.Equal(t, "What changed in 1.1.0", offer.GetLatestNotes())
	require.True(t, codesign.Verify(public, offer.GetManifest(), offer.GetManifestSig()), "the terminal verifies the owner's signature")

	result, rebuilt := h.rebuild(boot)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status)
	require.Equal(t, offer.GetLatestVersionId(), rebuilt.Release.GetLatestVersionId(), "a session rebuild offers it too")

	upgraded := h.wireVersion()
	upgraded.VersionID, upgraded.PublicKey = termclient.WireID(newer.VersionID), newer.PublicKey
	req, err := termclient.NewReissue(upgraded, rebuilt.ReissueKeyID, rebuilt.ReissueKey, h.now)
	require.NoError(t, err)
	result, afterUpgrade := h.sendReissue(req)
	require.Equal(t, termv1.Status_STATUS_SUCCESS, result.Status, "the installed build rebuilds on the device's chain")
	require.Nil(t, afterUpgrade.Release, "and is the newest")
}

func TestRevokedBuildsAreToldWhatToInstallInstead(t *testing.T) {
	h, public, private := releaseHarness(t)
	h.createAccount("alice")
	identity := accountIdentity("alice", password, "pc-1")
	boot := h.mustSignIn(identity)
	newer := h.releaseBuild(private, "1.1.0", 2)

	_, _, err := services.NewVersionService(h.db).RevokeVersion(h.version.VersionID, h.now)
	require.NoError(t, err)
	req, err := boot.Session.Heartbeat(h.now)
	require.NoError(t, err)
	_, frame := h.server.Serve(context.Background(), source, bytes.NewReader(req.Frame))
	result, err := boot.Session.ReadHeartbeat(req, frame)
	require.NoError(t, err)
	require.Equal(t, termv1.Status_STATUS_VERSION_REVOKED, result.Status)
	requireRevokedOffer(t, result.Reject, newer, public)

	result, _ = h.signIn(h.wireVersion(), identity)
	require.Equal(t, termv1.Status_STATUS_VERSION_REVOKED, result.Status)
	requireRevokedOffer(t, result.Reject, newer, public)
}

// requireRevokedOffer checks the offer of an unsigned rejection: the build and its signed manifest,
// without the title and notes anyone on the path could rewrite.
func requireRevokedOffer(t *testing.T, reject *termv1.RejectPayload, newer *models.Version, public ed25519.PublicKey) {
	t.Helper()
	require.NotNil(t, reject)
	require.Equal(t, termclient.WireID(newer.VersionID), reject.GetLatestVersionId())
	require.Equal(t, "https://cdn.example.com/1.1.0.exe", reject.GetDownloadUrl())
	require.True(t, codesign.Verify(public, reject.GetManifest(), reject.GetManifestSig()))
}

func TestBuildsWithoutTheLineKeyAreOfferedNothing(t *testing.T) {
	h := newHarness(t, nil)
	h.createAccount("alice")
	public, private, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	_, _, err = services.NewVersionService(h.db).SetCodeSignKey(lineID, codesign.EncodePublicKey(public))
	require.NoError(t, err)
	h.releaseBuild(private, "1.1.0", 2)
	require.Nil(t, h.mustSignIn(accountIdentity("alice", password, "pc-1")).Release,
		"the harness build was published before the key, so it embeds none and cannot verify an offer")
}
