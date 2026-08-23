/******************************************************************************
 *  File: internal/services/service_provider_test.go
 *  Description: Unit tests for service_provider module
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
	"testing"

	"hexlm/database/core"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestProviderUsesInjectedDBForFactories(t *testing.T) {
	db := &gorm.DB{}

	provider := NewProvider(db)

	require.Same(t, db, provider.DB())
	require.Same(t, db, provider.ClientAuth().db)
	require.Same(t, db, provider.ClientAuth().userService.db)
	require.Same(t, db, provider.Session().db)
	require.Same(t, db, provider.UsageSettlement().db)
	require.Same(t, db, provider.CloudManagement().db)
	require.Same(t, db, provider.AdminPayment().db)
	require.Same(t, db, provider.LogManagement().db)
	require.Same(t, db, provider.Announcement().db)
	require.Same(t, db, provider.LicenseUserManagement().db)
	require.Same(t, db, provider.AdminCard().db)
	require.Same(t, db, provider.AdminAgent().db)
	require.Same(t, db, provider.AdminApp().db)
	require.Same(t, db, provider.PasswordResetSupport().db)
	require.Same(t, db, provider.AgentPortalUser().db)
	require.Same(t, db, provider.AdminSupplyOrder().db)
	require.Same(t, db, provider.AppVersion().db)
	require.Same(t, db, provider.Order().db)
	require.Same(t, db, provider.AdminProduct().db)
	require.Same(t, db, provider.Shop().db)
	require.Same(t, db, provider.ErrorCodeMapping().db)
	require.Same(t, db, provider.AgentAudit().db)
	require.Same(t, db, provider.AgentPortalOrder().db)
	require.Same(t, db, provider.SystemConfig().db)
	require.Same(t, db, provider.AdminAccount().db)
	require.Same(t, db, provider.MCPToken().db)
	require.Same(t, db, provider.AgentPortalFinance().db)
	require.Same(t, db, provider.AgentPortal().db)
	require.Same(t, db, provider.Dashboard().db)
	require.Same(t, db, provider.SecurityCenter().db)
	require.Same(t, db, provider.Auth().db)
	require.Same(t, db, provider.PaymentCallback().db)
	require.Same(t, db, provider.Recharge().db)
	require.Same(t, db, provider.ScriptError().db)
	require.Same(t, db, provider.AgentPortalAudit().db)
	require.Same(t, db, provider.AgentPortalCard().db)
	require.Same(t, db, provider.AppOwnership().db)
	require.Same(t, db, provider.Card().db)
	require.Same(t, db, provider.ClientCloudPush().db)
	require.Same(t, db, provider.ClientPublicQuery().db)
	require.Same(t, db, provider.SystemHealth().db)
	require.Same(t, db, provider.Transfer().db)
	require.Same(t, db, provider.ClientStorage().db)
	require.Same(t, db, provider.SystemChangelog().db)
	require.Same(t, db, provider.User().db)
}

func TestDefaultProviderUsesServiceDBSelector(t *testing.T) {
	originalDB := core.DB
	t.Cleanup(func() {
		core.DB = originalDB
	})

	db := &gorm.DB{}
	core.DB = db

	require.Same(t, db, DefaultProvider().DB())
	require.Same(t, db, (Provider{}).DB())
}
