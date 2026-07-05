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
