package core

import (
	"testing"

	"hexmlm/config"
	"hexmlm/database/models"
	"hexmlm/internal/kit"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

func TestSeedAdminUserSkipsWeakDefaultWhenAdminConfigMissing(t *testing.T) {
	oldDB := DB
	oldConfig := config.ConfigData
	oldLogger := kit.Logger
	defer func() {
		DB = oldDB
		config.ConfigData = oldConfig
		kit.Logger = oldLogger
		if oldLogger != nil {
			kit.SugaredLogger = oldLogger.Sugar()
		}
	}()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.User{}))

	DB = db
	cfg := config.DefaultConfig()
	cfg.Admin = config.AdminConfig{}
	config.ConfigData = cfg
	kit.Logger = zap.NewNop()
	kit.SugaredLogger = kit.Logger.Sugar()

	seedAdminUser()

	var count int64
	require.NoError(t, db.Model(&models.User{}).Count(&count).Error)
	require.Zero(t, count)
}
