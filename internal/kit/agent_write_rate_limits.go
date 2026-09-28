/******************************************************************************
 *  File: internal/kit/agent_write_rate_limits.go
 *  Description: Shared utilities for agent / rate, providing AgentWriteRateLimit
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-20
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package kit

import "time"

// AgentWriteRateLimit is the shared rate-limit policy for an agent portal
// write operation. Both REST routes and MCP tools must resolve policies from
// this registry so their limits cannot drift apart.
type AgentWriteRateLimit struct {
	Interval time.Duration
	Burst    int
}

var agentWriteRateLimits = map[string]AgentWriteRateLimit{
	"agent.card.delete":              {Interval: 3 * time.Second, Burst: 10},
	"agent.card.issue_trial":         {Interval: 10 * time.Second, Burst: 10},
	"agent.card.update_status":       {Interval: 2 * time.Second, Burst: 10},
	"agent.supply_order.codes":       {Interval: 5 * time.Second, Burst: 10},
	"agent.supply_order.create":      {Interval: 3 * time.Second, Burst: 10},
	"agent.user.create":              {Interval: 6 * time.Second, Burst: 20},
	"agent.user.batch_update":        {Interval: 12 * time.Second, Burst: 10},
	"agent.user.delete":              {Interval: 3 * time.Second, Burst: 10},
	"agent.user.generate_reset_code": {Interval: 20 * time.Second, Burst: 5},
	"agent.user.report_lost_dog":     {Interval: 5 * time.Second, Burst: 5},
	"agent.user.reset_password":      {Interval: 5 * time.Second, Burst: 5},
	"agent.user.unbind":              {Interval: 3 * time.Second, Burst: 10},
	"agent.user.update":              {Interval: 2 * time.Second, Burst: 10},
}

// AgentWriteRateLimitFor returns the shared policy for an agent write action.
func AgentWriteRateLimitFor(rateLimitKey string) (AgentWriteRateLimit, bool) {
	limit, ok := agentWriteRateLimits[rateLimitKey]
	return limit, ok
}
