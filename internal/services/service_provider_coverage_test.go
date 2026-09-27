/******************************************************************************
 *  File: internal/services/service_provider_coverage_test.go
 *  Description: Supplementary coverage tests for service_provider
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-26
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

	"hexlm/database/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestProviderFactoryBuildsAllServicesAgainstSharedDatabase(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	provider := NewProvider(db)
	require.Same(t, db, provider.DB())

	services := []any{
		provider.ClientAuth(), provider.Session(), provider.UsageSettlement(), provider.AccessDecision(),
		provider.CloudManagement(), provider.AdminPayment(), provider.Reconciliation(), provider.LogManagement(),
		provider.Announcement(), provider.ShopAnnouncement(), provider.LinePolicy(), provider.OAuthApp(), provider.SenderConfig(), provider.LicenseUserManagement(), provider.AdminCard(),
		provider.AdminAgent(), provider.AdminApp(), provider.AppFileCleanup(), provider.ShopFulfillment(),
		provider.ShopCardFulfillment(), provider.ShopNotificationDelivery(), provider.PasswordResetSupport(),
		provider.AgentPortalUser(), provider.AdminSupplyOrder(), provider.AppVersion(), provider.Order(),
		provider.RefundRetry(), provider.AdminProduct(), provider.Shop(), provider.ErrorCodeMapping(),
		provider.AgentAudit(), provider.AgentPortalOrder(), provider.SystemConfig(), provider.SystemWebhook(),
		provider.AdminAccount(), provider.MCPToken(), provider.AgentPortalFinance(), provider.AgentPortal(),
		provider.Dashboard(), provider.SecurityCenter(), provider.Auth(), provider.PaymentCallback(), provider.Recharge(),
		provider.ScriptError(), provider.AgentPortalAudit(), provider.AgentPortalCard(), provider.AppOwnership(),
		provider.Card(), provider.ClientCloudPush(), provider.ClientPublicQuery(), provider.SystemHealth(),
		provider.Transfer(), provider.ClientStorage(), provider.SystemChangelog(), provider.User(),
	}
	for _, service := range services {
		require.NotNil(t, service)
	}
}

func TestProviderFactoryUsesExplicitDatabaseForServiceQueries(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}))
	provider := NewProvider(db)
	require.Same(t, db, provider.Dashboard().DB())
	require.Same(t, db, provider.SystemChangelog().db)
	require.Same(t, db, provider.AppOwnership().db)
}
