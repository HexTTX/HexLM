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
	sdkReleaseVersion = "0.1.0"
	sdkReleaseDate    = "2026-06-27"
	sdkRepositoryURL  = "https://github.com/HexLM/HexLM"
)

type sdkAssetStatFunc func(string) (os.FileInfo, error)

func sdkDownloadURL(relativePath string, stat sdkAssetStatFunc) (string, error) {
	if relativePath == "" {
		return "", nil
	}

	fullPath := config.ResolvePath(strings.TrimPrefix(relativePath, "/"))
	fileInfo, err := stat(fullPath)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", fmt.Errorf("stat SDK asset %q: %w", relativePath, err)
	}
	if fileInfo.IsDir() {
		return "", nil
	}
	return relativePath, nil
}

func GetSdkDocs(c *gin.Context) {
	sdkDownloads := []struct {
		id           string
		relativePath string
	}{
		{id: "csharp", relativePath: "/downloads/sdk/XlmRuntime-csharp-" + sdkReleaseVersion + ".zip"},
		{id: "cpp", relativePath: "/downloads/sdk/XlmRuntime-cpp-" + sdkReleaseVersion + ".zip"},
		{id: "python", relativePath: "/downloads/sdk/XlmRuntime-python-" + sdkReleaseVersion + ".zip"},
		{id: "go", relativePath: "/downloads/sdk/XlmRuntime-go-" + sdkReleaseVersion + ".zip"},
	}
	downloadURLs := make(map[string]string, len(sdkDownloads))
	for _, sdk := range sdkDownloads {
		downloadURL, err := sdkDownloadURL(sdk.relativePath, os.Stat)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "SDK 文档资源检查失败"})
			return
		}
		downloadURLs[sdk.id] = downloadURL
	}

	sdkList := []gin.H{
		{
			"id": "csharp", "name": "C# SDK", "language": "C# / .NET 10",
			"icon": "Hash", "version": sdkReleaseVersion, "size": "79KB", "updated": sdkReleaseDate,
			"features":     []string{"Blake3 + HMAC", "config signature", "response signature", "AES-GCM + X25519"},
			"download_url": downloadURLs["csharp"],
			"github_url":   sdkRepositoryURL,
			"doc_url":      "/docs/sdk/csharp",
			"color":        "text-purple-500", "bg": "bg-purple-500/10",
		},
		{
			"id": "cpp", "name": "C++ SDK", "language": "C++ 17+",
			"icon": "Braces", "version": sdkReleaseVersion, "size": "199KB", "updated": sdkReleaseDate,
			"features":     []string{"DLL + static lib", "x86/x64", "zero deps", "29 tests"},
			"download_url": downloadURLs["cpp"],
			"github_url":   sdkRepositoryURL,
			"doc_url":      "/docs/sdk/cpp",
			"color":        "text-blue-500", "bg": "bg-blue-500/10",
		},
		{
			"id": "python", "name": "Python SDK", "language": "Python 3.11+",
			"icon": "Code2", "version": sdkReleaseVersion, "size": "28KB", "updated": sdkReleaseDate,
			"features":     []string{"pip install", "Blake3 / SHA256", "33 tests", "example"},
			"download_url": downloadURLs["python"],
			"github_url":   sdkRepositoryURL,
			"doc_url":      "/docs/sdk/python",
			"color":        "text-yellow-500", "bg": "bg-yellow-500/10",
		},
		{
			"id": "go", "name": "Go SDK", "language": "Go 1.21+",
			"icon": "Terminal", "version": sdkReleaseVersion, "size": "32KB", "updated": sdkReleaseDate,
			"features":     []string{"go get", "concurrent safe", "AES-GCM + X25519", "30 tests"},
			"download_url": downloadURLs["go"],
			"github_url":   sdkRepositoryURL,
			"doc_url":      "/docs/sdk/go",
			"color":        "text-cyan-500", "bg": "bg-cyan-500/10",
		},
	}

	installCommands := []gin.H{
		{"language": "NuGet (C#)", "command": "dotnet add package XlmRuntime"},
		{"language": "vcpkg (C++)", "command": "vcpkg install xlm-runtime"},
		{"language": "pip (Python)", "command": "pip install xlm-runtime"},
		{"language": "Go Modules", "command": "go get github.com/hexlm/xlm-runtime"},
	}

	changelog := []gin.H{
		{"tag": "NEW", "sdk": "Go SDK", "version": "v" + sdkReleaseVersion, "desc": "First release with 16 API methods and 3 encryption modes", "date": sdkReleaseDate},
		{"tag": "NEW", "sdk": "Python SDK", "version": "v" + sdkReleaseVersion, "desc": "First release with Lightweight/Static/Dynamic encryption", "date": "2026-06-26"},
		{"tag": "NEW", "sdk": "C# SDK", "version": "v" + sdkReleaseVersion, "desc": "First release with .NET 10 support, 34 unit tests", "date": "2026-06-25"},
		{"tag": "NEW", "sdk": "C++ SDK", "version": "v" + sdkReleaseVersion, "desc": "Refactored C ABI to 16 methods, config + response signature", "date": "2026-06-25"},
	}

	c.JSON(http.StatusOK, gin.H{
		"sdk_list":         sdkList,
		"install_commands": installCommands,
		"changelog":        changelog,
	})
}
