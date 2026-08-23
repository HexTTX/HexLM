package api

import (
	"testing"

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
