package api

import (
	"testing"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func TestLicenseUserDTOIncludesLastLoginIPMetadata(t *testing.T) {
	dto := licenseUserToDTO(models.LicenseUser{
		UserID:      "user-ip",
		AppID:       "app-ip",
		Username:    "ip_user",
		LastLoginIP: "127.0.0.1",
	})

	require.Equal(t, "127.0.0.1", dto["last_login_ip"])
	require.Equal(t, "内网地址", dto["last_login_location"])
	require.Empty(t, dto["last_login_carrier"])
}
