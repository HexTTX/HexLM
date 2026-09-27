/******************************************************************************
 *  File: internal/services/main_test.go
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

package services

import (
	"os"
	"testing"

	"hexlm/internal/kit"
	"hexlm/internal/kit/kittest"
)

// TestMain 初始化包级全局 kit.Logger。
// 生产代码（如 user_service.go 的状态巡检）依赖 kit.Logger，单跑某个测试时
// 若 logger 未初始化会 nil panic；此处统一初始化，保证包内任意子集可独立运行。
func TestMain(m *testing.M) {
	_ = kit.InitLogger("", "error", false)
	kittest.InstallServerSecrets()
	os.Exit(m.Run())
}
