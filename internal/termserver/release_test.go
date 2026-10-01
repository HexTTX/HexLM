package termserver_test

import (
	"testing"

	"hexlm/internal/termserver"
	termv1 "hexlm/proto/hexlm/term/v1"

	"github.com/stretchr/testify/require"
)

func TestRevokedPayloadLeavesTheUnsignedWordsBehind(t *testing.T) {
	require.Nil(t, termserver.RevokedPayload(nil))
	require.Nil(t, termserver.RevokedPayload(&termv1.ReleaseOffer{}), "an empty offer is no offer")

	payload := termserver.RevokedPayload(&termv1.ReleaseOffer{
		LatestVersionId: "vr8kQm2xTz", DownloadUrl: "https://cdn.example.com/a.exe",
		Manifest: []byte("manifest"), ManifestSig: []byte("signature"),
		LatestTitle: "Title", LatestNotes: "Notes",
	})
	require.Equal(t, &termv1.RejectPayload{
		LatestVersionId: "vr8kQm2xTz", DownloadUrl: "https://cdn.example.com/a.exe",
		Manifest: []byte("manifest"), ManifestSig: []byte("signature"),
	}, payload)
}
