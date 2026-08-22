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
	ErrAgentPortalCardNotFound  = errors.New("agent portal card not found")
	ErrAgentPortalCardForbidden = errors.New("agent portal card forbidden")
	ErrAgentPortalCardImmutable = errors.New("agent portal card immutable")
	agentPortalCardIDCondition  = "card_id = ?"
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
	card, err := s.getOwnedCard(db, agentID, cardID, "")
	if err != nil {
		return nil, err
	}
	if isAgentPortalCardImmutable(card.Status) {
		return nil, ErrAgentPortalCardImmutable
	}

	if err := db.Transaction(func(tx *gorm.DB) error {
		lockedCard, err := s.getOwnedCard(tx.Clauses(clause.Locking{Strength: "UPDATE"}), agentID, cardID, card.AppID)
		if err != nil {
			return err
		}
		if isAgentPortalCardImmutable(lockedCard.Status) {
			return ErrAgentPortalCardImmutable
		}
		if err := tx.Where(agentPortalCardIDCondition+" AND app_id = ?", cardID, card.AppID).Delete(&models.Card{}).Error; err != nil {
			return err
		}
		if err := tx.Where(agentPortalCardIDCondition, cardID).Delete(&models.AgentAuditRecord{}).Error; err != nil {
			return err
		}
		if audit != nil {
			if err := tx.Create(&models.OperationLog{
				LogID:     uuid.New().String(),
				CreatedAt: time.Now(),
				AppID:     card.AppID,
				UserID:    audit.UserID,
				Module:    "card",
				Action:    "delete",
				TargetID:  card.CardID,
				Detail:    fmt.Sprintf("删除代理商卡密，原因：%s", audit.Reason),
				IP:        audit.IP,
				UserAgent: audit.UserAgent,
				Success:   true,
			}).Error; err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}

	invalidateClientQueryCardCache(card.AppID, card.Code)
	return card, nil
}

// UpdateCardStatus 更新代理卡密状态。
func (s *AgentPortalCardService) UpdateCardStatus(ctx context.Context, agentID, cardID, status string) (*models.Card, error) {
	db := s.db.WithContext(ctx)
	card, err := s.getOwnedCard(db, agentID, cardID, "")
	if err != nil {
		return nil, err
	}
	if isAgentPortalCardImmutable(card.Status) {
		return nil, ErrAgentPortalCardImmutable
	}

	if err := db.Model(card).Update("status", status).Error; err != nil {
		return nil, err
	}
	invalidateClientQueryCardCache(card.AppID, card.Code)
	card.Status = status
	return card, nil
}

// GetCard reads an agent-owned card inside one already-authorized app scope.
func (s *AgentPortalCardService) GetCard(agentID, appID, cardID string) (*models.Card, error) {
	return s.getOwnedCard(s.db, agentID, cardID, appID)
}

func (s *AgentPortalCardService) getOwnedCard(db *gorm.DB, agentID, cardID, appID string) (*models.Card, error) {
	var card models.Card
	query := db.Where(agentPortalCardIDCondition, cardID)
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
	if err := db.Where("card_id = ? AND agent_id = ?", cardID, agentID).First(&auditRecord).Error; err != nil {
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
