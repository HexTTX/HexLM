/******************************************************************************
 *  File: database/core/install_test.go
 *  Description: Unit tests for install
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-25
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package core

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"hexlm/config"

	"github.com/stretchr/testify/require"
)

func TestInstallMarkersAreDurableAndIdempotent(t *testing.T) {
	previousConfigPath := config.ConfigPath
	previousInstalled := IsRuntimeInstalled()
	t.Cleanup(func() {
		config.ConfigPath = previousConfigPath
		SetRuntimeInstalled(previousInstalled)
	})

	config.ConfigPath = filepath.Join(t.TempDir(), "config.yaml")
	SetRuntimeInstalled(false)

	require.NoError(t, CreateInstallPending())
	firstPending, err := os.ReadFile(getInstallPendingPath())
	require.NoError(t, err)
	require.NotEmpty(t, firstPending)
	_, err = time.Parse(time.RFC3339, string(firstPending))
	require.NoError(t, err)
	require.NoError(t, CreateInstallPending())
	secondPending, err := os.ReadFile(getInstallPendingPath())
	require.NoError(t, err)
	require.Equal(t, firstPending, secondPending)

	require.NoError(t, CreateInstallLock())
	firstLock, err := os.ReadFile(getInstallLockPath())
	require.NoError(t, err)
	require.NotEmpty(t, firstLock)
	_, err = time.Parse(time.RFC3339, string(firstLock))
	require.NoError(t, err)
	require.NoError(t, CreateInstallLock())
	secondLock, err := os.ReadFile(getInstallLockPath())
	require.NoError(t, err)
	require.Equal(t, firstLock, secondLock)
}

func TestInstallMarkersPrioritizeDurableRecoveryState(t *testing.T) {
	previousConfigPath := config.ConfigPath
	previousInstalled := IsRuntimeInstalled()
	t.Cleanup(func() {
		config.ConfigPath = previousConfigPath
		SetRuntimeInstalled(previousInstalled)
	})

	config.ConfigPath = filepath.Join(t.TempDir(), "config.yaml")
	SetRuntimeInstalled(true)
	require.NoError(t, CreateInstallPending())

	installed, reason := DetectInstallStatus()
	require.False(t, installed)
	require.Contains(t, reason, "安装未完成")

	require.NoError(t, CreateInstallLock())
	SetRuntimeInstalled(false)
	installed, reason = DetectInstallStatus()
	require.True(t, installed)
	require.Equal(t, "ok", reason)
}

func TestInvalidInstallLockNeverSignalsCompletion(t *testing.T) {
	previousConfigPath := config.ConfigPath
	previousConfigExists := config.ConfigFileExists
	previousInstalled := IsRuntimeInstalled()
	t.Cleanup(func() {
		config.ConfigPath = previousConfigPath
		config.ConfigFileExists = previousConfigExists
		SetRuntimeInstalled(previousInstalled)
	})

	config.ConfigPath = filepath.Join(t.TempDir(), "config.yaml")
	config.ConfigFileExists = false
	SetRuntimeInstalled(false)
	require.NoError(t, os.MkdirAll(filepath.Dir(getInstallLockPath()), 0750))
	require.NoError(t, os.WriteFile(getInstallLockPath(), nil, 0600))

	require.False(t, HasInstallLock())
	installed, _ := DetectInstallStatus()
	require.False(t, installed)
	require.Error(t, CreateInstallLock())
}

func TestCreateInstallMarkerRetriesAfterDirectoryFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "blocked", "install.pending")
	blockedParent := filepath.Dir(path)
	require.NoError(t, os.WriteFile(blockedParent, []byte("not a directory"), 0600))

	require.Error(t, createInstallMarker(path))
	require.NoError(t, os.Remove(blockedParent))
	require.NoError(t, createInstallMarker(path))

	contents, err := os.ReadFile(path)
	require.NoError(t, err)
	_, err = time.Parse(time.RFC3339, string(contents))
	require.NoError(t, err)
}

func TestCreateInstallMarkerHandlesConcurrentWriters(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data", "install.pending")

	const writers = 16
	errs := make(chan error, writers)
	var wg sync.WaitGroup
	for range writers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- createInstallMarker(path)
		}()
	}
	wg.Wait()
	close(errs)

	for err := range errs {
		require.NoError(t, err)
	}
	contents, err := os.ReadFile(path)
	require.NoError(t, err)
	_, err = time.Parse(time.RFC3339, string(contents))
	require.NoError(t, err)

	temporaryFiles, err := filepath.Glob(filepath.Join(filepath.Dir(path), ".install-marker-*.tmp"))
	require.NoError(t, err)
	require.Empty(t, temporaryFiles)
}
