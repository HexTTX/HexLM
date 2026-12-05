package services

import (
	"errors"
	"sync"
	"time"

	"hexlm/database/core"
	"hexlm/database/models"

	"gorm.io/gorm"
)

const (
	lineRightsCacheTTL        = 30 * time.Second
	lineRightsCacheMaxEntries = 512
)

type lineRightsConfig struct {
	features    *lineFeatures
	levelPolicy *models.LevelPolicy
	expiresAt   time.Time
}

var (
	lineRightsCacheMu sync.RWMutex
	lineRightsCache   = map[string]*lineRightsConfig{}
)

// InvalidateLineRightsCache clears cached line edition/tier/level settings for appID, or all
// entries when appID is empty.
func InvalidateLineRightsCache(appID string) {
	lineRightsCacheMu.Lock()
	defer lineRightsCacheMu.Unlock()
	if appID == "" {
		clear(lineRightsCache)
		return
	}
	delete(lineRightsCache, appID)
}

func isActiveRuntimeDB(db *gorm.DB) bool {
	active := core.ActiveDB()
	if db == nil || active == nil || db.Config == nil || active.Config == nil {
		return false
	}
	return db.Config.ConnPool == active.Config.ConnPool
}

// cachedLineBaseFeatures returns cached main-line feature codes for the active runtime DB when
// already warm, avoiding unnecessary queries on enterprise rights checks without requiring tables
// other than edition_bases on minimal test databases.
func cachedLineBaseFeatures(db *gorm.DB, appID string) ([]string, bool) {
	if !isActiveRuntimeDB(db) {
		return nil, false
	}
	now := time.Now()
	lineRightsCacheMu.RLock()
	cached := lineRightsCache[appID]
	lineRightsCacheMu.RUnlock()
	if cached == nil || !now.Before(cached.expiresAt) || cached.features == nil {
		return nil, false
	}
	return cached.features.base, true
}

// loadLineRightsConfig reads the low-frequency rights configuration of a line (edition base,
// editions, tier bundles, and optional level policy). For the active runtime DB it caches the
// result briefly with write-through invalidation on every configuration save.
func loadLineRightsConfig(db *gorm.DB, appID string) (*lineRightsConfig, error) {
	useCache := isActiveRuntimeDB(db)
	if useCache {
		now := time.Now()
		lineRightsCacheMu.RLock()
		cached := lineRightsCache[appID]
		lineRightsCacheMu.RUnlock()
		if cached != nil && now.Before(cached.expiresAt) {
			return cached, nil
		}
	}

	features, err := loadLineFeatures(db, appID)
	if err != nil {
		return nil, err
	}
	var policy models.LevelPolicy
	var policyPtr *models.LevelPolicy
	err = db.Where("app_id = ?", appID).Take(&policy).Error
	switch {
	case err == nil:
		policyPtr = &policy
	case !errors.Is(err, gorm.ErrRecordNotFound):
		return nil, err
	}

	cfg := &lineRightsConfig{
		features:    features,
		levelPolicy: policyPtr,
		expiresAt:   time.Now().Add(lineRightsCacheTTL),
	}
	if useCache {
		lineRightsCacheMu.Lock()
		if len(lineRightsCache) >= lineRightsCacheMaxEntries {
			clear(lineRightsCache)
		}
		lineRightsCache[appID] = cfg
		lineRightsCacheMu.Unlock()
	}
	return cfg, nil
}
