/******************************************************************************
 *  File: internal/services/query_scopes.go
 *  Description: Shared query fragment constants for consistent service predicates
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-29
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package services

// Shared query fragments keep service predicates consistent and avoid
// scattering identical SQL literals across maintenance-heavy services.
const (
	serviceAppIDScope                = "app_id = ?"
	serviceStatusScope               = "status = ?"
	serviceAppUserScope              = "app_id = ? AND user_id = ?"
	serviceOrderIDStatusScope        = "order_id = ? AND status = ?"
	serviceUserAppScope              = "user_id = ? AND app_id = ?"
	serviceAppIDsStatusScope         = "app_id IN ? AND status = ?"
	serviceUserIDScope               = "user_id = ?"
	serviceUserIDsScope              = "user_id IN ?"
	serviceUserIDsAgentScope         = "user_id IN ? AND agent_id = ?"
	serviceUserIDsStatusScope        = "user_id IN ? AND status = ?"
	serviceSessionIDScope            = "session_id = ?"
	serviceCreatedAtDescOrder        = "created_at DESC"
	serviceCreatedAtDescSessionOrder = "created_at DESC, session_id ASC"
	serviceTaskNameScope             = "task_name = ?"
	serviceAppUserStatusScope        = "app_id = ? AND user_id = ? AND status = ?"
	serviceSessionOnlineScope        = "app_id = ? AND user_id = ? AND status = ? AND last_heartbeat_at > ?"
	serviceCardsStatusScope          = "cards.status = ?"
	serviceSumTotalAmountExpression  = "COALESCE(SUM(total_amount), 0)"
	serviceJoinLicenseUsersApps      = "JOIN apps ON apps.app_id = license_users.app_id"
	serviceIDUserScope               = "id = ? AND user_id = ?"
)
