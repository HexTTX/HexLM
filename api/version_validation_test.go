/******************************************************************************
 *  File: api/version_validation_test.go
 *  Description: Unit tests for version_validation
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
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestVersionValidationUsesOneContractAcrossCreateAndUpdateFields(t *testing.T) {
	for _, version := range []string{"1.2.3", "release-2026.08", "v1_0"} {
		require.True(t, isSafeVersionUploadVersion(version), version)
	}
	for _, version := range []string{"", "-1.0.0", "1/2/3", "release with spaces"} {
		require.False(t, isSafeVersionUploadVersion(version), version)
	}

	for _, platform := range []string{"all", "windows", "macos", "linux", "android", "ios"} {
		require.True(t, isAllowedVersionUploadPlatform(platform), platform)
	}
	for _, platform := range []string{"windwos", "web", "Windows"} {
		require.False(t, isAllowedVersionUploadPlatform(platform), platform)
	}

	require.True(t, isAllowedVersionStatus("active"))
	require.True(t, isAllowedVersionStatus("inactive"))
	require.False(t, isAllowedVersionStatus("published"))
}

func TestBuildVersionUpdatesPreservesFieldsAndRejectsInvalidEnums(t *testing.T) {
	title := "New title"
	platform := "linux"
	forceUpdate := true
	status := "inactive"
	fileSize := int64(1024)
	updatedAt := time.Date(2026, time.August, 24, 12, 0, 0, 0, time.UTC)

	updates, message := buildVersionUpdates(UpdateVersionRequest{
		Title:       &title,
		Platform:    &platform,
		ForceUpdate: &forceUpdate,
		FileSize:    &fileSize,
		Status:      &status,
	}, updatedAt)

	require.Empty(t, message)
	require.Equal(t, updatedAt, updates["updated_at"])
	require.Equal(t, title, updates["title"])
	require.Equal(t, platform, updates["platform"])
	require.Equal(t, forceUpdate, updates["force_update"])
	require.Equal(t, fileSize, updates["file_size"])
	require.Equal(t, status, updates["status"])

	invalidPlatform := "web"
	_, message = buildVersionUpdates(UpdateVersionRequest{Platform: &invalidPlatform}, updatedAt)
	require.Equal(t, versionUploadPlatformInvalidMessage, message)

	invalidStatus := "published"
	_, message = buildVersionUpdates(UpdateVersionRequest{Status: &invalidStatus}, updatedAt)
	require.Equal(t, "状态参数无效", message)
}
