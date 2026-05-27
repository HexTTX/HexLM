package services

import (
	"testing"
	"time"

	"hexmlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupSecurityCenterServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.SystemConfig{}, &models.OperationLog{}))
	return db
}

func TestSecurityCenterServiceSaveConfigCreatesConfig(t *testing.T) {
	db := setupSecurityCenterServiceTestDB(t)
	service := NewSecurityCenterService(db)
	now := time.Date(2026, 5, 14, 10, 0, 0, 0, time.UTC)

	err := service.SaveConfig(models.ConfigLoginCaptchaEnabled, "true", now)
	require.NoError(t, err)

	var cfg models.SystemConfig
	require.NoError(t, db.Where("key = ?", models.ConfigLoginCaptchaEnabled).First(&cfg).Error)
	require.Equal(t, "true", cfg.Value)
	require.Equal(t, "security", cfg.Category)
	require.False(t, cfg.Encrypted)
	require.Equal(t, now, cfg.UpdatedAt)
}

func TestSecurityCenterServiceSaveConfigUpdatesExistingKey(t *testing.T) {
	db := setupSecurityCenterServiceTestDB(t)
	service := NewSecurityCenterService(db)
	require.NoError(t, db.Create(&models.SystemConfig{
		ID:        "cfg-existing",
		Key:       models.ConfigLoginCaptchaComplexity,
		Value:     "low",
		Category:  "security",
		Encrypted: false,
	}).Error)
	now := time.Date(2026, 5, 14, 11, 0, 0, 0, time.UTC)

	err := service.SaveConfig(models.ConfigLoginCaptchaComplexity, "high", now)
	require.NoError(t, err)

	var cfg models.SystemConfig
	require.NoError(t, db.Where("key = ?", models.ConfigLoginCaptchaComplexity).First(&cfg).Error)
	require.Equal(t, "cfg-existing", cfg.ID)
	require.Equal(t, "high", cfg.Value)
	require.Equal(t, now, cfg.UpdatedAt)
}

func TestSecurityCenterServiceSaveConfigs(t *testing.T) {
	db := setupSecurityCenterServiceTestDB(t)
	service := NewSecurityCenterService(db)
	now := time.Date(2026, 5, 14, 12, 0, 0, 0, time.UTC)

	err := service.SaveConfigs([]SecurityCenterConfigInput{
		{Key: models.ConfigChallengeScenes, Value: "login,reset"},
		{Key: models.ConfigLoginCaptchaLockEnabled, Value: "true"},
	}, now)
	require.NoError(t, err)

	var count int64
	require.NoError(t, db.Model(&models.SystemConfig{}).Where("category = ?", "security").Count(&count).Error)
	require.Equal(t, int64(2), count)
}

func TestSecurityCenterServiceCreateJWTActionLog(t *testing.T) {
	db := setupSecurityCenterServiceTestDB(t)
	service := NewSecurityCenterService(db)

	err := service.CreateJWTActionLog(JWTActionLogInput{
		UserID:    "admin-1",
		Action:    "rotate",
		Version:   2,
		IP:        "127.0.0.1",
		UserAgent: "test-agent",
	})
	require.NoError(t, err)

	var log models.OperationLog
	require.NoError(t, db.Where("module = ? AND action = ?", "security_center", "rotate").First(&log).Error)
	require.NotEmpty(t, log.LogID)
	require.Equal(t, "admin-1", log.UserID)
	require.Equal(t, "jwt", log.TargetID)
	require.Equal(t, "jwt_version=2", log.Detail)
	require.True(t, log.Success)
}
