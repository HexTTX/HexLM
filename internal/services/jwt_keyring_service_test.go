package services

import (
	"path/filepath"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupJWTKeyringTest(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	require.NoError(t, db.AutoMigrate(&models.JWTKeyring{}))

	previousData, previousPath, previousKey := config.ConfigData, config.ConfigPath, kit.GetSecretKey()
	t.Cleanup(func() {
		config.ConfigData, config.ConfigPath = previousData, previousPath
		kit.SetSecretKeyBytes(previousKey)
	})
	cfg := config.DefaultConfig()
	cfg.JWT.Secret = "0123456789abcdef0123456789abcdef"
	cfg.JWT.Version = 3
	config.ConfigData = cfg
	config.ConfigPath = filepath.Join(t.TempDir(), "config.yaml")
	require.NoError(t, config.SaveFullConfig(config.ConfigPath))
	require.NoError(t, kit.ValidateSecretKey())
	return db
}

func TestJWTKeyringCarriesARotationToTheOtherInstances(t *testing.T) {
	db := setupJWTKeyringTest(t)
	keyring := NewJWTKeyringService(db)
	original := config.GetJWTSecret()

	// The first instance up writes what it has.
	require.NoError(t, keyring.Sync())
	var row models.JWTKeyring
	require.NoError(t, db.Take(&row).Error)
	require.Equal(t, 3, row.Version)
	require.NotContains(t, row.Secret, original, "the secret is sealed")

	version, err := keyring.Rotate(false)
	require.NoError(t, err)
	require.Equal(t, 4, version)
	rotated := config.GetJWTSecret()
	require.NotEqual(t, original, rotated)
	require.Equal(t, []byte(rotated), kit.GetSecretKey(), "this instance signs with it at once")

	// Another instance still on the old secret adopts the new one at its next check.
	require.NoError(t, config.AdoptJWT(original, 3))
	require.NoError(t, keyring.Sync())
	require.Equal(t, 4, config.GetJWTVersion())
	require.Equal(t, rotated, config.GetJWTSecret())

	// Signing everyone out moves the version on and keeps the secret.
	version, err = keyring.Rotate(true)
	require.NoError(t, err)
	require.Equal(t, 5, version)
	require.Equal(t, rotated, config.GetJWTSecret())

	// An operator who raised the version in the file wins it back into the row.
	require.NoError(t, config.AdoptJWT(rotated, 9))
	require.NoError(t, keyring.Sync())
	require.NoError(t, db.Take(&row).Error)
	require.Equal(t, 9, row.Version)
	require.WithinDuration(t, time.Now(), row.UpdatedAt, time.Minute)
}
