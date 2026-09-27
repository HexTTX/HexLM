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
	"errors"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSDKDownloadURLDistinguishesMissingAndStatErrors(t *testing.T) {
	directory := t.TempDir()
	existingPath := directory + "/published.zip"
	require.NoError(t, os.WriteFile(existingPath, []byte("sdk"), 0o600))

	url, err := sdkDownloadURL("/downloads/sdk/published.zip", func(string) (os.FileInfo, error) {
		return os.Stat(existingPath)
	})
	require.NoError(t, err)
	require.Equal(t, "/downloads/sdk/published.zip", url)

	url, err = sdkDownloadURL("/downloads/sdk/missing.zip", func(string) (os.FileInfo, error) {
		return nil, os.ErrNotExist
	})
	require.NoError(t, err)
	require.Empty(t, url)

	statErr := errors.New("asset mount unavailable")
	url, err = sdkDownloadURL("/downloads/sdk/broken.zip", func(string) (os.FileInfo, error) {
		return nil, statErr
	})
	require.Error(t, err)
	require.ErrorIs(t, err, statErr)
	require.Empty(t, url)
}

func TestSDKDownloadURLRejectsDirectories(t *testing.T) {
	directory := t.TempDir()

	url, err := sdkDownloadURL("/downloads/sdk", func(string) (os.FileInfo, error) {
		return os.Stat(directory)
	})
	require.NoError(t, err)
	require.Empty(t, url)
}
