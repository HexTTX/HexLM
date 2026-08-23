/******************************************************************************
 *  File: internal/services/access_decision_service_test.go
 *  Description: Unit tests for access_decision_service module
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
	"testing"
	"time"

	"hexlm/database/models"

	"github.com/stretchr/testify/require"
)

func newAccessDecisionContext(app models.App, user models.LicenseUser, session models.Session) AccessDecisionContext {
	return AccessDecisionContext{
		App:     &app,
		User:    &user,
		Session: &session,
	}
}

func TestAccessDecisionAllowsRunWithActiveTimeBalance(t *testing.T) {
	service := NewAccessDecisionService(nil)
	ctx := newAccessDecisionContext(
		models.App{AppID: "app-access-time", Status: "active", BillingMode: "time"},
		models.LicenseUser{UserID: "user-access-time", Status: models.UserStatusActive, BalanceTime: 30, BalancePoints: 7},
		models.Session{SessionID: "session-access-time", Status: models.SessionStatusOnline},
	)

	decision, err := service.Evaluate(ctx, AccessDecisionRequest{Action: AccessDecisionActionRun}, time.Now())

	require.NoError(t, err)
	require.True(t, decision.Allowed)
	require.Equal(t, AccessDecisionReasonAllowed, decision.Reason)
	require.Equal(t, AccessDecisionActionRun, decision.Action)
	require.Equal(t, "time", decision.BillingMode)
	require.Equal(t, 30, decision.BalanceTime)
	require.Equal(t, 7, decision.BalancePoints)
	require.Equal(t, models.SessionStatusOnline, decision.SessionStatus)
}

func TestAccessDecisionRejectsPointsModeWhenBalanceIsEmpty(t *testing.T) {
	service := NewAccessDecisionService(nil)
	ctx := newAccessDecisionContext(
		models.App{AppID: "app-access-points", Status: "active", BillingMode: "points"},
		models.LicenseUser{UserID: "user-access-points", Status: models.UserStatusActive, BalanceTime: 10, BalancePoints: 0},
		models.Session{SessionID: "session-access-points", Status: models.SessionStatusOnline},
	)

	decision, err := service.Evaluate(ctx, AccessDecisionRequest{Action: AccessDecisionActionRun}, time.Now())

	require.NoError(t, err)
	require.False(t, decision.Allowed)
	require.Equal(t, AccessDecisionReasonUserExpired, decision.Reason)
	require.Equal(t, "points", decision.BillingMode)
	require.Equal(t, 0, decision.BalancePoints)
}

func TestAccessDecisionAllowsUnlimitedPointsUserWithEmptyBalance(t *testing.T) {
	service := NewAccessDecisionService(nil)
	ctx := newAccessDecisionContext(
		models.App{AppID: "app-access-unlimited-points", Status: "active", BillingMode: "points"},
		models.LicenseUser{UserID: "user-access-unlimited-points", Status: models.UserStatusActive, IsUnlimitedPoints: true},
		models.Session{SessionID: "session-access-unlimited-points", Status: models.SessionStatusOnline},
	)

	decision, err := service.Evaluate(ctx, AccessDecisionRequest{Action: AccessDecisionActionRun}, time.Now())

	require.NoError(t, err)
	require.True(t, decision.Allowed)
	require.True(t, decision.IsUnlimitedPoints)
}

func TestAccessDecisionUnlimitedPointsDoesNotBypassTimeOrRestrictions(t *testing.T) {
	service := NewAccessDecisionService(nil)
	for _, tc := range []struct {
		name       string
		app        models.App
		user       models.LicenseUser
		wantReason AccessDecisionReason
	}{
		{name: "time", app: models.App{Status: "active", BillingMode: "time"}, user: models.LicenseUser{Status: models.UserStatusActive, IsUnlimitedPoints: true}, wantReason: AccessDecisionReasonUserExpired},
		{name: "banned", app: models.App{Status: "active", BillingMode: "points"}, user: models.LicenseUser{Status: models.UserStatusBanned, IsUnlimitedPoints: true}, wantReason: AccessDecisionReasonUserBanned},
		{name: "frozen", app: models.App{Status: "active", BillingMode: "points"}, user: models.LicenseUser{Status: models.UserStatusFrozen, IsUnlimitedPoints: true}, wantReason: AccessDecisionReasonUserFrozen},
	} {
		t.Run(tc.name, func(t *testing.T) {
			decision, err := service.Evaluate(newAccessDecisionContext(tc.app, tc.user, models.Session{Status: models.SessionStatusOnline}), AccessDecisionRequest{Action: AccessDecisionActionRun}, time.Now())
			require.NoError(t, err)
			require.False(t, decision.Allowed)
			require.Equal(t, tc.wantReason, decision.Reason)
		})
	}
}

func TestAccessDecisionRejectsTimeModeWhenBalanceIsEmpty(t *testing.T) {
	service := NewAccessDecisionService(nil)
	ctx := newAccessDecisionContext(
		models.App{AppID: "app-access-time-empty", Status: "active", BillingMode: "time"},
		models.LicenseUser{UserID: "user-access-time-empty", Status: models.UserStatusActive, BalanceTime: 0, BalancePoints: 10},
		models.Session{SessionID: "session-access-time-empty", Status: models.SessionStatusOnline},
	)

	decision, err := service.Evaluate(ctx, AccessDecisionRequest{Action: AccessDecisionActionRun}, time.Now())

	require.NoError(t, err)
	require.False(t, decision.Allowed)
	require.Equal(t, AccessDecisionReasonUserExpired, decision.Reason)
	require.Equal(t, 0, decision.BalanceTime)
}

func TestAccessDecisionAllowsPermanentTimeUserWithEmptyBalance(t *testing.T) {
	service := NewAccessDecisionService(nil)
	ctx := newAccessDecisionContext(
		models.App{AppID: "app-access-permanent", Status: "active", BillingMode: "time"},
		models.LicenseUser{UserID: "user-access-permanent", Status: models.UserStatusActive, BalanceTime: 0, IsPermanent: true},
		models.Session{SessionID: "session-access-permanent", Status: models.SessionStatusOnline},
	)

	decision, err := service.Evaluate(ctx, AccessDecisionRequest{Action: AccessDecisionActionRun}, time.Now())
	require.NoError(t, err)
	require.True(t, decision.Allowed)
	require.True(t, decision.IsPermanent)
}

func TestAccessDecisionPermanentTimeDoesNotBypassPointsOrRestrictions(t *testing.T) {
	service := NewAccessDecisionService(nil)
	for _, tc := range []struct {
		name       string
		app        models.App
		user       models.LicenseUser
		wantReason AccessDecisionReason
	}{
		{name: "points", app: models.App{Status: "active", BillingMode: "points"}, user: models.LicenseUser{Status: models.UserStatusActive, IsPermanent: true}, wantReason: AccessDecisionReasonUserExpired},
		{name: "banned", app: models.App{Status: "active", BillingMode: "time"}, user: models.LicenseUser{Status: models.UserStatusBanned, IsPermanent: true}, wantReason: AccessDecisionReasonUserBanned},
		{name: "frozen", app: models.App{Status: "active", BillingMode: "time"}, user: models.LicenseUser{Status: models.UserStatusFrozen, IsPermanent: true}, wantReason: AccessDecisionReasonUserFrozen},
	} {
		t.Run(tc.name, func(t *testing.T) {
			decision, err := service.Evaluate(newAccessDecisionContext(tc.app, tc.user, models.Session{Status: models.SessionStatusOnline}), AccessDecisionRequest{Action: AccessDecisionActionRun}, time.Now())
			require.NoError(t, err)
			require.False(t, decision.Allowed)
			require.Equal(t, tc.wantReason, decision.Reason)
		})
	}
}

func TestAccessDecisionAllowsPointsFeatureWithBalance(t *testing.T) {
	service := NewAccessDecisionService(nil)
	ctx := newAccessDecisionContext(
		models.App{AppID: "app-access-feature-points", Status: "active", BillingMode: "points"},
		models.LicenseUser{UserID: "user-access-feature-points", Status: models.UserStatusActive, BalanceTime: 0, BalancePoints: 10},
		models.Session{SessionID: "session-access-feature-points", Status: models.SessionStatusOnline},
	)

	decision, err := service.Evaluate(ctx, AccessDecisionRequest{
		Action:      AccessDecisionActionFeature,
		FeatureCode: "export",
		Quantity:    2,
	}, time.Now())

	require.NoError(t, err)
	require.True(t, decision.Allowed)
	require.Equal(t, AccessDecisionReasonAllowed, decision.Reason)
	require.Equal(t, "export", decision.FeatureCode)
	require.Equal(t, 2, decision.Quantity)
}

func TestAccessDecisionRejectsMissingContext(t *testing.T) {
	service := NewAccessDecisionService(nil)

	decision, err := service.Evaluate(AccessDecisionContext{}, AccessDecisionRequest{Action: AccessDecisionActionRun}, time.Now())

	require.NoError(t, err)
	require.False(t, decision.Allowed)
	require.Equal(t, AccessDecisionReasonMissingContext, decision.Reason)
}

func TestAccessDecisionRejectsInactiveApp(t *testing.T) {
	service := NewAccessDecisionService(nil)
	ctx := newAccessDecisionContext(
		models.App{AppID: "app-access-inactive", Status: "inactive", BillingMode: "time"},
		models.LicenseUser{UserID: "user-access-inactive", Status: models.UserStatusActive, BalanceTime: 10},
		models.Session{SessionID: "session-access-inactive", Status: models.SessionStatusOnline},
	)

	decision, err := service.Evaluate(ctx, AccessDecisionRequest{Action: AccessDecisionActionRun}, time.Now())

	require.NoError(t, err)
	require.False(t, decision.Allowed)
	require.Equal(t, AccessDecisionReasonAppInactive, decision.Reason)
}

func TestAccessDecisionAllowsExpiredRunOnlyWhenAppAllowsExpiredLogin(t *testing.T) {
	service := NewAccessDecisionService(nil)
	ctx := newAccessDecisionContext(
		models.App{AppID: "app-access-expired", Status: "active", BillingMode: "time", AllowExpiredLogin: true},
		models.LicenseUser{UserID: "user-access-expired", Status: models.UserStatusExpired, BalanceTime: 0, BalancePoints: 0},
		models.Session{SessionID: "session-access-expired", Status: models.SessionStatusOnline},
	)

	decision, err := service.Evaluate(ctx, AccessDecisionRequest{Action: AccessDecisionActionRun}, time.Now())

	require.NoError(t, err)
	require.True(t, decision.Allowed)
	require.Equal(t, AccessDecisionReasonAllowedExpired, decision.Reason)
	require.Equal(t, "授权已过期，允许进入受限在线状态", decision.Message)
}

func TestAccessDecisionDoesNotAllowExhaustedBalanceThroughExpiredLoginException(t *testing.T) {
	service := NewAccessDecisionService(nil)
	ctx := newAccessDecisionContext(
		models.App{AppID: "app-exhausted", Status: "active", BillingMode: "time", AllowExpiredLogin: true},
		models.LicenseUser{UserID: "user-exhausted", Status: models.UserStatusActive, BalanceTime: 0},
		models.Session{SessionID: "session-exhausted", Status: models.SessionStatusOnline},
	)
	decision, err := service.Evaluate(ctx, AccessDecisionRequest{Action: AccessDecisionActionRun}, time.Now())
	require.NoError(t, err)
	require.False(t, decision.Allowed)
	require.Equal(t, AccessDecisionReasonUserExpired, decision.Reason)
}

func TestAccessDecisionRejectsExpiredFeatureEvenWhenExpiredLoginAllowed(t *testing.T) {
	service := NewAccessDecisionService(nil)
	ctx := newAccessDecisionContext(
		models.App{AppID: "app-access-expired-feature", Status: "active", BillingMode: "time", AllowExpiredLogin: true},
		models.LicenseUser{UserID: "user-access-expired-feature", Status: models.UserStatusExpired, BalanceTime: 0, BalancePoints: 0},
		models.Session{SessionID: "session-access-expired-feature", Status: models.SessionStatusOnline},
	)

	decision, err := service.Evaluate(ctx, AccessDecisionRequest{
		Action:      AccessDecisionActionFeature,
		FeatureCode: "export",
		Quantity:    1,
	}, time.Now())

	require.NoError(t, err)
	require.False(t, decision.Allowed)
	require.Equal(t, AccessDecisionReasonUserExpired, decision.Reason)
	require.Equal(t, "export", decision.FeatureCode)
	require.Equal(t, 1, decision.Quantity)
}

func TestAccessDecisionRejectsBannedAndFrozenUsers(t *testing.T) {
	service := NewAccessDecisionService(nil)

	for _, tc := range []struct {
		name       string
		status     string
		wantReason AccessDecisionReason
	}{
		{name: "banned", status: models.UserStatusBanned, wantReason: AccessDecisionReasonUserBanned},
		{name: "frozen", status: models.UserStatusFrozen, wantReason: AccessDecisionReasonUserFrozen},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := newAccessDecisionContext(
				models.App{AppID: "app-access-" + tc.name, Status: "active", BillingMode: "time"},
				models.LicenseUser{UserID: "user-access-" + tc.name, Status: tc.status, BalanceTime: 10},
				models.Session{SessionID: "session-access-" + tc.name, Status: models.SessionStatusOnline},
			)

			decision, err := service.Evaluate(ctx, AccessDecisionRequest{Action: AccessDecisionActionRun}, time.Now())

			require.NoError(t, err)
			require.False(t, decision.Allowed)
			require.Equal(t, tc.wantReason, decision.Reason)
		})
	}
}

func TestAccessDecisionRejectsOfflineSession(t *testing.T) {
	service := NewAccessDecisionService(nil)
	ctx := newAccessDecisionContext(
		models.App{AppID: "app-access-offline", Status: "active", BillingMode: "time"},
		models.LicenseUser{UserID: "user-access-offline", Status: models.UserStatusActive, BalanceTime: 10},
		models.Session{SessionID: "session-access-offline", Status: models.SessionStatusOffline},
	)

	decision, err := service.Evaluate(ctx, AccessDecisionRequest{Action: AccessDecisionActionRun}, time.Now())

	require.NoError(t, err)
	require.False(t, decision.Allowed)
	require.Equal(t, AccessDecisionReasonSessionOffline, decision.Reason)
	require.Equal(t, models.SessionStatusOffline, decision.SessionStatus)
}

func TestAccessDecisionRejectsFeatureWithoutFeatureCode(t *testing.T) {
	service := NewAccessDecisionService(nil)
	ctx := newAccessDecisionContext(
		models.App{AppID: "app-access-feature", Status: "active", BillingMode: "time"},
		models.LicenseUser{UserID: "user-access-feature", Status: models.UserStatusActive, BalanceTime: 10},
		models.Session{SessionID: "session-access-feature", Status: models.SessionStatusOnline},
	)

	decision, err := service.Evaluate(ctx, AccessDecisionRequest{Action: AccessDecisionActionFeature}, time.Now())

	require.NoError(t, err)
	require.False(t, decision.Allowed)
	require.Equal(t, AccessDecisionReasonFeatureCodeRequired, decision.Reason)
}

func TestAccessDecisionRejectsUnknownActionAndNegativeQuantity(t *testing.T) {
	service := NewAccessDecisionService(nil)
	ctx := newAccessDecisionContext(
		models.App{AppID: "app-access-invalid", Status: "active", BillingMode: "points"},
		models.LicenseUser{UserID: "user-access-invalid", Status: models.UserStatusActive, BalancePoints: 10},
		models.Session{SessionID: "session-access-invalid", Status: models.SessionStatusOnline},
	)

	unknown, err := service.Evaluate(ctx, AccessDecisionRequest{Action: "delete", Quantity: 1}, time.Now())
	require.NoError(t, err)
	require.False(t, unknown.Allowed)
	require.Equal(t, AccessDecisionReasonInvalidAction, unknown.Reason)

	negative, err := service.Evaluate(ctx, AccessDecisionRequest{Action: AccessDecisionActionFeature, FeatureCode: "export", Quantity: -1}, time.Now())
	require.NoError(t, err)
	require.False(t, negative.Allowed)
	require.Equal(t, AccessDecisionReasonInvalidQuantity, negative.Reason)
	require.Equal(t, -1, negative.Quantity)
}
