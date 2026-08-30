/******************************************************************************
 *  File: api/license_user_ip_metadata_test.go
 *  Description: Unit tests for license_user_ip_metadata module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-08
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

func TestLicenseUserListItemIncludesLastLoginIPMetadata(t *testing.T) {
	item := licenseUserToListItem(models.LicenseUser{
		UserID:      "user-list-ip",
		LastLoginIP: "127.0.0.1",
	})

	require.Equal(t, "127.0.0.1", item.LastLoginIP)
	require.Equal(t, "内网地址", item.LastLoginLocation)
	require.Empty(t, item.LastLoginCarrier)
}
