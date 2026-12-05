/******************************************************************************
 *  File: api/system_docs_sdk.go
 *  Description: HTTP API handlers for system, exposing GetSdkDocs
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
	"fmt"
	"net/http"
	"os"
	"strings"

	"hexlm/config"

	"github.com/gin-gonic/gin"
)

const (
	// sdkVersion is the one version the four SDKs ship under; a test holds it to the Go SDK's.
	sdkVersion       = "1.0.1"
	sdkReleaseDate   = "2026-12-05"
	sdkRepositoryURL = "https://github.com/HexTTX/HexLM"
)

type sdkAssetStatFunc func(string) (os.FileInfo, error)

// sdkDownload says where the archive of one SDK comes from: this server's downloads/sdk
// directory when the operator put it there (an intranet deployment may not reach GitHub), else
// the GitHub release of this server's version, which carries the SDKs built for it. The size is
// known only for a local file.
func sdkDownload(id string, stat sdkAssetStatFunc) (url, size string, err error) {
	name := "hexlm-sdk-" + id + "-" + sdkVersion + ".zip"
	local := "/downloads/sdk/" + name
	info, err := stat(config.ResolvePath(strings.TrimPrefix(local, "/")))
	switch {
	case err == nil && !info.IsDir():
		return local, formatSDKSize(info.Size()), nil
	case err != nil && !os.IsNotExist(err):
		return "", "", fmt.Errorf("stat SDK archive %q: %w", local, err)
	}
	return sdkRepositoryURL + "/releases/download/v" + Version + "/" + name, "", nil
}

func formatSDKSize(bytes int64) string {
	switch {
	case bytes >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(bytes)/(1<<20))
	case bytes >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(bytes)/(1<<10))
	}
	return fmt.Sprintf("%d B", bytes)
}

// sdkCatalog describes each SDK as the download page shows it. The ids are also the guide's
// code example ids, which the page links to.
var sdkCatalog = []struct {
	id, name, language, icon, color, bg string
	features                            []string
}{
	{
		id: "go", name: "Go SDK", language: "Go 1.26+ · Windows / Linux / macOS",
		icon: "Terminal", color: "text-cyan-500", bg: "bg-cyan-500/10",
		features: []string{"纯 Go 实现，不依赖 hexlm.dll", "同机多开共用一个会话", "go get 或下载源码包", "context 控制超时与取消"},
	},
	{
		id: "cpp", name: "C++ / C 接口", language: "C++17 · Windows x86 / x64",
		icon: "Braces", color: "text-blue-500", bg: "bg-blue-500/10",
		features: []string{"hexlm.dll、导入库与静态库", "C 接口 stdcall，易语言、Delphi 可直接调", "静态运行库，不用装 VC 运行库", "入参与结果都是 JSON"},
	},
	{
		id: "csharp", name: "C# SDK", language: ".NET Framework 4.6.2+ / .NET 8+",
		icon: "Hash", color: "text-purple-500", bg: "bg-purple-500/10",
		features: []string{"强类型异步方法，结果对象不抛异常", "nupkg 内含 x86 与 x64 原生库", "AnyCPU 按进程位数自动加载", "无第三方依赖"},
	},
	{
		id: "python", name: "Python SDK", language: "Python 3.10+ · Windows x86 / x64",
		icon: "Code2", color: "text-yellow-500", bg: "bg-yellow-500/10",
		features: []string{"wheel 内含对应位数的 hexlm.dll", "dataclass 消息类型，带类型注解", "同步调用，失败抛 HexlmError", "无第三方依赖"},
	},
}

// GetSdkDocs answers the SDK download page: the four SDKs, how to install each, and their
// release history.
func GetSdkDocs(c *gin.Context) {
	sdkList := make([]gin.H, 0, len(sdkCatalog))
	for _, sdk := range sdkCatalog {
		url, size, err := sdkDownload(sdk.id, os.Stat)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "SDK 文档资源检查失败"})
			return
		}
		sdkList = append(sdkList, gin.H{
			"id": sdk.id, "name": sdk.name, "language": sdk.language, "icon": sdk.icon,
			"version": sdkVersion, "size": size, "updated": sdkReleaseDate,
			"features":     sdk.features,
			"download_url": url,
			"github_url":   sdkRepositoryURL + "/tree/main/sdk/" + sdk.id,
			"doc_url":      "/docs/guide?lang=" + sdk.id,
			"color":        sdk.color, "bg": sdk.bg,
		})
	}

	installCommands := []gin.H{
		{"language": "Go Modules", "command": "go get github.com/HexTTX/HexLM/sdk/go@v" + sdkVersion},
		{"language": "C++ (MSVC)", "command": `cl /std:c++17 /I include app.cpp x64\hexlm.lib`},
		{"language": "NuGet (C#)", "command": "dotnet add package HexLM.Sdk --version " + sdkVersion + " --source <解压目录>"},
		{"language": "pip (Python)", "command": "pip install hexlm_sdk-" + sdkVersion + "-py3-none-win_amd64.whl"},
	}

	changelog := []gin.H{
		{"tag": "IMPROVE", "sdk": "Go SDK", "version": "v" + sdkVersion, "desc": "启用 HTTP/2 与 180s 长连接复用；启动准入满载自动按服务端校正时间重试；支持跨平台 all 升级清单", "date": sdkReleaseDate},
		{"tag": "IMPROVE", "sdk": "C++ / C 接口", "version": "v" + sdkVersion, "desc": "WinHTTP 启用 HTTP/2 与连接句柄复用；启动准入满载按校正时钟退避重试；支持跨平台 all 升级清单与证书 Pin 空白裁剪", "date": sdkReleaseDate},
		{"tag": "IMPROVE", "sdk": "C# SDK", "version": "v" + sdkVersion, "desc": "升级内嵌 hexlm.dll 至 1.0.1；补齐 ReleaseManifest.Format 字段与 NuGet 包元数据", "date": sdkReleaseDate},
		{"tag": "IMPROVE", "sdk": "Python SDK", "version": "v" + sdkVersion, "desc": "升级内嵌 hexlm.dll 至 1.0.1；补齐 ReleaseManifest.format 字段、pyproject.toml 与 wheel 元数据", "date": sdkReleaseDate},
		{"tag": "NEW", "sdk": "Go SDK", "version": "v1.0.0", "desc": "按新终端协议重写：加密帧、续签与心跳，多开共用会话", "date": "2026-10-08"},
		{"tag": "NEW", "sdk": "C++ / C 接口", "version": "v1.0.0", "desc": "Windows 原生核心 hexlm.dll，C# 与 Python 共用", "date": "2026-10-08"},
		{"tag": "NEW", "sdk": "C# SDK", "version": "v1.0.0", "desc": "包装 hexlm.dll，同时支持 .NET Framework 与 .NET 8", "date": "2026-10-08"},
		{"tag": "NEW", "sdk": "Python SDK", "version": "v1.0.0", "desc": "ctypes 包装 hexlm.dll，x86 与 x64 各出一个 wheel", "date": "2026-10-08"},
	}

	c.JSON(http.StatusOK, gin.H{
		"sdk_list":         sdkList,
		"install_commands": installCommands,
		"changelog":        changelog,
	})
}
