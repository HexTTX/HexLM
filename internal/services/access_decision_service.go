/******************************************************************************
 *  File: internal/services/access_decision_service.go
 *  Description: Business service for service, providing AccessDecisionAction and related types
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-06-24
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
	"strings"
	"time"

	"hexlm/database/models"

	"gorm.io/gorm"
)

type AccessDecisionAction string

const (
	AccessDecisionActionRun     AccessDecisionAction = "run"
	AccessDecisionActionFeature AccessDecisionAction = "feature"
)

type AccessDecisionReason string

const (
	AccessDecisionReasonAllowed             AccessDecisionReason = "allowed"
	AccessDecisionReasonAllowedExpired      AccessDecisionReason = "allowed_expired"
	AccessDecisionReasonMissingContext      AccessDecisionReason = "missing_context"
	AccessDecisionReasonAppInactive         AccessDecisionReason = "app_inactive"
	AccessDecisionReasonUserBanned          AccessDecisionReason = "user_banned"
	AccessDecisionReasonUserFrozen          AccessDecisionReason = "user_frozen"
	AccessDecisionReasonUserExpired         AccessDecisionReason = "user_expired"
	AccessDecisionReasonSessionOffline      AccessDecisionReason = "session_offline"
	AccessDecisionReasonFeatureCodeRequired AccessDecisionReason = "feature_code_required"
	AccessDecisionReasonInvalidAction       AccessDecisionReason = "invalid_action"
	AccessDecisionReasonInvalidQuantity     AccessDecisionReason = "invalid_quantity"
)

type AccessDecisionContext struct {
	App     *models.App
	User    *models.LicenseUser
	Session *models.Session
}

type AccessDecisionRequest struct {
	Action      AccessDecisionAction
	FeatureCode string
	Quantity    int
	Reason      string
}

type AccessDecision struct {
	Allowed           bool
	Reason            AccessDecisionReason
	Message           string
	Action            AccessDecisionAction
	BillingMode       string
	BalanceTime       int
	BalancePoints     int
	IsPermanent       bool
	IsUnlimitedPoints bool
	SessionStatus     string
	FeatureCode       string
	Quantity          int
	ServerTime        int64
}

type AccessDecisionService struct {
	db *gorm.DB
}

func NewAccessDecisionService(db ...*gorm.DB) *AccessDecisionService {
	return &AccessDecisionService{db: selectServiceDB(db...)}
}

func (s *AccessDecisionService) Evaluate(ctx AccessDecisionContext, req AccessDecisionRequest, now time.Time) (*AccessDecision, error) {
	req = normalizeAccessDecisionRequest(req)
	decision := newAccessDecision(req, now)
	if reason, message := validateAccessDecisionRequest(req); reason != "" {
		return deny(decision, reason, message), nil
	}
	populateAccessDecisionContext(decision, ctx)
	if reason, message := validateAccessDecisionContext(ctx); reason != "" {
		return deny(decision, reason, message), nil
	}
	if req.Action == AccessDecisionActionFeature && req.FeatureCode == "" {
		return deny(decision, AccessDecisionReasonFeatureCodeRequired, "缺少功能标识"), nil
	}

	decision.FeatureCode = strings.TrimSpace(req.FeatureCode)
	if req.Action == AccessDecisionActionFeature && decision.FeatureCode == "" {
		return deny(decision, AccessDecisionReasonFeatureCodeRequired, "缺少功能标识"), nil
	}
	if ctx.User.Status == models.UserStatusExpired {
		if ctx.App.AllowExpiredLogin && req.Action == AccessDecisionActionRun {
			decision.Allowed = true
			decision.Reason = AccessDecisionReasonAllowedExpired
			decision.Message = "授权已过期，允许进入受限在线状态"
			return decision, nil
		}
		return deny(decision, AccessDecisionReasonUserExpired, "授权已过期"), nil
	}
	if balanceExpired(ctx.App, ctx.User) {
		return deny(decision, AccessDecisionReasonUserExpired, "授权已过期"), nil
	}

	decision.Allowed = true
	return decision, nil
}

func normalizeAccessDecisionRequest(req AccessDecisionRequest) AccessDecisionRequest {
	if req.Action == "" {
		req.Action = AccessDecisionActionRun
	}
	if req.Quantity == 0 {
		req.Quantity = 1
	}
	return req
}

func newAccessDecision(req AccessDecisionRequest, now time.Time) *AccessDecision {
	return &AccessDecision{
		Reason:      AccessDecisionReasonAllowed,
		Message:     "允许访问",
		Action:      req.Action,
		FeatureCode: req.FeatureCode,
		Quantity:    req.Quantity,
		ServerTime:  now.Unix(),
	}
}

func validateAccessDecisionRequest(req AccessDecisionRequest) (AccessDecisionReason, string) {
	if req.Action != AccessDecisionActionRun && req.Action != AccessDecisionActionFeature {
		return AccessDecisionReasonInvalidAction, "不支持的授权动作"
	}
	if req.Quantity < 0 {
		return AccessDecisionReasonInvalidQuantity, "授权数量必须为非负数"
	}
	return "", ""
}

func populateAccessDecisionContext(decision *AccessDecision, ctx AccessDecisionContext) {
	if ctx.App != nil {
		decision.BillingMode = ctx.App.BillingMode
	}
	if ctx.User != nil {
		decision.BalanceTime = ctx.User.BalanceTime
		decision.BalancePoints = ctx.User.BalancePoints
		decision.IsPermanent = ctx.User.IsPermanent
		decision.IsUnlimitedPoints = ctx.User.IsUnlimitedPoints
	}
	if ctx.Session != nil {
		decision.SessionStatus = ctx.Session.Status
	}
}

func validateAccessDecisionContext(ctx AccessDecisionContext) (AccessDecisionReason, string) {
	if ctx.App == nil || ctx.User == nil || ctx.Session == nil {
		return AccessDecisionReasonMissingContext, "缺少授权上下文"
	}
	if ctx.App.Status != "" && ctx.App.Status != "active" {
		return AccessDecisionReasonAppInactive, "应用未启用"
	}
	if ctx.User.Status == models.UserStatusBanned {
		return AccessDecisionReasonUserBanned, "账号已被禁用"
	}
	if ctx.User.Status == models.UserStatusFrozen {
		return AccessDecisionReasonUserFrozen, "账号已被冻结"
	}
	if ctx.Session.Status != models.SessionStatusOnline {
		return AccessDecisionReasonSessionOffline, "会话已离线"
	}
	return "", ""
}

func balanceExpired(app *models.App, user *models.LicenseUser) bool {
	if app.BillingMode == "points" {
		return !user.IsUnlimitedPoints && user.BalancePoints <= 0
	}
	return !user.IsPermanent && user.BalanceTime <= 0
}

func deny(decision *AccessDecision, reason AccessDecisionReason, message string) *AccessDecision {
	decision.Allowed = false
	decision.Reason = reason
	decision.Message = message
	return decision
}
