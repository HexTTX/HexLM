/******************************************************************************
 *  File: internal/services/agent_portal_card_service.go
 *  Description: Business service for agent / card / service, providing AgentPortalCardService and related types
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
	"fmt"
	"time"

	"hexlm/database/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrAgentPortalCardNotFound          = errors.New("agent portal card not found")
	ErrAgentPortalCardForbidden         = errors.New("agent portal card forbidden")
	ErrAgentPortalCardImmutable         = errors.New("agent portal card immutable")
	ErrAgentPortalCardInvalidStatus     = errors.New("invalid agent portal card status")
	ErrAgentPortalCardInvalidTransition = errors.New("invalid agent portal card status transition")
	agentPortalCardIDCondition          = "card_id = ?"
)

// AgentPortalCardService 管理代理门户卡密写操作。
type AgentPortalCardService struct {
	db *gorm.DB
}

// AgentPortalCardDeleteAudit is the operation metadata recorded when an agent deletes a card.
type AgentPortalCardDeleteAudit struct {
	UserID    string
	Reason    string
	IP        string
	UserAgent string
}

// NewAgentPortalCardService 创建代理门户卡密服务实例。允许注入 DB，便于测试；无参时使用默认 DB。
func NewAgentPortalCardService(db ...*gorm.DB) *AgentPortalCardService {
	selectedDB := selectServiceDB(db...)
	return &AgentPortalCardService{db: selectedDB}
}

// CreateCards 创建代理卡密。
func (s *AgentPortalCardService) CreateCards(cards []models.Card) error {
	if len(cards) == 0 {
		return nil
	}
	return s.db.Create(&cards).Error
}

// DeleteCard 删除代理卡密及关联审计记录。
func (s *AgentPortalCardService) DeleteCard(ctx context.Context, agentID, cardID string) (*models.Card, error) {
	return s.deleteCard(ctx, agentID, cardID, nil)
}

// DeleteCardWithAudit deletes an agent card and its legacy audit records together with an operation log.
func (s *AgentPortalCardService) DeleteCardWithAudit(ctx context.Context, agentID, cardID string, audit AgentPortalCardDeleteAudit) (*models.Card, error) {
	return s.deleteCard(ctx, agentID, cardID, &audit)
}

func (s *AgentPortalCardService) deleteCard(ctx context.Context, agentID, cardID string, audit *AgentPortalCardDeleteAudit) (*models.Card, error) {
	db := s.db.WithContext(ctx)
	var card *models.Card

	if err := db.Transaction(func(tx *gorm.DB) error {
		deleted, err := s.deleteOwnedCardTx(tx, agentID, cardID, audit)
		if err != nil {
			return err
		}
		card = deleted
		return nil
	}); err != nil {
		return nil, err
	}

	invalidateClientQueryCardCache(card.AppID, card.Code)
	return card, nil
}

// deleteOwnedCardTx 在事务内删除行锁保护下的代理卡及其审计记录，并可附加操作日志。
func (s *AgentPortalCardService) deleteOwnedCardTx(tx *gorm.DB, agentID, cardID string, audit *AgentPortalCardDeleteAudit) (*models.Card, error) {
	lockedCard, err := s.getOwnedCard(tx.Clauses(clause.Locking{Strength: "UPDATE"}), agentID, cardID, "")
	if err != nil {
		return nil, err
	}
	if isAgentPortalCardImmutable(lockedCard.Status) {
		return nil, ErrAgentPortalCardImmutable
	}
	result := tx.Where(agentPortalCardIDCondition+" AND app_id = ? AND status NOT IN ?", cardID, lockedCard.AppID, []string{models.CardStatusBound, models.CardStatusRecharged}).Delete(&models.Card{})
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected != 1 {
		return nil, ErrAgentPortalCardImmutable
	}
	if err := tx.Where(agentPortalCardIDCondition, cardID).Delete(&models.AgentAuditRecord{}).Error; err != nil {
		return nil, err
	}
	if audit != nil {
		if err := tx.Create(&models.OperationLog{
			LogID:     uuid.New().String(),
			CreatedAt: time.Now(),
			AppID:     lockedCard.AppID,
			UserID:    audit.UserID,
			Module:    "card",
			Action:    "delete",
			TargetID:  lockedCard.CardID,
			Detail:    fmt.Sprintf("删除代理商卡密，原因：%s", audit.Reason),
			IP:        audit.IP,
			UserAgent: audit.UserAgent,
			Success:   true,
		}).Error; err != nil {
			return nil, err
		}
	}
	return lockedCard, nil
}

// UpdateCardStatus 更新代理卡密状态。
func (s *AgentPortalCardService) UpdateCardStatus(ctx context.Context, agentID, cardID, status string) (*models.Card, error) {
	if !isValidAgentPortalCardStatus(status) {
		return nil, ErrAgentPortalCardInvalidStatus
	}
	db := s.db.WithContext(ctx)
	var card models.Card
	if err := db.Transaction(func(tx *gorm.DB) error {
		updatedCard, err := s.updateOwnedCardStatusTx(tx, agentID, cardID, status)
		if err != nil {
			return err
		}
		card = *updatedCard
		return nil
	}); err != nil {
		return nil, err
	}
	invalidateClientQueryCardCache(card.AppID, card.Code)
	return &card, nil
}

func (s *AgentPortalCardService) updateOwnedCardStatusTx(tx *gorm.DB, agentID, cardID, status string) (*models.Card, error) {
	lockedCard, err := s.getOwnedCard(tx.Clauses(clause.Locking{Strength: "UPDATE"}), agentID, cardID, "")
	if err != nil {
		return nil, err
	}
	if isAgentPortalCardImmutable(lockedCard.Status) {
		return nil, ErrAgentPortalCardImmutable
	}
	if !isValidAgentPortalCardTransition(lockedCard.Status, status) {
		return nil, ErrAgentPortalCardInvalidTransition
	}
	result := tx.Model(&models.Card{}).
		Where(agentPortalCardIDCondition+" AND app_id = ? AND status = ?", cardID, lockedCard.AppID, lockedCard.Status).
		Update("status", status)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected != 1 {
		return nil, ErrAgentPortalCardImmutable
	}
	lockedCard.Status = status
	return lockedCard, nil
}

// GetCard reads an agent-owned card inside one already-authorized app scope.
func (s *AgentPortalCardService) GetCard(agentID, appID, cardID string) (*models.Card, error) {
	return s.getOwnedCard(s.db, agentID, cardID, appID)
}

func (s *AgentPortalCardService) getOwnedCard(db *gorm.DB, agentID, cardID, appID string) (*models.Card, error) {
	var card models.Card
	query := db.Model(&models.Card{}).Where(agentPortalCardIDCondition, cardID)
	if appID != "" {
		query = query.Where("app_id = ?", appID)
	}
	if err := query.First(&card).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrAgentPortalCardNotFound
		}
		return nil, err
	}

	if card.AgentID != "" {
		if card.AgentID != agentID {
			return nil, ErrAgentPortalCardForbidden
		}
		return &card, nil
	}

	var auditRecord models.AgentAuditRecord
	if err := db.Session(&gorm.Session{NewDB: true}).Model(&models.AgentAuditRecord{}).Where("card_id = ? AND agent_id = ?", cardID, agentID).First(&auditRecord).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrAgentPortalCardForbidden
		}
		return nil, err
	}

	return &card, nil
}

func isAgentPortalCardImmutable(status string) bool {
	return status == models.CardStatusBound || status == models.CardStatusRecharged
}

func isValidAgentPortalCardStatus(status string) bool {
	switch status {
	case models.CardStatusUnused, models.CardStatusExpired, models.CardStatusDisabled:
		return true
	default:
		return false
	}
}

func isValidAgentPortalCardTransition(currentStatus, targetStatus string) bool {
	switch currentStatus {
	case models.CardStatusUnused:
		return targetStatus == models.CardStatusUnused || targetStatus == models.CardStatusExpired || targetStatus == models.CardStatusDisabled
	case models.CardStatusExpired, models.CardStatusDisabled:
		return targetStatus == currentStatus
	default:
		return false
	}
}
