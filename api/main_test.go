/******************************************************************************
 *  File: api/main_test.go
 *  Description: Unit tests for main module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-06-30
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package api

import (
	"os"
	"testing"

	"hexlm/internal/kit"
	"hexlm/internal/kit/kittest"
)

// TestMain 为 api 包测试提供与生产一致的不变量：全局限流器始终已初始化。
// 生产环境由 bootstrap.InitRateLimiter 完成；测试默认使用禁用限流器（一律放行），
// 与历史上 nil==放行 的测试行为保持兼容。
// 需要验证限流语义的测试应显式覆盖 kit.CurrentRateLimiter()
// （例如设为 nil 验证 fail-closed，或设为真实限流器验证拒绝）。
func TestMain(m *testing.M) {
	kittest.InstallServerSecrets()
	if kit.CurrentRateLimiter() == nil {
		kit.SetGlobalRateLimiter(kit.NewDisabledRateLimiter())
	}
	oldRiskLimiter := shopCheckoutRiskLimiter
	shopCheckoutRiskLimiter = kit.NewDisabledRateLimiter()
	var cache *kit.CacheManager
	if kit.GlobalCache == nil {
		cache = kit.NewCacheManager(kit.NewMemoryCache(), nil)
		kit.GlobalCache = cache
	}
	code := m.Run()
	if cache != nil {
		_ = cache.Close()
		kit.GlobalCache = nil
	}
	shopCheckoutRiskLimiter = oldRiskLimiter
	os.Exit(code)
}
