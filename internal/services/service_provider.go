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

// ClientAuth creates a client auth service with the provider DB.
func (p Provider) ClientAuth() *ClientAuthService {
	return NewClientAuthService(p.DB())
}

// Session creates a session service with the provider DB.
func (p Provider) Session() *SessionService {
	return NewSessionService(p.DB())
}

// UsageSettlement creates a usage settlement service with the provider DB.
func (p Provider) UsageSettlement() *UsageSettlementService {
	return NewUsageSettlementService(p.DB())
}

// AccessDecision creates a client access decision service with the provider DB.
func (p Provider) AccessDecision() *AccessDecisionService {
	return NewAccessDecisionService(p.DB())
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

// Announcement creates an announcement service with the provider DB.
func (p Provider) Announcement() *AnnouncementService {
	return NewAnnouncementService(p.DB())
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
func (p Provider) LicenseUserManagement() *LicenseUserManagementService {
	return NewLicenseUserManagementService(p.DB())
}

// AdminCard creates an admin card service with the provider DB.
func (p Provider) AdminCard() *AdminCardService {
	return NewAdminCardService(p.DB())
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

func (p Provider) ShopNotificationDelivery() *ShopNotificationDeliveryService {
	return NewShopNotificationDeliveryService(p.DB())
}

// PasswordResetSupport creates a password reset support service with the provider DB.
func (p Provider) PasswordResetSupport() *PasswordResetSupportService {
	return NewPasswordResetSupportService(p.DB())
}

// AgentPortalUser creates an agent portal user service with the provider DB.
func (p Provider) AgentPortalUser() *AgentPortalUserService {
	return NewAgentPortalUserService(p.DB())
}

// AdminSupplyOrder creates an admin supply order service with the provider DB.
func (p Provider) AdminSupplyOrder() *AdminSupplyOrderService {
	return NewAdminSupplyOrderService(p.DB())
}

// AppVersion creates an app version service with the provider DB.
func (p Provider) AppVersion() *AppVersionService {
	return NewAppVersionService(p.DB())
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

// ErrorCodeMapping creates an error code mapping service with the provider DB.
func (p Provider) ErrorCodeMapping() *ErrorCodeMappingService {
	return NewErrorCodeMappingService(p.DB())
}

// AgentAudit creates an agent audit service with the provider DB.
func (p Provider) AgentAudit() *AgentAuditService {
	return NewAgentAuditService(p.DB())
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

// Recharge creates a recharge service with the provider DB.
func (p Provider) Recharge() *RechargeService {
	return NewRechargeService(p.DB())
}

// ScriptError creates a script error service with the provider DB.
func (p Provider) ScriptError() *ScriptErrorService {
	return NewScriptErrorService(p.DB())
}

// AgentPortalAudit creates an agent portal audit service with the provider DB.
func (p Provider) AgentPortalAudit() *AgentPortalAuditService {
	return NewAgentPortalAuditService(p.DB())
}

// AgentPortalCard creates an agent portal card service with the provider DB.
func (p Provider) AgentPortalCard() *AgentPortalCardService {
	return NewAgentPortalCardService(p.DB())
}

// AppOwnership creates an app ownership service with the provider DB.
func (p Provider) AppOwnership() *AppOwnershipService {
	return NewAppOwnershipService(p.DB())
}

// Card creates a card service with the provider DB.
func (p Provider) Card() *CardService {
	return NewCardService(p.DB())
}

// ClientCloudPush creates a client cloud push service with the provider DB.
func (p Provider) ClientCloudPush() *ClientCloudPushService {
	return NewClientCloudPushService(p.DB())
}

// ClientPublicQuery creates a client public query service with the provider DB.
func (p Provider) ClientPublicQuery() *ClientPublicQueryService {
	return NewClientPublicQueryService(p.DB())
}

// SystemHealth creates a system health service with the provider DB.
func (p Provider) SystemHealth() *SystemHealthService {
	return NewSystemHealthService(p.DB())
}

// Transfer creates a transfer service with the provider DB.
func (p Provider) Transfer() *TransferService {
	return NewTransferService(p.DB())
}

// ClientStorage creates a client storage service with the provider DB.
func (p Provider) ClientStorage() *ClientStorageService {
	return NewClientStorageService(p.DB())
}

// SystemChangelog creates a system changelog service with the provider DB.
func (p Provider) SystemChangelog() *SystemChangelogService {
	return NewSystemChangelogService(p.DB())
}

// User creates a user service with the provider DB.
func (p Provider) User() *UserService {
	return NewUserService(p.DB())
}
