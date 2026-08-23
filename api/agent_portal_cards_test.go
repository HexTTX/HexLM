/******************************************************************************
 *  File: api/agent_portal_cards_test.go
 *  Description: Unit tests for agent_portal_cards module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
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
	"context"
	"net/http"
	"testing"

	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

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
	require.NoError(t, db.AutoMigrate(&models.Agent{}, &models.App{}, &models.Card{}, &models.AgentAuditRecord{}, &models.BalanceLog{}, &models.LicenseUser{}, &models.SupplyOrder{}))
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
		Balance:        0,
		AuthorizedApps: models.StringArray{app.AppID},
	}
	require.NoError(t, db.Create(&agent).Error)

	return &agentPortalCardsTestEnv{agent: agent, app: app, db: db}
}

func invokeAgentCardHandler(t *testing.T, env *agentPortalCardsTestEnv, handler gin.HandlerFunc, body map[string]any) map[string]any {
	t.Helper()

	resp := invokeJSONHandler(t, handler, http.MethodPost, "/agent/cards", body, func(c *gin.Context, _ *http.Request) {
		c.Set("agent", &env.agent)
	})
	require.Equal(t, http.StatusForbidden, resp.Code)
	return decodeJSONBody(t, resp)
}

func TestCreateAgentCardRejectsDirectCreation(t *testing.T) {
	env := setupAgentPortalCardsTestEnv(t)

	body := invokeAgentCardHandler(t, env, CreateAgentCard, map[string]any{
		"app_id":       env.app.AppID,
		"code":         "AGENT-ZERO-BALANCE",
		"type":         "month",
		"usage_type":   models.CardUsageRecharge,
		"time_value":   43200,
		"points_value": 0,
	})

	assert.Equal(t, agentDirectCardCreationDisabledMessage, body["error"])

	var cardCount int64
	require.NoError(t, env.db.Model(&models.Card{}).Where("agent_id = ?", env.agent.AgentID).Count(&cardCount).Error)
	assert.Equal(t, int64(0), cardCount)

	var agent models.Agent
	require.NoError(t, env.db.Where("agent_id = ?", env.agent.AgentID).First(&agent).Error)
	assert.Equal(t, 0.0, agent.Balance)

	var balanceLogCount int64
	require.NoError(t, env.db.Model(&models.BalanceLog{}).Where("license_user_id = ?", env.agent.AgentID).Count(&balanceLogCount).Error)
	assert.Equal(t, int64(0), balanceLogCount)
}

func TestBatchCreateAgentCardsRejectsDirectCreation(t *testing.T) {
	env := setupAgentPortalCardsTestEnv(t)

	body := invokeAgentCardHandler(t, env, BatchCreateAgentCards, map[string]any{
		"app_id":         env.app.AppID,
		"type":           "month",
		"usage_type":     models.CardUsageRecharge,
		"time_value":     43200,
		"points_value":   0,
		"prefix":         "AGT",
		"generate_count": 2,
	})

	assert.Equal(t, agentDirectCardCreationDisabledMessage, body["error"])

	var cardCount int64
	require.NoError(t, env.db.Model(&models.Card{}).Where("agent_id = ? AND app_id = ?", env.agent.AgentID, env.app.AppID).Count(&cardCount).Error)
	assert.Equal(t, int64(0), cardCount)

	var agent models.Agent
	require.NoError(t, env.db.Where("agent_id = ?", env.agent.AgentID).First(&agent).Error)
	assert.Equal(t, 0.0, agent.Balance)

	var balanceLogCount int64
	require.NoError(t, env.db.Model(&models.BalanceLog{}).Where("license_user_id = ?", env.agent.AgentID).Count(&balanceLogCount).Error)
	assert.Equal(t, int64(0), balanceLogCount)
}

func TestDeleteAgentCardDoesNotPersistAfterRequestCancellation(t *testing.T) {
	env := setupAgentPortalCardsTestEnv(t)
	card := models.Card{CardID: "card-cancelled-delete", AppID: env.app.AppID, AgentID: env.agent.AgentID, Code: "CARD-CANCELLED-DELETE", Type: "month", Status: models.CardStatusUnused}
	require.NoError(t, env.db.Create(&card).Error)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	response := invokeJSONHandler(t, DeleteAgentCard, http.MethodDelete, "/agent/cards/"+card.CardID, nil, func(c *gin.Context, req *http.Request) {
		c.Set("agent", &env.agent)
		c.Params = gin.Params{{Key: "id", Value: card.CardID}}
		c.Request = req.WithContext(ctx)
	})

	require.Equal(t, http.StatusInternalServerError, response.Code)
	var count int64
	require.NoError(t, env.db.Model(&models.Card{}).Where("card_id = ?", card.CardID).Count(&count).Error)
	require.Equal(t, int64(1), count)
}

func TestUpdateAgentCardStatusRejectsTerminalCardReactivation(t *testing.T) {
	env := setupAgentPortalCardsTestEnv(t)
	for _, status := range []string{models.CardStatusExpired, models.CardStatusDisabled} {
		cardID := "card-reactivate-" + status
		require.NoError(t, env.db.Create(&models.Card{
			CardID: cardID, AppID: env.app.AppID, AgentID: env.agent.AgentID,
			Code: cardID, Type: "month", Status: status,
		}).Error)

		resp := invokeJSONHandler(t, UpdateAgentCardStatus, http.MethodPost, "/agent/cards/"+cardID+"/status", map[string]any{
			"status": models.CardStatusUnused,
		}, func(c *gin.Context, _ *http.Request) {
			c.Set("agent", &env.agent)
			c.Params = gin.Params{{Key: "id", Value: cardID}}
		})

		require.Equal(t, http.StatusConflict, resp.Code)
		var stored models.Card
		require.NoError(t, env.db.Where("card_id = ?", cardID).First(&stored).Error)
		require.Equal(t, status, stored.Status)
	}
}
