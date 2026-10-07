package api

import (
	"testing"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// agentPortalCardsTestEnv is one active agent authorized on one agent-enabled line, shared by the
// agent portal handler tests.
type agentPortalCardsTestEnv struct {
	agent models.Agent
	app   models.App
	db    *gorm.DB
}

func setupAgentPortalCardsTestEnv(t *testing.T) *agentPortalCardsTestEnv {
	t.Helper()

	gin.SetMode(gin.TestMode)
	require.NoError(t, kit.InitLogger("", "error", false))

	oldDB := core.DB
	t.Cleanup(func() {
		if core.DB != nil {
			if sqlDB, err := core.DB.DB(); err == nil {
				require.NoError(t, sqlDB.Close())
			}
		}
		core.DB = oldDB
	})

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.Agent{}, &models.App{}, &models.Purchase{}, &models.WebhookConfig{}, &models.WebhookDelivery{}, &models.LevelPolicy{}, &models.LevelCredit{}, &models.LevelTrial{}, &models.LevelLedger{}, &models.ActiveDay{}, &models.InviteReward{}, &models.Appeal{}, &models.RedeemCode{}))
	core.DB = db

	app := models.App{
		AppID:        "app-agent-card-test",
		UserID:       "owner-agent-card-test",
		Name:         "Agent Card Test App",
		Status:       "active",
		AgentEnabled: true,
	}
	require.NoError(t, db.Session(&gorm.Session{SkipHooks: true}).Create(&app).Error)

	agent := models.Agent{
		AgentID:        "agent-card-test",
		UserID:         app.UserID,
		Name:           "Agent Card Test",
		Status:         models.AgentStatusActive,
		AuthorizedApps: models.StringArray{app.AppID},
	}
	require.NoError(t, db.Create(&agent).Error)

	return &agentPortalCardsTestEnv{agent: agent, app: app, db: db}
}
