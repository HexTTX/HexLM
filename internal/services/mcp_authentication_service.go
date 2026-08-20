package services

import (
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

func NewMCPAuthenticationService(db ...*gorm.DB) *MCPAuthenticationService {
	database := selectServiceDB(db...)
	return &MCPAuthenticationService{
		db:     database,
		tokens: NewMCPTokenService(database),
	}
}

// Authenticate resolves an active token and its owner from the database on
// every call. A revoked credential, expired credential, or ineligible account
// can therefore never survive a previously established MCP connection.
func (s *MCPAuthenticationService) Authenticate(secret string, now time.Time) (models.MCPToken, models.User, error) {
	if s.db == nil {
		return models.MCPToken{}, models.User{}, ErrMCPAuthenticationDown
	}

	token, err := s.tokens.FindActiveBySecret(secret, now)
	if err != nil {
		return models.MCPToken{}, models.User{}, err
	}

	var user models.User
	if err := s.db.Where("user_id = ?", token.OwnerUserID).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return models.MCPToken{}, models.User{}, ErrMCPTokenInactive
		}
		return models.MCPToken{}, models.User{}, err
	}
	if !models.IsLoginCapableAdminRole(user.Role) || !isMCPAccountEnabled(user.Status) || !models.IsValidMCPTokenPermissionLevel(token.PermissionLevel) {
		return models.MCPToken{}, models.User{}, ErrMCPAccountNotEligible
	}

	if err := s.tokens.TouchLastUsed(token.TokenID, now); err != nil {
		return models.MCPToken{}, models.User{}, err
	}
	return token, user, nil
}

func isMCPAccountEnabled(status string) bool {
	return status == "" || status == models.AdminAccountStatusEnabled
}
