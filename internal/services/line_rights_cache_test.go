package services

import (
	"testing"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestLineRightsCacheServesActiveDBAndInvalidatesOnWrite(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.EditionBase{}, &models.Edition{}, &models.TierFeatureMap{}, &models.LevelPolicy{}))

	previousDB := core.ActiveDB()
	core.SetActiveDB(db)
	InvalidateLineRightsCache("")
	t.Cleanup(func() {
		InvalidateLineRightsCache("")
		core.SetActiveDB(previousDB)
	})

	require.NoError(t, db.Create(&models.EditionBase{AppID: "line-cache", FeatCodes: "basic"}).Error)
	cfg1, err := loadLineRightsConfig(db, "line-cache")
	require.NoError(t, err)
	require.Equal(t, []string{"basic"}, cfg1.features.base)
	require.Nil(t, cfg1.levelPolicy)

	// Second call hits the process-local cache without re-querying the DB.
	cfg2, err := loadLineRightsConfig(db, "line-cache")
	require.NoError(t, err)
	require.Same(t, cfg1, cfg2)

	// Saving the level policy invalidates the cached bundle immediately.
	_, err = NewLinePolicyService(db).SaveLevelPolicy(DefaultLevelPolicy("line-cache"))
	require.NoError(t, err)
	cfg3, err := loadLineRightsConfig(db, "line-cache")
	require.NoError(t, err)
	require.NotSame(t, cfg1, cfg3)
	require.NotNil(t, cfg3.levelPolicy)

	// Expired entries refresh automatically.
	lineRightsCacheMu.Lock()
	lineRightsCache["line-cache"].expiresAt = time.Now().Add(-time.Second)
	lineRightsCacheMu.Unlock()
	cfg4, err := loadLineRightsConfig(db, "line-cache")
	require.NoError(t, err)
	require.NotSame(t, cfg3, cfg4)
}
