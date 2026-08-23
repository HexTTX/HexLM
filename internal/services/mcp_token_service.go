/******************************************************************************
 *  File: internal/services/mcp_token_service.go
 *  Description: Business service for token / service, providing MCPTokenIssueInput and related types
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
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"hexlm/database/models"
	"hexlm/internal/kit"

	"gorm.io/gorm"
)

const (
	MCPTokenSecretPrefix       = "hlm_mcp_" // #nosec G101 -- public token format prefix, not a credential value.
	MCPTokenSecretBytes        = 32
	MCPTokenPublicPrefixLength = len(MCPTokenSecretPrefix) + 12
	MCPTokenNameMaxRunes       = 80
	MCPTokenTouchInterval      = time.Minute
)

var (
	ErrMCPTokenInvalidInput  = errors.New("invalid MCP token input")
	ErrMCPTokenOwnerNotFound = errors.New("MCP token owner not found")
	ErrMCPTokenNotFound      = errors.New("MCP token not found")
	ErrMCPTokenInactive      = errors.New("MCP token is inactive")
	ErrMCPTokenInvalidSecret = errors.New("invalid MCP token secret")
)

// MCPTokenIssueInput contains the safe metadata required to issue a new MCP
// credential. The expiration is mandatory so tokens cannot live indefinitely.
type MCPTokenIssueInput struct {
	OwnerType       string
	OwnerUserID     string
	Name            string
	PermissionLevel string
	ExpiresAt       time.Time
}

// MCPTokenMetadata contains only information that is safe to return after a
// token is created. It deliberately excludes the token hash and bearer value.
type MCPTokenMetadata struct {
	ID              string     `json:"id"`
	OwnerType       string     `json:"owner_type"`
	OwnerUserID     string     `json:"owner_user_id"`
	Name            string     `json:"name"`
	Prefix          string     `json:"prefix"`
	PermissionLevel string     `json:"permission_level"`
	ExpiresAt       time.Time  `json:"expires_at"`
	RevokedAt       *time.Time `json:"revoked_at"`
	LastUsedAt      *time.Time `json:"last_used_at"`
	CreatedAt       time.Time  `json:"created_at"`
}

// IssuedMCPToken holds the one-time bearer value. Plaintext has no JSON tag so
// future API handlers must explicitly opt in to returning it on creation only.
type IssuedMCPToken struct {
	Token     MCPTokenMetadata
	Plaintext string `json:"-"`
}

// MCPTokenService owns MCP token persistence and lifecycle transitions.
type MCPTokenService struct {
	db  *gorm.DB
	now func() time.Time
}

func NewMCPTokenService(db ...*gorm.DB) *MCPTokenService {
	return &MCPTokenService{
		db:  selectServiceDB(db...),
		now: time.Now,
	}
}

// Issue creates a new, independently revocable MCP credential. Its plaintext
// value is available to the immediate caller only and is never persisted.
func (s *MCPTokenService) Issue(input MCPTokenIssueInput) (IssuedMCPToken, error) {
	now := s.now().UTC()
	input, err := validateMCPTokenIssueInput(input, now)
	if err != nil {
		return IssuedMCPToken{}, err
	}
	if err := s.ensureOwnerExists(input.OwnerType, input.OwnerUserID); err != nil {
		return IssuedMCPToken{}, err
	}

	plaintext, prefix, err := generateMCPTokenSecret()
	if err != nil {
		return IssuedMCPToken{}, err
	}
	token := models.MCPToken{
		OwnerType:       input.OwnerType,
		OwnerUserID:     input.OwnerUserID,
		Name:            input.Name,
		Prefix:          prefix,
		TokenHash:       kit.MCPTokenHash(plaintext),
		PermissionLevel: input.PermissionLevel,
		ExpiresAt:       input.ExpiresAt,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	if err := s.db.Create(&token).Error; err != nil {
		return IssuedMCPToken{}, err
	}
	return IssuedMCPToken{
		Token:     newMCPTokenMetadata(token),
		Plaintext: plaintext,
	}, nil
}

// ListByOwner returns all administrator token metadata without exposing any
// verifier material. Revoked tokens remain visible for auditability.
func (s *MCPTokenService) ListByOwner(ownerUserID string) ([]MCPTokenMetadata, error) {
	return s.ListByOwnerType(models.MCPTokenOwnerTypeAdmin, ownerUserID)
}

// ListByOwnerType returns token metadata for one unambiguous account domain.
// An owner ID is never resolved against a fallback table.
func (s *MCPTokenService) ListByOwnerType(ownerType, ownerUserID string) ([]MCPTokenMetadata, error) {
	ownerType = strings.TrimSpace(ownerType)
	ownerUserID = strings.TrimSpace(ownerUserID)
	if ownerUserID == "" || !models.IsValidMCPTokenOwnerType(ownerType) {
		return nil, ErrMCPTokenInvalidInput
	}
	if err := s.ensureOwnerExists(ownerType, ownerUserID); err != nil {
		return nil, err
	}

	var tokens []models.MCPToken
	if err := s.db.Where("owner_type = ? AND owner_user_id = ?", ownerType, ownerUserID).
		Order("created_at DESC, token_id DESC").
		Find(&tokens).Error; err != nil {
		return nil, err
	}
	metadata := make([]MCPTokenMetadata, 0, len(tokens))
	for _, token := range tokens {
		metadata = append(metadata, newMCPTokenMetadata(token))
	}
	return metadata, nil
}

// Revoke permanently disables one token. Repeating a successful revocation is
// idempotent and does not restore the credential.
func (s *MCPTokenService) Revoke(ownerUserID, tokenID string) (MCPTokenMetadata, error) {
	return s.RevokeByOwnerType(models.MCPTokenOwnerTypeAdmin, ownerUserID, tokenID)
}

// RevokeByOwnerType permanently disables one token within its declared owner
// domain. Repeating a successful revocation is idempotent and does not
// restore the credential.
func (s *MCPTokenService) RevokeByOwnerType(ownerType, ownerUserID, tokenID string) (MCPTokenMetadata, error) {
	ownerType = strings.TrimSpace(ownerType)
	ownerUserID = strings.TrimSpace(ownerUserID)
	tokenID = strings.TrimSpace(tokenID)
	if ownerUserID == "" || tokenID == "" || !models.IsValidMCPTokenOwnerType(ownerType) {
		return MCPTokenMetadata{}, ErrMCPTokenInvalidInput
	}

	var result models.MCPToken
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var err error
		result, err = s.revokeMCPTokenInTransaction(tx, ownerType, ownerUserID, tokenID)
		return err
	})
	if err != nil {
		return MCPTokenMetadata{}, err
	}
	return newMCPTokenMetadata(result), nil
}

func (s *MCPTokenService) revokeMCPTokenInTransaction(tx *gorm.DB, ownerType, ownerUserID, tokenID string) (models.MCPToken, error) {
	var token models.MCPToken
	if err := tx.Where("owner_type = ? AND owner_user_id = ? AND token_id = ?", ownerType, ownerUserID, tokenID).First(&token).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return models.MCPToken{}, ErrMCPTokenNotFound
		}
		return models.MCPToken{}, err
	}
	if token.RevokedAt != nil {
		return token, nil
	}

	now := s.now().UTC()
	update := tx.Model(&models.MCPToken{}).
		Where("token_id = ? AND owner_type = ? AND owner_user_id = ? AND revoked_at IS NULL", token.TokenID, ownerType, ownerUserID).
		Updates(map[string]interface{}{"revoked_at": now, "updated_at": now})
	if update.Error != nil {
		return models.MCPToken{}, update.Error
	}
	if update.RowsAffected == 1 {
		token.RevokedAt = &now
		token.UpdatedAt = now
		return token, nil
	}
	if err := tx.Where("owner_type = ? AND owner_user_id = ? AND token_id = ?", ownerType, ownerUserID, tokenID).First(&token).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return models.MCPToken{}, ErrMCPTokenNotFound
		}
		return models.MCPToken{}, err
	}
	return token, nil
}

// FindActiveBySecret finds a live token by its bearer secret. Lookup begins
// with a non-sensitive prefix and always compares the stored verifier in
// constant time before the token can be accepted.
func (s *MCPTokenService) FindActiveBySecret(secret string, now time.Time) (models.MCPToken, error) {
	prefix, ok := mcpTokenPrefix(secret)
	if !ok {
		return models.MCPToken{}, ErrMCPTokenInvalidSecret
	}
	hash := kit.MCPTokenHash(secret)

	var candidates []models.MCPToken
	if err := s.db.Where("prefix = ?", prefix).Find(&candidates).Error; err != nil {
		return models.MCPToken{}, err
	}
	var matched *models.MCPToken
	for index := range candidates {
		if kit.ConstantTimeStringEqual(candidates[index].TokenHash, hash) {
			matched = &candidates[index]
		}
	}
	if matched == nil {
		return models.MCPToken{}, ErrMCPTokenInvalidSecret
	}
	if matched.RevokedAt != nil || !matched.ExpiresAt.After(now.UTC()) {
		return models.MCPToken{}, ErrMCPTokenInactive
	}
	return *matched, nil
}

// TouchLastUsed records recent use without writing on every MCP request. The
// conditional update makes a concurrently revoked or expired token fail shut.
func (s *MCPTokenService) TouchLastUsed(tokenID string, now time.Time) error {
	tokenID = strings.TrimSpace(tokenID)
	if tokenID == "" {
		return ErrMCPTokenInvalidInput
	}
	now = now.UTC()
	touchCutoff := now.Add(-MCPTokenTouchInterval)
	result := s.db.Model(&models.MCPToken{}).
		Where("token_id = ? AND revoked_at IS NULL AND expires_at > ? AND (last_used_at IS NULL OR last_used_at < ?)", tokenID, now, touchCutoff).
		Update("last_used_at", now)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return s.ensureTokenActive(tokenID, now)
	}
	return nil
}

func (s *MCPTokenService) ensureOwnerExists(ownerType, ownerUserID string) error {
	var count int64
	switch ownerType {
	case models.MCPTokenOwnerTypeAdmin:
		if err := s.db.Model(&models.User{}).Where("user_id = ?", ownerUserID).Count(&count).Error; err != nil {
			return err
		}
	case models.MCPTokenOwnerTypeAgent:
		if err := s.db.Model(&models.Agent{}).Where("agent_id = ?", ownerUserID).Count(&count).Error; err != nil {
			return err
		}
	default:
		return ErrMCPTokenInvalidInput
	}
	if count != 1 {
		return ErrMCPTokenOwnerNotFound
	}
	return nil
}

func (s *MCPTokenService) ensureTokenActive(tokenID string, now time.Time) error {
	var count int64
	if err := s.db.Model(&models.MCPToken{}).
		Where("token_id = ? AND revoked_at IS NULL AND expires_at > ?", tokenID, now).
		Count(&count).Error; err != nil {
		return err
	}
	if count != 1 {
		return ErrMCPTokenInactive
	}
	return nil
}

func validateMCPTokenIssueInput(input MCPTokenIssueInput, now time.Time) (MCPTokenIssueInput, error) {
	input.OwnerType = strings.TrimSpace(input.OwnerType)
	if input.OwnerType == "" {
		input.OwnerType = models.MCPTokenOwnerTypeAdmin
	}
	input.OwnerUserID = strings.TrimSpace(input.OwnerUserID)
	input.Name = strings.TrimSpace(input.Name)
	input.PermissionLevel = strings.TrimSpace(input.PermissionLevel)
	input.ExpiresAt = input.ExpiresAt.UTC()
	if !models.IsValidMCPTokenOwnerType(input.OwnerType) || input.OwnerUserID == "" || !isValidMCPTokenName(input.Name) ||
		!models.IsValidMCPTokenPermissionLevel(input.PermissionLevel) || !input.ExpiresAt.After(now) {
		return MCPTokenIssueInput{}, ErrMCPTokenInvalidInput
	}
	return input, nil
}

func isValidMCPTokenName(name string) bool {
	if !utf8.ValidString(name) || name == "" || utf8.RuneCountInString(name) > MCPTokenNameMaxRunes {
		return false
	}
	for _, value := range name {
		if unicode.IsControl(value) {
			return false
		}
	}
	return true
}

func generateMCPTokenSecret() (string, string, error) {
	randomBytes := make([]byte, MCPTokenSecretBytes)
	if _, err := io.ReadFull(rand.Reader, randomBytes); err != nil {
		return "", "", err
	}
	encoded := base64.RawURLEncoding.EncodeToString(randomBytes)
	zeroMCPTokenBytes(randomBytes)
	secret := MCPTokenSecretPrefix + encoded
	return secret, secret[:MCPTokenPublicPrefixLength], nil
}

func mcpTokenPrefix(secret string) (string, bool) {
	if !strings.HasPrefix(secret, MCPTokenSecretPrefix) ||
		len(secret) != len(MCPTokenSecretPrefix)+base64.RawURLEncoding.EncodedLen(MCPTokenSecretBytes) {
		return "", false
	}
	decoded, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(secret, MCPTokenSecretPrefix))
	if err != nil {
		return "", false
	}
	defer zeroMCPTokenBytes(decoded)
	if len(decoded) != MCPTokenSecretBytes {
		return "", false
	}
	return secret[:MCPTokenPublicPrefixLength], true
}

func newMCPTokenMetadata(token models.MCPToken) MCPTokenMetadata {
	return MCPTokenMetadata{
		ID:              token.TokenID,
		OwnerType:       token.OwnerType,
		OwnerUserID:     token.OwnerUserID,
		Name:            token.Name,
		Prefix:          token.Prefix,
		PermissionLevel: token.PermissionLevel,
		ExpiresAt:       token.ExpiresAt,
		RevokedAt:       token.RevokedAt,
		LastUsedAt:      token.LastUsedAt,
		CreatedAt:       token.CreatedAt,
	}
}

func zeroMCPTokenBytes(value []byte) {
	for index := range value {
		value[index] = 0
	}
}
