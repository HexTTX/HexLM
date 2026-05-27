package api

import (
	"net/http"
	"os"
	"strings"

	"hexmlm/config"

	"github.com/gin-gonic/gin"
)

// GetSdkDocs 获取 SDK 文档
func GetSdkDocs(c *gin.Context) {
	sdkDownloadURL := func(relativePath string) string {
		if relativePath == "" {
			return ""
		}

		fullPath := config.ResolvePath(strings.TrimPrefix(relativePath, "/"))
		if stat, err := os.Stat(fullPath); err == nil && !stat.IsDir() {
			return relativePath
		}

		return ""
	}

	// SDK 列表
	sdkList := []gin.H{
		{
			"id": "csharp", "name": "C# SDK", "language": "C# / .NET 6+",
			"icon": "Hash", "version": "2.0.1", "size": "128KB", "updated": "2025-12-28",
			"features":     []string{"NuGet 包", "强类型", "异步方法", "Unity/WPF 支持"},
			"download_url": sdkDownloadURL("/downloads/sdk/HexLM-csharp-2.0.1.zip"),
			"github_url":   "https://github.com/HexLM/sdk-csharp",
			"doc_url":      "/docs/sdk/csharp",
			"color":        "text-purple-500", "bg": "bg-purple-500/10",
		},
		{
			"id": "cpp", "name": "C++ SDK", "language": "C++ 17+",
			"icon": "Braces", "version": "1.8.0", "size": "256KB", "updated": "2025-12-20",
			"features":     []string{"跨平台", "Header-Only", "零依赖", "高性能"},
			"download_url": sdkDownloadURL("/downloads/sdk/HexLM-cpp-1.8.0.zip"),
			"github_url":   "https://github.com/HexLM/sdk-cpp",
			"doc_url":      "/docs/sdk/cpp",
			"color":        "text-blue-500", "bg": "bg-blue-500/10",
		},
		{
			"id": "python", "name": "Python SDK", "language": "Python 3.8+",
			"icon": "Code2", "version": "2.0.3", "size": "32KB", "updated": "2025-12-25",
			"features":     []string{"异步支持 (asyncio)", "类型注解", "pip 安装", "完整日志"},
			"download_url": sdkDownloadURL("/downloads/sdk/HexLM-python-2.0.3.zip"),
			"github_url":   "https://github.com/HexLM/sdk-python",
			"doc_url":      "/docs/sdk/python",
			"color":        "text-yellow-500", "bg": "bg-yellow-500/10",
		},
		{
			"id": "go", "name": "Go SDK", "language": "Go 1.18+",
			"icon": "Terminal", "version": "1.5.2", "size": "28KB", "updated": "2025-12-18",
			"features":     []string{"Go Modules", "并发安全", "零依赖", "高性能"},
			"download_url": sdkDownloadURL("/downloads/sdk/HexLM-go-1.5.2.zip"),
			"github_url":   "https://github.com/HexLM/sdk-go",
			"doc_url":      "/docs/sdk/go",
			"color":        "text-cyan-500", "bg": "bg-cyan-500/10",
		},
		{
			"id": "e", "name": "易语言 SDK", "language": "易语言 5.9+",
			"icon": "FileCode", "version": "1.2.0", "size": "512KB", "updated": "2025-12-15",
			"features":     []string{"模块封装", "静态编译", "中文接口", "完整示例"},
			"download_url": sdkDownloadURL("/downloads/sdk/HexLM-e-1.2.0.zip"),
			"github_url":   "",
			"doc_url":      "/docs/sdk/e",
			"color":        "text-green-500", "bg": "bg-green-500/10",
		},
		{
			"id": "delphi", "name": "Delphi SDK", "language": "Delphi 10+",
			"icon": "Gem", "version": "1.0.0", "size": "96KB", "updated": "2025-12-10",
			"features":     []string{"VCL/FMX 支持", "Unicode", "线程安全", "静态链接"},
			"download_url": sdkDownloadURL("/downloads/sdk/HexLM-delphi-1.0.0.zip"),
			"github_url":   "",
			"doc_url":      "/docs/sdk/delphi",
			"color":        "text-red-500", "bg": "bg-red-500/10",
		},
	}

	// 安装命令
	installCommands := []gin.H{
		{"language": "NuGet (C#)", "command": "dotnet add package HexLM"},
		{"language": "vcpkg (C++)", "command": "vcpkg install HexLM"},
		{"language": "pip (Python)", "command": "pip install HexLM"},
		{"language": "Go Modules", "command": "go get github.com/HexLM/sdk-go"},
	}

	// 版本历史
	changelog := []gin.H{
		{"tag": "NEW", "sdk": "C# SDK", "version": "v2.0.1", "desc": "新增 Unity 2022 LTS 支持，优化异步方法", "date": "2025-12-28"},
		{"tag": "FIX", "sdk": "Python SDK", "version": "v2.0.3", "desc": "修复异步请求超时问题", "date": "2025-12-25"},
		{"tag": "NEW", "sdk": "C++ SDK", "version": "v1.8.0", "desc": "新增 Linux ARM64 支持", "date": "2025-12-20"},
		{"tag": "FIX", "sdk": "Go SDK", "version": "v1.5.2", "desc": "修复并发场景下的竞态条件", "date": "2025-12-18"},
	}

	c.JSON(http.StatusOK, gin.H{
		"sdk_list":         sdkList,
		"install_commands": installCommands,
		"changelog":        changelog,
	})
}
