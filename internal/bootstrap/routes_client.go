/******************************************************************************
 *  File: internal/bootstrap/routes_client.go
 *  Description: Startup bootstrap for client, with helper functions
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

package bootstrap

import (
	"time"

	clientapi "hexlm/api/client"

	"github.com/gin-gonic/gin"
)

const (
	defaultClientPublicRate  = time.Second
	defaultClientPublicBurst = 60
	defaultClientAuthRate    = 500 * time.Millisecond
	defaultClientAuthBurst   = 20
)

func clientPublicRateLimitFor(sourceIP string) (time.Duration, int) {
	return clientapi.PublicRateLimitFor(sourceIP)
}

func clientAuthRateLimitFor(sourceIP string) (time.Duration, int) {
	return clientapi.AuthRateLimitFor(sourceIP)
}

// registerClientRoutes 注册客户端 SDK 调用的 /client/* 路由
//
// 包含三组：
//   - /client/* 公开接口：仅 ClientAuth + ResponseEncryption
//   - /public/client/config：独立路径，绕过 /client 组的中间件
//   - /client/* 会话接口：ClientAuth + SessionAuth + ResponseEncryption
func registerClientRoutes(r *gin.Engine) {
	clientapi.RegisterRoutes(r)
}
