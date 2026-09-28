/******************************************************************************
 *  File: internal/services/agent_portal_card_service_test.go
 *  Description: Unit tests for agent_portal_card_service module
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

package services

import (
	"context"
	"errors"
	"testing"

	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupAgentPortalCardServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.Card{}, &models.AgentAuditRecord{}, &models.OperationLog{}))
	return db
}

// testCardDeleteAudit is the operator note the deletions below record.
var testCardDeleteAudit = AgentPortalCardDeleteAudit{UserID: "owner-1", Reason: "test"}

func TestAgentPortalCardIDQueryCondition(t *testing.T) {
	require.Equal(t, "card_id = ?", agentPortalCardIDCondition)
}

func TestAgentPortalCardServiceCreateCards(t *testing.T) {
	db := setupAgentPortalCardServiceTestDB(t)
	service := NewAgentPortalCardService(db)

	cards := []models.Card{
		{CardID: "card-1", AppID: "app-1", AgentID: "agent-1", Code: "CARD-1", Type: "month", Status: models.CardStatusUnused},
		{CardID: "card-2", AppID: "app-1", AgentID: "agent-1", Code: "CARD-2", Type: "month", Status: models.CardStatusUnused},
	}

	require.NoError(t, service.CreateCards(cards))

	var count int64
	require.NoError(t, db.Model(&models.Card{}).Where("agent_id = ?", "agent-1").Count(&count).Error)
	require.Equal(t, int64(2), count)
}

func TestAgentPortalCardServiceGetCardScopesApplication(t *testing.T) {
	db := setupAgentPortalCardServiceTestDB(t)
	service := NewAgentPortalCardService(db)
	card := models.Card{CardID: "card-get", AppID: "app-1", AgentID: "agent-1", Code: "CARD-GET", Type: "month", Status: models.CardStatusUnused}
	require.NoError(t, db.Create(&card).Error)
	require.NoError(t, db.Create(&models.AgentAuditRecord{RecordID: "record-get", AgentID: "agent-1", AppID: "app-1", CardID: card.CardID, CardCode: card.Code}).Error)

	found, err := service.GetCard("agent-1", "app-1", card.CardID)
	require.NoError(t, err)
	require.Equal(t, card.CardID, found.CardID)

	_, err = service.GetCard("agent-1", "app-2", card.CardID)
	require.ErrorIs(t, err, ErrAgentPortalCardNotFound)
}

func TestAgentPortalCardServiceDeleteCardChecksAgentIDOwnership(t *testing.T) {
	db := setupAgentPortalCardServiceTestDB(t)
	service := NewAgentPortalCardService(db)
	require.NoError(t, db.Create(&models.Card{CardID: "card-owned", AppID: "app-1", AgentID: "agent-1", Code: "CARD-OWNED", Type: "month", Status: models.CardStatusUnused}).Error)
	require.NoError(t, db.Create(&models.Card{CardID: "card-other", AppID: "app-1", AgentID: "agent-2", Code: "CARD-OTHER", Type: "month", Status: models.CardStatusUnused}).Error)

	deleted, err := service.DeleteCardWithAudit(context.Background(), "agent-1", "card-owned", testCardDeleteAudit)
	require.NoError(t, err)
	require.Equal(t, "card-owned", deleted.CardID)

	_, err = service.DeleteCardWithAudit(context.Background(), "agent-1", "card-other", testCardDeleteAudit)
	require.ErrorIs(t, err, ErrAgentPortalCardForbidden)
}

func TestAgentPortalCardServiceUsesAuditRecordFallbackForLegacyCards(t *testing.T) {
	db := setupAgentPortalCardServiceTestDB(t)
	service := NewAgentPortalCardService(db)
	require.NoError(t, db.Create(&models.Card{CardID: "legacy-card", AppID: "app-1", Code: "LEGACY-CARD", Type: "month", Status: models.CardStatusUnused}).Error)
	require.NoError(t, db.Create(&models.AgentAuditRecord{
		RecordID: "audit-1",
		CardID:   "legacy-card",
		CardCode: "LEGACY-CARD",
		AppID:    "app-1",
		AgentID:  "agent-1",
		UserID:   "owner-1",
		Status:   models.AuditRecordStatusUnused,
	}).Error)

	updated, err := service.UpdateCardStatus(context.Background(), "agent-1", "legacy-card", models.CardStatusDisabled)
	require.NoError(t, err)
	require.Equal(t, models.CardStatusDisabled, updated.Status)

	_, err = service.UpdateCardStatus(context.Background(), "agent-2", "legacy-card", models.CardStatusExpired)
	require.ErrorIs(t, err, ErrAgentPortalCardForbidden)
}

func TestAgentPortalCardServiceRejectsImmutableCards(t *testing.T) {
	db := setupAgentPortalCardServiceTestDB(t)
	service := NewAgentPortalCardService(db)
	require.NoError(t, db.Create(&models.Card{CardID: "card-bound", AppID: "app-1", AgentID: "agent-1", Code: "CARD-BOUND", Type: "month", Status: models.CardStatusBound}).Error)
	require.NoError(t, db.Create(&models.Card{CardID: "card-recharged", AppID: "app-1", AgentID: "agent-1", Code: "CARD-RECHARGED", Type: "month", Status: models.CardStatusRecharged}).Error)

	_, err := service.DeleteCardWithAudit(context.Background(), "agent-1", "card-bound", testCardDeleteAudit)
	require.ErrorIs(t, err, ErrAgentPortalCardImmutable)
	_, err = service.UpdateCardStatus(context.Background(), "agent-1", "card-recharged", models.CardStatusDisabled)
	require.ErrorIs(t, err, ErrAgentPortalCardImmutable)
}

func TestAgentPortalCardServiceDeleteCardRemovesAuditRecord(t *testing.T) {
	db := setupAgentPortalCardServiceTestDB(t)
	service := NewAgentPortalCardService(db)
	require.NoError(t, db.Create(&models.Card{CardID: "card-delete", AppID: "app-1", AgentID: "agent-1", Code: "CARD-DELETE", Type: "month", Status: models.CardStatusUnused}).Error)
	require.NoError(t, db.Create(&models.AgentAuditRecord{
		RecordID: "audit-delete",
		CardID:   "card-delete",
		CardCode: "CARD-DELETE",
		AppID:    "app-1",
		AgentID:  "agent-1",
		UserID:   "owner-1",
		Status:   models.AuditRecordStatusUnused,
	}).Error)

	_, err := service.DeleteCardWithAudit(context.Background(), "agent-1", "card-delete", testCardDeleteAudit)
	require.NoError(t, err)

	var cardCount int64
	require.NoError(t, db.Unscoped().Model(&models.Card{}).Where("card_id = ?", "card-delete").Count(&cardCount).Error)
	require.Equal(t, int64(1), cardCount)
	require.NoError(t, db.Model(&models.Card{}).Where("card_id = ?", "card-delete").Count(&cardCount).Error)
	require.Equal(t, int64(0), cardCount)

	var auditCount int64
	require.NoError(t, db.Model(&models.AgentAuditRecord{}).Where("card_id = ?", "card-delete").Count(&auditCount).Error)
	require.Equal(t, int64(0), auditCount)
}

func TestAgentPortalCardServiceDeleteCardWithAuditRollsBackWhenAuditWriteFails(t *testing.T) {
	db := setupAgentPortalCardServiceTestDB(t)
	service := NewAgentPortalCardService(db)
	require.NoError(t, db.Create(&models.Card{CardID: "card-rollback", AppID: "app-1", AgentID: "agent-1", Code: "CARD-ROLLBACK", Type: "month", Status: models.CardStatusUnused}).Error)
	require.NoError(t, db.Create(&models.AgentAuditRecord{
		RecordID: "audit-rollback",
		CardID:   "card-rollback",
		CardCode: "CARD-ROLLBACK",
		AppID:    "app-1",
		AgentID:  "agent-1",
		UserID:   "owner-1",
		Status:   models.AuditRecordStatusUnused,
	}).Error)
	require.NoError(t, db.Callback().Create().Before("gorm:create").Register("fail-card-delete-operation-log", func(tx *gorm.DB) {
		if tx.Statement.Schema != nil && tx.Statement.Schema.Table == (models.OperationLog{}).TableName() {
			_ = tx.AddError(errors.New("operation log unavailable"))
		}
	}))

	_, err := service.DeleteCardWithAudit(context.Background(), "agent-1", "card-rollback", AgentPortalCardDeleteAudit{
		UserID: "owner-1",
		Reason: "test rollback",
	})
	require.ErrorContains(t, err, "operation log unavailable")

	var cardCount, auditCount, operationLogCount int64
	require.NoError(t, db.Model(&models.Card{}).Where("card_id = ?", "card-rollback").Count(&cardCount).Error)
	require.Equal(t, int64(1), cardCount)
	require.NoError(t, db.Model(&models.AgentAuditRecord{}).Where("card_id = ?", "card-rollback").Count(&auditCount).Error)
	require.Equal(t, int64(1), auditCount)
	require.NoError(t, db.Model(&models.OperationLog{}).Where("target_id = ?", "card-rollback").Count(&operationLogCount).Error)
	require.Zero(t, operationLogCount)
}

func TestAgentPortalCardServiceUpdateCardStatus(t *testing.T) {
	db := setupAgentPortalCardServiceTestDB(t)
	service := NewAgentPortalCardService(db)
	require.NoError(t, db.Create(&models.Card{CardID: "card-status", AppID: "app-1", AgentID: "agent-1", Code: "CARD-STATUS", Type: "month", Status: models.CardStatusUnused}).Error)

	card, err := service.UpdateCardStatus(context.Background(), "agent-1", "card-status", models.CardStatusExpired)
	require.NoError(t, err)
	require.Equal(t, models.CardStatusExpired, card.Status)

	var stored models.Card
	require.NoError(t, db.Where("card_id = ?", "card-status").First(&stored).Error)
	require.Equal(t, models.CardStatusExpired, stored.Status)

	_, err = service.UpdateCardStatus(context.Background(), "agent-1", "missing-card", models.CardStatusExpired)
	require.True(t, errors.Is(err, ErrAgentPortalCardNotFound))
}

func TestAgentPortalCardServiceRejectsInvalidStatus(t *testing.T) {
	db := setupAgentPortalCardServiceTestDB(t)
	service := NewAgentPortalCardService(db)
	require.NoError(t, db.Create(&models.Card{
		CardID: "card-invalid-status", AppID: "app-1", AgentID: "agent-1",
		Code: "CARD-INVALID-STATUS", Type: "month", Status: models.CardStatusUnused,
	}).Error)

	_, err := service.UpdateCardStatus(context.Background(), "agent-1", "card-invalid-status", "corrupted")
	require.ErrorIs(t, err, ErrAgentPortalCardInvalidStatus)

	var stored models.Card
	require.NoError(t, db.Where("card_id = ?", "card-invalid-status").First(&stored).Error)
	require.Equal(t, models.CardStatusUnused, stored.Status)
}

func TestAgentPortalCardServiceRejectsTerminalCardReactivation(t *testing.T) {
	db := setupAgentPortalCardServiceTestDB(t)
	service := NewAgentPortalCardService(db)
	for _, status := range []string{models.CardStatusExpired, models.CardStatusDisabled} {
		cardID := "card-terminal-" + status
		require.NoError(t, db.Create(&models.Card{
			CardID: cardID, AppID: "app-1", AgentID: "agent-1", Code: cardID,
			Type: "month", Status: status,
		}).Error)

		_, err := service.UpdateCardStatus(context.Background(), "agent-1", cardID, models.CardStatusUnused)
		require.ErrorIs(t, err, ErrAgentPortalCardInvalidTransition)

		var stored models.Card
		require.NoError(t, db.Where("card_id = ?", cardID).First(&stored).Error)
		require.Equal(t, status, stored.Status)
	}
}
