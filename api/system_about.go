/******************************************************************************
 *  File: api/system_about.go
 *  Description: HTTP API handlers for system, exposing GetSystemAbout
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
	"runtime"

	"github.com/gin-gonic/gin"
)

var (
	Version     = "3.7.1"
	BuildDate   = "2026-08-23"
	BuildNumber = "20260823.001"
)

// GetSystemAbout 获取系统关于信息
func GetSystemAbout(c *gin.Context) {
	// 系统基本信息
	systemInfo := gin.H{
		"name":         "HexLM",
		"version":      Version,
		"build_date":   BuildDate,
		"build_number": BuildNumber,
		"license":      "Enterprise",
		"environment":  getEnvironment(),
		"go_version":   runtime.Version(),
		"platform":     runtime.GOOS + "/" + runtime.GOARCH,
	}

	// 核心特性
	features := []gin.H{
		{"icon": "Shield", "title": "安全授权", "desc": "多重加密保护，防破解防盗用"},
		{"icon": "Zap", "title": "高性能", "desc": "毫秒级响应，支撑百万级并发"},
		{"icon": "Globe", "title": "全球部署", "desc": "多节点CDN加速，全球低延迟访问"},
		{"icon": "Users", "title": "多端支持", "desc": "支持Web、桌面、移动端SDK"},
	}

	// 技术栈
	techStack := []gin.H{
		{"name": "Vue", "version": "3.5.24", "category": "前端框架"},
		{"name": "TypeScript", "version": "5.9.3", "category": "开发语言"},
		{"name": "Tailwind CSS", "version": "3.4.19", "category": "CSS框架"},
		{"name": "Reka UI", "version": "2.7.0", "category": "UI组件"},
		{"name": "Go", "version": runtime.Version(), "category": "后端语言"},
		{"name": "Gin", "version": "1.11.0", "category": "Web框架"},
		{"name": "GORM", "version": "1.31.1", "category": "ORM"},
		{"name": "SQLite", "version": "3.45.1", "category": "数据库"},
	}

	// 团队信息
	teamMembers := []gin.H{
		{"name": "技术团队", "role": "核心开发与维护"},
		{"name": "产品团队", "role": "产品设计与迭代"},
		{"name": "运维团队", "role": "系统稳定性保障"},
		{"name": "客服团队", "role": "7x24小时支持"},
	}

	// 相关链接
	links := []gin.H{
		{"icon": "FileText", "title": "接口文档", "url": "/docs/api", "desc": "查看完整 API 定义与状态码"},
		{"icon": "MessageCircle", "title": "联调工具", "url": "/docs/tools", "desc": "在线调试接口请求与响应"},
		{"icon": "Github", "title": "SDK 下载", "url": "/docs/sdk", "desc": "查看多语言 SDK 支持情况"},
		{"icon": "Mail", "title": "更新日志", "url": "/system/changelog", "desc": "查看版本演进与功能变更"},
	}

	c.JSON(http.StatusOK, gin.H{
		"system_info":  systemInfo,
		"features":     features,
		"tech_stack":   techStack,
		"team_members": teamMembers,
		"links":        links,
	})
}

// getEnvironment 获取当前运行环境
func getEnvironment() string {
	if IsDebugMode() {
		return "Development"
	}
	return "Production"
}

// GetApiDocs 获取接口文档
