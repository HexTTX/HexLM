/******************************************************************************
 *  File: api/system_docs_guide.go
 *  Description: HTTP API handlers for system, exposing GetGuideDocs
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

package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// GetGuideDocs 获取使用指南
func GetGuideDocs(c *gin.Context) {
	// 接入步骤
	steps := []gin.H{
		{"id": 1, "title": "创建应用", "desc": "在应用中心创建新应用，获取 AppID 和 AppSecret", "icon": "Package"},
		{"id": 2, "title": "下载 SDK", "desc": "根据开发语言下载对应的 SDK 包", "icon": "Download"},
		{"id": 3, "title": "初始化 SDK", "desc": "配置 AppID 和 AppSecret，初始化客户端", "icon": "Settings"},
		{"id": 4, "title": "实现登录", "desc": "调用登录接口，获取会话令牌", "icon": "LogIn"},
		{"id": 5, "title": "心跳保活", "desc": "定期调用心跳接口维持会话", "icon": "Heart"},
		{"id": 6, "title": "功能集成", "desc": "根据业务需求调用其他接口", "icon": "Puzzle"},
	}

	// 代码示例
	codeExamples := []gin.H{
		{
			"language": "C#",
			"title":    "C# 快速开始",
			"code": `// 安装 NuGet 包
// dotnet add package HexLM

using HexLM;

// 初始化客户端
var client = new HexClient("YOUR_APP_ID", "YOUR_APP_SECRET");

// 用户登录
var result = await client.LoginAsync("username", "password", DeviceInfo.GetDeviceId());
if (result.Success)
{
    Console.WriteLine($"登录成功，Token: {result.Data.SessionToken}");

    // 启动心跳
    client.StartHeartbeat();
}`,
		},
		{
			"language": "C++",
			"title":    "C++ 快速开始",
			"code": `#include <HexLM/client.h>

// 初始化客户端
hex::Client client("YOUR_APP_ID", "YOUR_APP_SECRET");

// 用户登录
auto result = client.login("username", "password", hex::get_device_id());
if (result.success) {
    std::cout << "登录成功，Token: " << result.data.session_token << std::endl;

    // 启动心跳
    client.start_heartbeat();
}`,
		},
		{
			"language": "Python",
			"title":    "Python 快速开始",
			"code": `# pip install HexLM
from HexLM import HexClient

# 初始化客户端
client = HexClient("YOUR_APP_ID", "YOUR_APP_SECRET")

# 用户登录
result = client.login("username", "password", device_id="your-device-id")
if result.success:
    print(f"登录成功，Token: {result.data.session_token}")

    # 启动心跳
    client.start_heartbeat()`,
		},
	}

	// 常见问题
	faqs := []gin.H{
		{
			"question": "如何获取 AppID 和 AppSecret？",
			"answer":   "在应用中心创建应用后，进入应用配置页面即可查看。AppSecret 仅显示一次，请妥善保管。",
		},
		{
			"question": "SDK 支持哪些开发语言？",
			"answer":   "目前支持 C#、C++、Python、Go、易语言、Delphi 等主流语言，详见 SDK 下载页面。",
		},
		{
			"question": "心跳间隔是多少？",
			"answer":   "默认心跳间隔为 30 秒，服务端会在心跳响应中返回下次心跳时间，SDK 会自动处理。心跳只负责保活，不直接扣费；计时时长由后端定时结算和主动登出补结算处理。",
		},
		{
			"question": "如何处理设备绑定？",
			"answer":   "首次登录时会自动绑定设备。用户可通过解绑接口更换设备，解绑次数可在应用配置中设置。",
		},
		{
			"question": "卡密登录和账密登录的区别？",
			"answer":   "卡密登录可以自动创建用户（一卡一号模式）或绑定到现有账号。账密登录需要先注册用户。",
		},
		{
			"question": "如何实现断线重连？",
			"answer":   "SDK 内置了断线重连机制。当检测到会话失效时，会自动尝试重新登录并恢复心跳。",
		},
	}

	c.JSON(http.StatusOK, gin.H{
		"steps":         steps,
		"code_examples": codeExamples,
		"faqs":          faqs,
	})
}
