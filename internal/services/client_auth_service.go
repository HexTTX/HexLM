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
	"fmt"
	"time"

	"hexlm/database/models"

	"gorm.io/gorm"
)

var (
	// ErrSQLiteWriteAdmissionBusy distinguishes application admission saturation
	// from an SQLite engine busy or locked error.
	ErrSQLiteWriteAdmissionBusy = errors.New("SQLite write admission busy")
	// ErrClientAuthUnbindDeviceNotBound indicates an administrative unbind was requested without a current device.
	ErrClientAuthUnbindDeviceNotBound = errors.New("client auth unbind requested without a bound device")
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

// DeviceUnbindInput 客户端设备转绑提交上下文。
type DeviceUnbindInput struct {
	App         *models.App
	User        *models.LicenseUser
	NewDeviceID string
	UnbindType  string
	Now         time.Time
}

var errDeviceUnbindLimitReached = errors.New("device unbind limit reached")

type deviceUnbindLimitReachedError struct {
	maxDaily int
}

func (err deviceUnbindLimitReachedError) Error() string {
	return fmt.Sprintf("今日转绑次数已达上限（%d次）", err.maxDaily)
}

func (err deviceUnbindLimitReachedError) Is(target error) bool {
	return target == errDeviceUnbindLimitReached
}
