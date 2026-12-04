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

// DataHost creates a data hosting service with the provider DB.
func (p Provider) DataHost() *DataHostService {
	return NewDataHostService(p.DB())
}

// MerchantConfig creates a merchant config service with the provider DB.
func (p Provider) MerchantConfig() *MerchantConfigService {
	return NewMerchantConfigService(p.DB())
}

// StoreLink creates a store link service with the provider DB.
func (p Provider) StoreLink() *StoreLinkService {
	return NewStoreLinkService(p.DB())
}

// StoreCheckout creates the public store service with the provider DB.
func (p Provider) StoreCheckout() *StoreCheckoutService {
	return NewStoreCheckoutService(p.DB())
}

// PayCase creates a payment case service with the provider DB.
func (p Provider) PayCase() *PayCaseService {
	return NewPayCaseService(p.DB())
}

// Refund returns the refund ask service.
func (p Provider) Refund() *RefundService {
	return NewRefundService(p.DB())
}

// Order returns the order page service.
func (p Provider) Order() *OrderService {
	return NewOrderService(p.DB())
}

// Wholesale returns the wholesale service.
func (p Provider) Wholesale() *WholesaleService {
	return NewWholesaleService(p.DB())
}

// Grades returns the agent grade service.
func (p Provider) Grades() *GradeService {
	return NewGradeService(p.DB())
}

// Commissions returns the agent commission service.
func (p Provider) Commissions() *CommissionService {
	return NewCommissionService(p.DB())
}

// Levels returns the user level service.
func (p Provider) Levels() *LevelService {
	return NewLevelService(p.DB())
}

// Appeals returns the appeal service.
func (p Provider) Appeals() *AppealService {
	return NewAppealService(p.DB())
}

// Functions returns the cloud function service.
func (p Provider) Functions() *FuncService {
	return NewFuncService(p.DB())
}

// WebhookEvents returns the outbound event service.
func (p Provider) WebhookEvents() *WebhookEventService {
	return NewWebhookEventService(p.DB())
}

// Promotions returns the coupon and sale service.
func (p Provider) Promotions() *PromotionService {
	return NewPromotionService(p.DB())
}

// SalesLedger returns the sales ledger service.
func (p Provider) SalesLedger() *SalesLedgerService {
	return NewSalesLedgerService(p.DB())
}

// PaymentFlow creates a payment flow service with the provider DB.
func (p Provider) PaymentFlow() *PaymentFlowService {
	return NewPaymentFlowService(p.DB())
}

// LogManagement creates a log management service with the provider DB.
func (p Provider) LogManagement() *LogManagementService {
	return NewLogManagementService(p.DB())
}

// LoginLogRetention creates the authentication-log retention service with the provider DB.
func (p Provider) LoginLogRetention() *LoginLogRetentionService {
	return NewLoginLogRetentionService(p.DB())
}

// StoreNotice creates the store notice service with the provider DB.
func (p Provider) StoreNotice() *StoreNoticeService {
	return NewStoreNoticeService(p.DB())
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

// RedeemCodes creates a card store whose grants come from purchases, with the provider DB.
func (p Provider) RedeemCodes() *RedeemCodeService {
	return NewPurchaseRedeemCodeService(p.DB())
}

// Purchase creates the purchase service with the provider DB.
func (p Provider) Purchase() *PurchaseService {
	return NewPurchaseService(p.DB())
}

// Pricing creates the price list and tier feature service with the provider DB.
func (p Provider) Pricing() *PricingService {
	return NewPricingService(p.DB())
}

// Version creates a version service with the provider DB.
func (p Provider) Version() *VersionService {
	return NewVersionService(p.DB())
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

// MFA creates a console MFA (TOTP & Passkey) service with the provider DB.
func (p Provider) MFA() *MFAService {
	return NewMFAService(p.DB())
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
