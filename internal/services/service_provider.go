/******************************************************************************
 *  File: internal/services/service_provider.go
 *  Description: Business service for service, providing Provider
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

import "gorm.io/gorm"

// Provider creates service instances that share an explicit DB handle.
type Provider struct {
	db *gorm.DB
}

// NewProvider creates a service provider backed by db. Nil db keeps the
// current production fallback centralized in selectServiceDB.
func NewProvider(db *gorm.DB) Provider {
	return Provider{db: selectServiceDB(db)}
}

// DefaultProvider is the production service factory for code that has not yet
// received an explicit request-scoped DB handle.
func DefaultProvider() Provider {
	return NewProvider(nil)
}

// DB returns the provider DB, falling back through the centralized selector for
// the zero-value Provider.
func (p Provider) DB() *gorm.DB {
	return selectServiceDB(p.db)
}

// Session creates a session service with the provider DB.
func (p Provider) Session() *SessionService {
	return NewSessionService(p.DB())
}

// CloudManagement creates a cloud management service with the provider DB.
func (p Provider) CloudManagement() *CloudManagementService {
	return NewCloudManagementService(p.DB())
}

// AdminPayment creates an admin payment service with the provider DB.
func (p Provider) AdminPayment() *AdminPaymentService {
	return NewAdminPaymentService(p.DB())
}

// Reconciliation creates an order reconciliation service with the provider DB.
func (p Provider) Reconciliation() *ReconciliationService {
	return NewReconciliationService(p.DB())
}

// LogManagement creates a log management service with the provider DB.
func (p Provider) LogManagement() *LogManagementService {
	return NewLogManagementService(p.DB())
}

// LoginLogRetention creates the authentication-log retention service with the provider DB.
func (p Provider) LoginLogRetention() *LoginLogRetentionService {
	return NewLoginLogRetentionService(p.DB())
}

// ShopAnnouncement creates a shop storefront announcement service with the provider DB.
func (p Provider) ShopAnnouncement() *ShopAnnouncementService {
	return NewShopAnnouncementService(p.DB())
}

// LinePolicy creates a per-line policy service with the provider DB.
func (p Provider) LinePolicy() *LinePolicyService {
	return NewLinePolicyService(p.DB())
}

// OAuthApp creates an owner sign-in app service with the provider DB.
func (p Provider) OAuthApp() *OAuthAppService {
	return NewOAuthAppService(p.DB())
}

// SenderConfig creates an owner email and SMS sending service store with the provider DB.
func (p Provider) SenderConfig() *SenderConfigService {
	return NewSenderConfigService(p.DB())
}

// LicenseUserManagement creates a license user management service with the provider DB.
// EndUserAdmin creates the admin console's identity read service with the provider DB.
func (p Provider) EndUserAdmin() *EndUserAdminService {
	return NewEndUserAdminService(p.DB())
}

// CardBatchAdmin creates the card batch reader with the provider DB.
func (p Provider) CardBatchAdmin() *CardBatchAdminService {
	return NewCardBatchAdminService(p.DB())
}

// CardFetch creates the card fetch record reader with the provider DB.
func (p Provider) CardFetch() *CardFetchService {
	return NewCardFetchService(p.DB())
}

// TrialCards creates the trial card issuer with the provider DB.
func (p Provider) TrialCards() *TrialCardService {
	return NewTrialCardService(p.DB())
}

// Identity creates an identity service with the provider DB.
func (p Provider) Identity() *IdentityService {
	return NewIdentityService(p.DB())
}

// Push creates the in-client message service with the provider DB.
func (p Provider) Push() *PushService {
	return NewPushService(p.DB())
}

// VerifyCode creates the sign-up and recovery code service with the provider DB.
func (p Provider) VerifyCode() *VerifyCodeService {
	return NewVerifyCodeService(p.DB())
}

// DeviceChain creates a device chain service with the provider DB.
func (p Provider) DeviceChain() *DeviceChainService {
	return NewDeviceChainService(p.DB())
}

// Enforcement creates an enforcement service with the provider DB.
func (p Provider) Enforcement() *EnforcementService {
	return NewEnforcementService(p.DB())
}

// Organization creates the organization service with the provider DB.
func (p Provider) Organization() *OrganizationService {
	return NewOrganizationService(p.DB())
}

// CloudPrimitive creates the cloud variable, hosted link and vault service with the provider DB.
func (p Provider) CloudPrimitive() *CloudPrimitiveService {
	return NewCloudPrimitiveService(p.DB())
}

// Telemetry creates the telemetry service with the provider DB.
func (p Provider) Telemetry() *TelemetryService {
	return NewTelemetryService(p.DB())
}

// Risk creates the risk service with the provider DB.
func (p Provider) Risk() *RiskService {
	return NewRiskService(p.DB())
}

// AdminAgent creates an admin agent service with the provider DB.
func (p Provider) AdminAgent() *AdminAgentService {
	return NewAdminAgentService(p.DB())
}

// AdminApp creates an admin app service with the provider DB.
func (p Provider) AdminApp() *AdminAppService {
	return NewAdminAppService(p.DB())
}

// AppFileCleanup creates an application file cleanup service with the provider DB.
func (p Provider) AppFileCleanup() *AppFileCleanupService {
	return NewAppFileCleanupService(p.DB())
}

func (p Provider) ShopFulfillment() *ShopFulfillmentService {
	return NewShopFulfillmentService(p.DB())
}

func (p Provider) ShopCardFulfillment() *ShopCardFulfillmentService {
	return NewShopCardFulfillmentService(p.DB())
}

// RedeemCodes creates a card store whose grants come from orders, with the provider DB.
func (p Provider) RedeemCodes() *RedeemCodeService {
	return NewOrderRedeemCodeService(p.DB())
}

func (p Provider) ShopNotificationDelivery() *ShopNotificationDeliveryService {
	return NewShopNotificationDeliveryService(p.DB())
}

// AdminSupplyOrder creates an admin supply order service with the provider DB.
func (p Provider) AdminSupplyOrder() *AdminSupplyOrderService {
	return NewAdminSupplyOrderService(p.DB())
}

// Version creates a version service with the provider DB.
func (p Provider) Version() *VersionService {
	return NewVersionService(p.DB())
}

// Order creates an order service with the provider DB.
func (p Provider) Order() *OrderService {
	return NewOrderService(p.DB())
}

// RefundRetry creates the controlled refund workflow service.
func (p Provider) RefundRetry() *RefundRetryService {
	return NewRefundRetryService(p.DB())
}

// AdminProduct creates an admin product service with the provider DB.
func (p Provider) AdminProduct() *AdminProductService {
	return NewAdminProductService(p.DB())
}

// Shop creates a shop service with the provider DB.
func (p Provider) Shop() *ShopService {
	return NewShopService(p.DB())
}

// AgentPortalOrder creates an agent portal order service with the provider DB.
func (p Provider) AgentPortalOrder() *AgentPortalOrderService {
	return NewAgentPortalOrderService(p.DB())
}

// SystemConfig creates a system config service with the provider DB.
func (p Provider) SystemConfig() *SystemConfigService {
	return NewSystemConfigService(p.DB())
}

// SystemWebhook creates a system webhook service with the provider DB.
func (p Provider) SystemWebhook() *SystemWebhookService {
	return NewSystemWebhookService(p.DB())
}

// AdminAccount creates an admin account service with the provider DB.
func (p Provider) AdminAccount() *AdminAccountService {
	return NewAdminAccountService(p.DB())
}

// MCPToken creates an MCP token lifecycle service with the provider DB.
func (p Provider) MCPToken() *MCPTokenService {
	return NewMCPTokenService(p.DB())
}

// AgentPortalFinance creates an agent portal finance service with the provider DB.
func (p Provider) AgentPortalFinance() *AgentPortalFinanceService {
	return NewAgentPortalFinanceService(p.DB())
}

// AgentPortal creates an agent portal service with the provider DB.
func (p Provider) AgentPortal() *AgentPortalService {
	return NewAgentPortalService(p.DB())
}

// Dashboard creates a dashboard service with the provider DB.
func (p Provider) Dashboard() *DashboardService {
	return NewDashboardService(p.DB())
}

// SecurityCenter creates a security center service with the provider DB.
func (p Provider) SecurityCenter() *SecurityCenterService {
	return NewSecurityCenterService(p.DB())
}

// Auth creates an auth service with the provider DB.
func (p Provider) Auth() *AuthService {
	return NewAuthService(p.DB())
}

// PaymentCallback creates a payment callback service with the provider DB.
func (p Provider) PaymentCallback() *PaymentCallbackService {
	return NewPaymentCallbackService(p.DB())
}

// ScriptError creates a script error service with the provider DB.
func (p Provider) ScriptError() *ScriptErrorService {
	return NewScriptErrorService(p.DB())
}

// AppOwnership creates an app ownership service with the provider DB.
func (p Provider) AppOwnership() *AppOwnershipService {
	return NewAppOwnershipService(p.DB())
}

// SystemHealth creates a system health service with the provider DB.
func (p Provider) SystemHealth() *SystemHealthService {
	return NewSystemHealthService(p.DB())
}

// SystemChangelog creates a system changelog service with the provider DB.
func (p Provider) SystemChangelog() *SystemChangelogService {
	return NewSystemChangelogService(p.DB())
}
