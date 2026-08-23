/******************************************************************************
 *  File: database/models/mcp_token.go
 *  Description: Data models for token, providing MCPToken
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

package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	MCPTokenPermissionReadOnly   = "read_only"
	MCPTokenPermissionOperations = "operations"

	MCPTokenOwnerTypeAdmin = "admin"
	MCPTokenOwnerTypeAgent = "agent"
)

// MCPToken is a revocable credential for an MCP integration. Only a one-way
// hash of the bearer secret is persisted.
type MCPToken struct {
	TokenID         string     `gorm:"primaryKey;type:varchar(36);column:token_id" json:"id"`
	OwnerType       string     `gorm:"not null;size:20;default:'admin';column:owner_type;index:idx_mcp_tokens_owner_type_created,priority:1" json:"owner_type"`
	OwnerUserID     string     `gorm:"not null;type:varchar(36);column:owner_user_id;index:idx_mcp_tokens_owner_type_created,priority:2" json:"owner_user_id"`
	Name            string     `gorm:"not null;size:80;column:name" json:"name"`
	Prefix          string     `gorm:"uniqueIndex:idx_mcp_tokens_prefix;not null;size:32;column:prefix" json:"prefix"`
	TokenHash       string     `gorm:"uniqueIndex:idx_mcp_tokens_token_hash;not null;size:64;column:token_hash" json:"-"`
	PermissionLevel string     `gorm:"not null;size:20;column:permission_level" json:"permission_level"`
	ExpiresAt       time.Time  `gorm:"not null;column:expires_at;index:idx_mcp_tokens_expiry" json:"expires_at"`
	RevokedAt       *time.Time `gorm:"column:revoked_at;index:idx_mcp_tokens_revoked_at" json:"revoked_at"`
	LastUsedAt      *time.Time `gorm:"column:last_used_at" json:"last_used_at"`
	CreatedAt       time.Time  `gorm:"column:created_at;index:idx_mcp_tokens_owner_type_created,priority:3" json:"created_at"`
	UpdatedAt       time.Time  `gorm:"column:updated_at" json:"updated_at"`
}

// IsValidMCPTokenOwnerType reports whether a token references a supported
// account domain. The type is immutable after issuance so a subject ID can
// never be resolved against an unintended table.
func IsValidMCPTokenOwnerType(ownerType string) bool {
	switch ownerType {
	case MCPTokenOwnerTypeAdmin, MCPTokenOwnerTypeAgent:
		return true
	default:
		return false
	}
}

func (MCPToken) TableName() string { return "mcp_tokens" }

func (t *MCPToken) BeforeCreate(tx *gorm.DB) error {
	if t.TokenID == "" {
		t.TokenID = uuid.NewString()
	}
	return nil
}

// IsValidMCPTokenPermissionLevel reports whether a token-level permission can
// only narrow the capabilities inherited from its owning account.
func IsValidMCPTokenPermissionLevel(permission string) bool {
	switch permission {
	case MCPTokenPermissionReadOnly, MCPTokenPermissionOperations:
		return true
	default:
		return false
	}
}
