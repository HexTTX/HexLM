/******************************************************************************
 *  File: internal/services/client_auth_service.go
 *  Description: Business service for client / authentication / service, providing ClientAuthService and related types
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

	"gorm.io/gorm"
)

var (
	// ErrSQLiteWriteAdmissionBusy distinguishes application admission saturation
	// from an SQLite engine busy or locked error.
	ErrSQLiteWriteAdmissionBusy = errors.New("SQLite write admission busy")
)

// ClientAuthService 客户端认证服务
type ClientAuthService struct {
	db          *gorm.DB
	userService *UserService
}

// NewClientAuthService 创建客户端认证服务实例。允许注入 DB，便于测试和后续迁移；无参时使用默认 DB。
func NewClientAuthService(db ...*gorm.DB) *ClientAuthService {
	selectedDB := selectServiceDB(db...)
	return &ClientAuthService{
		db:          selectedDB,
		userService: NewUserService(selectedDB),
	}
}

// WithContext returns a service whose database work honors the supplied request context.
func (s *ClientAuthService) WithContext(ctx context.Context) *ClientAuthService {
	if ctx == nil {
		return s
	}
	db := s.db.WithContext(ctx)
	return &ClientAuthService{db: db, userService: NewUserService(db)}
}

