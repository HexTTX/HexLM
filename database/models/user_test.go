/******************************************************************************
 *  File: database/models/user_test.go
 *  Description: Unit tests for user module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-06
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package models

import (
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestUserBeforeCreateInitializesAvatarMetadata(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&User{}))

	user := User{
		Username:     "admin",
		Email:        "admin@example.test",
		PasswordHash: "hash",
		Role:         UserRoleAdmin,
	}

	require.NoError(t, db.Create(&user).Error)

	require.NotEmpty(t, user.UserID)
	require.Equal(t, user.UserID, user.AvatarSeed)
	require.NotEmpty(t, user.AvatarColor)
	require.Equal(t, "A", user.AvatarInitials)
}

func TestUserBeforeCreateInitializesAccountManagementDefaults(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&User{}))

	user := User{
		UserID:       "admin-defaults",
		Username:     "admin",
		Email:        "admin@example.test",
		PasswordHash: "hash",
		Role:         UserRoleAdmin,
	}

	require.NoError(t, db.Create(&user).Error)

	require.Equal(t, "系统管理员", user.DisplayName)
	require.Equal(t, AdminAccountStatusEnabled, user.Status)
	require.Equal(t, AdminAccountEmailStateVerified, user.EmailState)
	require.Equal(t, "无", user.LockedReason)
	require.False(t, user.ForcePasswordChange)
	require.Zero(t, user.FailedLoginCount)
}

func TestEnsureAccountManagementMetadataPreservesExistingValues(t *testing.T) {
	user := User{
		UserID:              "user-custom",
		Username:            "custom",
		Email:               "",
		DisplayName:         "Custom Display",
		Status:              AdminAccountStatusLocked,
		EmailState:          AdminAccountEmailStatePending,
		Note:                "keep note",
		ForcePasswordChange: true,
		FailedLoginCount:    3,
		LockedReason:        "manual lock",
		LastLoginIP:         "127.0.0.1",
		LastFailedLoginIP:   "10.0.0.1",
		PasswordChangedAt:   nil,
		LastFailedLoginAt:   nil,
		LockedAt:            nil,
		PasswordHash:        "hash",
		Role:                UserRoleAdmin,
		AvatarSeed:          "seed",
		AvatarColor:         "#111111",
		AvatarInitials:      "C",
	}

	user.EnsureAccountManagementMetadata()

	require.Equal(t, "Custom Display", user.DisplayName)
	require.Equal(t, AdminAccountStatusLocked, user.Status)
	require.Equal(t, AdminAccountEmailStatePending, user.EmailState)
	require.Equal(t, "keep note", user.Note)
	require.True(t, user.ForcePasswordChange)
	require.Equal(t, 3, user.FailedLoginCount)
	require.Equal(t, "manual lock", user.LockedReason)
	require.Equal(t, "127.0.0.1", user.LastLoginIP)
	require.Equal(t, "10.0.0.1", user.LastFailedLoginIP)
}

func TestEmailStateAfterEmailChangeRequiresVerification(t *testing.T) {
	require.Equal(t, AdminAccountEmailStatePending, EmailStateAfterEmailChange("new@example.test"))
	require.Equal(t, AdminAccountEmailStateMissing, EmailStateAfterEmailChange("  "))
}

func TestAdminAccountRoleHelpers(t *testing.T) {
	require.True(t, IsLoginCapableAdminRole(UserRoleAdmin))
	require.True(t, IsLoginCapableAdminRole(UserRoleSuperAdmin))
	require.True(t, IsLoginCapableAdminRole(UserRoleAuditor))
	require.True(t, IsLoginCapableAdminRole(UserRoleReadonlyOps))
	require.False(t, IsLoginCapableAdminRole(UserRoleAgent))
	require.False(t, IsLoginCapableAdminRole(UserRoleOrgAdmin))

	require.True(t, IsValidAdminAccountRole(UserRoleSuperAdmin))
	require.True(t, IsValidAdminAccountRole(UserRoleAuditor))
	require.False(t, IsValidAdminAccountRole("owner"))
}

func TestEnsureAvatarMetadataPreservesExistingValues(t *testing.T) {
	user := User{
		UserID:         "user-1",
		Username:       "owner",
		AvatarSeed:     "custom-seed",
		AvatarColor:    "#111111",
		AvatarInitials: "HZ",
	}

	user.EnsureAvatarMetadata()

	require.Equal(t, "custom-seed", user.AvatarSeed)
	require.Equal(t, "#111111", user.AvatarColor)
	require.Equal(t, "HZ", user.AvatarInitials)
}

func TestGenerateUserAvatarInitialsSupportsUnicode(t *testing.T) {
	require.Equal(t, "H", GenerateUserAvatarInitials("hexon"))
	require.Equal(t, "管", GenerateUserAvatarInitials("管理员"))
	require.Equal(t, "?", GenerateUserAvatarInitials("   "))
}
