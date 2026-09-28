/******************************************************************************
 *  File: api/app_identifier_immutability_test.go
 *  Description: Unit tests for app_identifier_immutability module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-20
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
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

const (
	appIdentifierImmutabilityAppID   = "app-identifier-immutable"
	appIdentifierImmutabilityOwnerID = "identifier-owner"
)

type appIdentifierImmutabilityTestEnv struct {
	app   *models.App
	cache *apiCacheRecorder
	db    *gorm.DB
}

func setupAppIdentifierImmutabilityTest(t *testing.T) *appIdentifierImmutabilityTestEnv {
	t.Helper()

	oldGinMode := gin.Mode()
	gin.SetMode(gin.TestMode)

	oldDB := core.DB
	oldCache := core.Cache
	oldConfig := config.ConfigData
	oldSecretKey := kit.SecretKey
	oldLogger := kit.Logger
	oldSugaredLogger := kit.SugaredLogger
	var db *gorm.DB
	t.Cleanup(func() {
		if db != nil {
			sqlDB, err := db.DB()
			require.NoError(t, err)
			require.NoError(t, sqlDB.Close())
		}
		core.DB = oldDB
		core.Cache = oldCache
		config.ConfigData = oldConfig
		kit.SecretKey = oldSecretKey
		kit.Logger = oldLogger
		kit.SugaredLogger = oldSugaredLogger
		gin.SetMode(oldGinMode)
	})

	config.ConfigData = config.DefaultConfig()
	config.ConfigData.JWT.Secret = "0123456789abcdef0123456789abcdef"
	kit.SecretKey = []byte(config.ConfigData.JWT.Secret)
	require.NoError(t, kit.InitLogger("", "error", false))

	var err error
	db, err = gorm.Open(sqlite.Open(fmt.Sprintf("file:%s?mode=memory&cache=shared", t.Name())), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&models.App{},
		&models.ShopLink{},
		&models.EndUser{},
		&models.RedeemCode{},
		&models.Order{},
		&models.OperationLog{},
	))

	cache := &apiCacheRecorder{}
	core.DB = db
	core.Cache = cache

	shopKey := "identifier-shop"
	app := &models.App{
		AppID:            appIdentifierImmutabilityAppID,
		UserID:           appIdentifierImmutabilityOwnerID,
		Name:             "Identifier Immutability",
		Status:           "active",
		EncryptionMode:   "dynamic",
		ShopKey:          &shopKey,
		X25519PublicKey:  "old-x25519-public-key",
		X25519PrivateKey: "old-x25519-private-key",
	}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(app).Error)
	require.NoError(t, db.Create(&models.ShopLink{
		ID:         "identifier-shop-link",
		AppID:      app.AppID,
		OwnerType:  models.ShopLinkOwnerAdmin,
		OwnerID:    app.UserID,
		Sequence:   1,
		RawKey:     "identifier-raw-key",
		PublicCode: shopKey,
		Status:     models.ShopLinkStatusActive,
	}).Error)
	require.NoError(t, db.Create(&models.EndUser{
		EndUserID: "identifier-license-user",
		AppID:     app.AppID,
		Mode:      models.EndUserModeAccount,
		CreatedAt: time.Now(),
	}).Error)
	require.NoError(t, db.Create(&models.RedeemCode{
		RedeemCodeID: "identifier-card",
		PurchaseID:   "identifier-purchase",
		AppID:        app.AppID,
		CodeHash:     "identifier-card-hash",
		Kind:         models.RedeemCodeKindPaid,
		CreatedAt:    time.Now(),
		ExpiresAt:    time.Now().Add(time.Hour),
	}).Error)
	require.NoError(t, db.Create(&models.Order{
		OrderID:  "identifier-order",
		AppID:    app.AppID,
		OrderNo:  "IDENTIFIER-ORDER",
		UserID:   "identifier-license-user",
		Username: "identifier-user",
		Status:   models.OrderStatusPaid,
	}).Error)

	return &appIdentifierImmutabilityTestEnv{app: app, cache: cache, db: db}
}

func appIdentifierImmutabilityRouter() *gin.Engine {
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("user_id", appIdentifierImmutabilityOwnerID)
		c.Next()
	})
	router.POST("/api/v1/apps/:id/regenerate", RegenerateSecrets)
	return router
}

func TestRegenerateSecretsRejectsAppIDRotationWithoutSideEffects(t *testing.T) {
	env := setupAppIdentifierImmutabilityTest(t)

	resp := performJSONRequest(t, appIdentifierImmutabilityRouter(), http.MethodPost,
		"/api/v1/apps/"+env.app.AppID+"/regenerate", map[string]any{"type": "appid"}, nil)
	require.Equal(t, http.StatusBadRequest, resp.Code)

	var apps []models.App
	require.NoError(t, env.db.Session(&gorm.Session{SkipHooks: true}).Find(&apps).Error)
	require.Len(t, apps, 1)
	require.Equal(t, env.app.AppID, apps[0].AppID)

	var endUser models.EndUser
	require.NoError(t, env.db.First(&endUser, "end_user_id = ?", "identifier-license-user").Error)
	require.Equal(t, env.app.AppID, endUser.AppID)

	var card models.RedeemCode
	require.NoError(t, env.db.First(&card, "redeem_code_id = ?", "identifier-card").Error)
	require.Equal(t, env.app.AppID, card.AppID)

	var order models.Order
	require.NoError(t, env.db.First(&order, "order_id = ?", "identifier-order").Error)
	require.Equal(t, env.app.AppID, order.AppID)

	var shopLink models.ShopLink
	require.NoError(t, env.db.First(&shopLink, "id = ?", "identifier-shop-link").Error)
	require.Equal(t, env.app.AppID, shopLink.AppID)

	var operationLogCount int64
	require.NoError(t, env.db.Model(&models.OperationLog{}).
		Where("action = ? AND success = ?", "regenerate_secrets", true).
		Count(&operationLogCount).Error)
	require.Zero(t, operationLogCount)
	require.Empty(t, env.cache.deleted)
}

func TestRegenerateSecretsStillRotatesX25519Keys(t *testing.T) {
	env := setupAppIdentifierImmutabilityTest(t)

	resp := performJSONRequest(t, appIdentifierImmutabilityRouter(), http.MethodPost,
		"/api/v1/apps/"+env.app.AppID+"/regenerate", map[string]any{"type": "x25519"}, nil)
	require.Equal(t, http.StatusOK, resp.Code)

	var updatedApp models.App
	require.NoError(t, env.db.First(&updatedApp, "app_id = ?", env.app.AppID).Error)
	require.NotEmpty(t, updatedApp.X25519PublicKey)
	require.NotEqual(t, env.app.X25519PublicKey, updatedApp.X25519PublicKey)

	var operationLogCount int64
	require.NoError(t, env.db.Model(&models.OperationLog{}).
		Where("app_id = ? AND action = ? AND success = ?", env.app.AppID, "regenerate_secrets", true).
		Count(&operationLogCount).Error)
	require.Equal(t, int64(1), operationLogCount)
}

// apiCacheRecorder stands in for the shared cache and records the keys handlers delete.
type apiCacheRecorder struct {
	deleted []string
}

func (c *apiCacheRecorder) Get(string) (string, error) {
	return "", errors.New("cache miss")
}

func (c *apiCacheRecorder) Set(string, string, time.Duration) error {
	return nil
}

func (c *apiCacheRecorder) Delete(key string) error {
	c.deleted = append(c.deleted, key)
	return nil
}
