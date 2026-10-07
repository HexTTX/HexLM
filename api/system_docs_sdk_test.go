/******************************************************************************
 *  File: api/system_docs_sdk_test.go
 *  Description: Unit tests for system_docs_sdk
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-24
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"testing"

	"github.com/HexTTX/HexLM/sdk/go/hexlm"
	"github.com/stretchr/testify/require"
)

func TestSDKDownloadPrefersTheLocalArchiveThenTheGitHubRelease(t *testing.T) {
	directory := t.TempDir()
	archive := directory + "/archive.zip"
	require.NoError(t, os.WriteFile(archive, make([]byte, 3<<20), 0o600))
	release := sdkRepositoryURL + "/releases/download/v" + Version + "/hexlm-sdk-cpp-" + sdkVersion + ".zip"

	url, size, err := sdkDownload("cpp", func(string) (os.FileInfo, error) { return os.Stat(archive) })
	require.NoError(t, err)
	require.Equal(t, "/downloads/sdk/hexlm-sdk-cpp-"+sdkVersion+".zip", url)
	require.Equal(t, "3.0 MB", size)

	// Nothing on this server, or a directory where the file should be: the release of this
	// server's version carries the archive, and its size is not known here.
	for _, stat := range []sdkAssetStatFunc{
		func(string) (os.FileInfo, error) { return nil, os.ErrNotExist },
		func(string) (os.FileInfo, error) { return os.Stat(directory) },
	} {
		url, size, err = sdkDownload("cpp", stat)
		require.NoError(t, err)
		require.Equal(t, release, url)
		require.Empty(t, size)
	}

	// A disk that cannot be read is an error, not a silent switch to GitHub.
	broken := errors.New("asset mount unavailable")
	_, _, err = sdkDownload("cpp", func(string) (os.FileInfo, error) { return nil, broken })
	require.ErrorIs(t, err, broken)
}

// The page names the archives by the SDK version; it must be the version the SDKs carry, or
// every download link points at a file the release does not have.
func TestSDKPageVersionIsTheVersionTheSDKsShip(t *testing.T) {
	require.Equal(t, hexlm.Version, sdkVersion)
}

func TestSDKCardsOpenTheGuideExampleOfTheirLanguage(t *testing.T) {
	response := invokeJSONHandler(t, GetSdkDocs, http.MethodGet, "/api/v1/docs/sdk", nil, nil)
	require.Equal(t, http.StatusOK, response.Code)

	var body struct {
		SDKList []struct {
			ID          string `json:"id"`
			DocURL      string `json:"doc_url"`
			DownloadURL string `json:"download_url"`
		} `json:"sdk_list"`
	}
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &body))
	examples := map[string]bool{}
	for _, example := range guideExamples {
		examples[example.id] = true
	}
	require.Len(t, body.SDKList, len(guideExamples), "every SDK has one guide example and no more")
	for _, sdk := range body.SDKList {
		require.True(t, examples[sdk.ID], "the guide has no example for %s", sdk.ID)
		require.Equal(t, "/docs/guide?lang="+sdk.ID, sdk.DocURL)
		require.NotEmpty(t, sdk.DownloadURL, "%s has nowhere to download from", sdk.ID)
	}
}
