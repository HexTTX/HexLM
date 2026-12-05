/******************************************************************************
 *  File: internal/services/mcp_authentication_service.go
 *  Description: Business service for service, providing MCPAuthenticationService and related types
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-20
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
	"time"

	"hexlm/database/models"

	"gorm.io/gorm"
)

var (
	ErrMCPAccountNotEligible = errors.New("MCP account is not eligible")
	ErrMCPAuthenticationDown = errors.New("MCP authentication service unavailable")
)

// MCPAuthenticationService validates an MCP credential together with the
// current state of the account that owns it.
type MCPAuthenticationService struct {
	db     *gorm.DB
	tokens *MCPTokenService
}

// MCPAuthenticationSubject is the current account identity resolved from a
// token's immutable owner type. Agent scope is included for the tool layer;
// no handler may infer it from a caller-supplied value.
type MCPAuthenticationSubject struct {
	OwnerType        string
	UserID           string
	Username         string
	Role             string
	AgentID          string
	AgentOwnerUserID string
	AuthorizedAppIDs []string
}

func NewMCPAuthenticationService(db ...*gorm.DB) *MCPAuthenticationService {
	database := selectServiceDB(db...)
	return &MCPAuthenticationService{
		db:     database,
		tokens: NewMCPTokenService(database),
	}
}

// WithContext returns an immutable request-scoped service instance.
func (s *MCPAuthenticationService) WithContext(ctx context.Context) *MCPAuthenticationService {
	if ctx == nil || s.db == nil {
		return s
	}
	db := s.db.WithContext(ctx)
	return &MCPAuthenticationService{db: db, tokens: NewMCPTokenService(db)}
}

// AuthenticateContext performs authentication with a request-bound database session.
func (s *MCPAuthenticationService) AuthenticateContext(ctx context.Context, secret string, now time.Time) (models.MCPToken, MCPAuthenticationSubject, error) {
	return s.WithContext(ctx).Authenticate(secret, now)
}

// Authenticate resolves an active token and its owner from the database on
// every call. A revoked credential, expired credential, or ineligible account
// can therefore never survive a previously established MCP connection.
func (s *MCPAuthenticationService) Authenticate(secret string, now time.Time) (models.MCPToken, MCPAuthenticationSubject, error) {
	if s.db == nil {
		return models.MCPToken{}, MCPAuthenticationSubject{}, ErrMCPAuthenticationDown
	}

	token, err := s.tokens.FindActiveBySecret(secret, now)
	if err != nil {
		return models.MCPToken{}, MCPAuthenticationSubject{}, err
	}

	subject, err := s.resolveSubject(token)
	if err != nil {
		return models.MCPToken{}, MCPAuthenticationSubject{}, err
	}
	if !models.IsValidMCPTokenPermissionLevel(token.PermissionLevel) {
		return models.MCPToken{}, MCPAuthenticationSubject{}, ErrMCPAccountNotEligible
	}

	if err := s.tokens.TouchLastUsed(token.TokenID, now); err != nil {
		return models.MCPToken{}, MCPAuthenticationSubject{}, err
	}
	return token, subject, nil
}

func (s *MCPAuthenticationService) resolveSubject(token models.MCPToken) (MCPAuthenticationSubject, error) {
	switch token.OwnerType {
	case models.MCPTokenOwnerTypeAdmin:
		return s.resolveAdminSubject(token.OwnerUserID)
	case models.MCPTokenOwnerTypeAgent:
		return s.resolveAgentSubject(token.OwnerUserID)
	default:
		return MCPAuthenticationSubject{}, ErrMCPTokenInactive
	}
}

func (s *MCPAuthenticationService) resolveAdminSubject(userID string) (MCPAuthenticationSubject, error) {
	var user models.User
	if err := s.db.Where("user_id = ?", userID).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return MCPAuthenticationSubject{}, ErrMCPTokenInactive
		}
		return MCPAuthenticationSubject{}, err
	}
	if (user.Role != models.UserRoleAdmin && user.Role != models.UserRoleSuperAdmin) || !isMCPAccountEnabled(user.Status) {
		return MCPAuthenticationSubject{}, ErrMCPAccountNotEligible
	}
	return MCPAuthenticationSubject{
		OwnerType: models.MCPTokenOwnerTypeAdmin,
		UserID:    user.UserID,
		Username:  user.Username,
		Role:      user.Role,
	}, nil
}

func (s *MCPAuthenticationService) resolveAgentSubject(agentID string) (MCPAuthenticationSubject, error) {
	var agent models.Agent
	if err := s.db.Where("agent_id = ?", agentID).First(&agent).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return MCPAuthenticationSubject{}, ErrMCPTokenInactive
		}
		return MCPAuthenticationSubject{}, err
	}
	if agent.Status != models.AgentStatusActive {
		return MCPAuthenticationSubject{}, ErrMCPAccountNotEligible
	}
	return MCPAuthenticationSubject{
		OwnerType:        models.MCPTokenOwnerTypeAgent,
		UserID:           agent.AgentID,
		Username:         agent.Username,
		Role:             models.UserRoleAgent,
		AgentID:          agent.AgentID,
		AgentOwnerUserID: agent.UserID,
		AuthorizedAppIDs: append([]string(nil), agent.AuthorizedApps...),
	}, nil
}

func isMCPAccountEnabled(status string) bool {
	return status == "" || status == models.AdminAccountStatusEnabled
}
