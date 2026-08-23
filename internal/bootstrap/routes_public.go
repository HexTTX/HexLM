/******************************************************************************
 *  File: internal/bootstrap/routes_public.go
 *  Description: Startup bootstrap for routes public, exposing SetEmbeddedFrontendFS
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
	"bytes"
	"context"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"hexlm/api"
	"hexlm/config"
	"hexlm/database/core"
	"hexlm/internal/middleware"
	"hexlm/internal/pressuretest"

	"github.com/gin-gonic/gin"
)

var embeddedFrontendFS fs.FS

const immutableFrontendAssetCacheControl = "public, max-age=31536000, immutable"
const frontendIndexCacheControl = "no-cache, no-store, must-revalidate"

// SetEmbeddedFrontendFS sets the optional frontend asset filesystem embedded by the root server binary.
func SetEmbeddedFrontendFS(fsys fs.FS) {
	embeddedFrontendFS = fsys
}

// registerPublicRoutes 注册剩余的公开路由
//
// 包含：
//   - 文档接口（/api/docs/*）
//   - 支付回调（由 api.RegisterPaymentCallbackRoutes 注册）
//   - 销售页面（由 api.RegisterShopRoutes 注册）
//   - 健康检查（/ping、/health、/ready）
//   - 静态资源 + SPA 兜底（/assets、/favicon.ico、/downloads、NoRoute）
func registerPublicRoutes(r *gin.Engine) {
	registerDocsRoutes(r)
	api.RegisterPaymentCallbackRoutes(r)
	api.RegisterShopRoutes(r)
	registerHealthRoutes(r)
	registerStaticAndFallback(r)
}

func registerDocsRoutes(r *gin.Engine) {
	docs := r.Group("/api/docs")
	docs.Use(middleware.GlobalRateLimitMiddleware(100*time.Millisecond, 30))
	{
		docs.GET("/api", api.GetApiDocs)
		docs.GET("/sdk", api.GetSdkDocs)
		docs.GET("/guide", api.GetGuideDocs)
	}
}

func registerHealthRoutes(r *gin.Engine) {
	r.GET("/ping", middleware.GlobalRateLimitMiddleware(100*time.Millisecond, 30), func(c *gin.Context) {
		c.JSON(200, gin.H{"message": "pong"})
	})

	// 存活探针：服务是否存活
	r.GET("/health", middleware.GlobalRateLimitMiddleware(100*time.Millisecond, 30), func(c *gin.Context) {
		pressureConfig := pressuretest.LoadConfig()
		if pressureConfig.MatchesPreflightRunID(c.Query("pressure_preflight")) {
			c.JSON(http.StatusOK, gin.H{
				"status":    "ok",
				"client_ip": c.ClientIP(),
			})
			return
		}
		c.JSON(200, gin.H{
			"status":    "ok",
			"timestamp": time.Now().Unix(),
		})
	})

	// 就绪探针：服务是否就绪（检查数据库连接）
	r.GET("/ready", middleware.GlobalRateLimitMiddleware(200*time.Millisecond, 20), func(c *gin.Context) {
		if err := checkDatabaseReadiness(c.Request.Context()); err != nil {
			c.JSON(503, gin.H{
				"status": "not_ready",
				"error":  "database ping failed",
			})
			return
		}

		c.JSON(200, gin.H{
			"status":    "ready",
			"timestamp": time.Now().Unix(),
		})
	})
}

func checkDatabaseReadiness(ctx context.Context) error {
	sqlDB, err := core.DB.DB()
	if err != nil {
		return err
	}
	return sqlDB.PingContext(ctx)
}

// registerStaticAndFallback 注册前端静态资源、下载目录与 SPA 路由兜底
func registerStaticAndFallback(r *gin.Engine) {
	downloadsDir := config.ResolvePath("downloads")
	if downloadsStat, err := os.Stat(downloadsDir); err == nil && downloadsStat.IsDir() {
		r.Static("/downloads", downloadsDir)
	}

	if frontendFSHasIndex(embeddedFrontendFS) {
		registerEmbeddedFrontend(r, embeddedFrontendFS)
		return
	}

	registerExternalFrontend(r)
}

func frontendFSHasIndex(fsys fs.FS) bool {
	if fsys == nil {
		return false
	}
	stat, err := fs.Stat(fsys, "index.html")
	return err == nil && !stat.IsDir()
}

func registerEmbeddedFrontend(r *gin.Engine, frontendFS fs.FS) {
	if assetsFS, err := fs.Sub(frontendFS, "assets"); err == nil {
		registerImmutableFrontendAssets(r, http.StripPrefix("/assets/", http.FileServer(http.FS(assetsFS))))
	}
	registerEmbeddedFrontendFile(r, frontendFS, "/favicon.ico", "favicon.ico")
	registerEmbeddedFrontendFile(r, frontendFS, "/HexLM.svg", "HexLM.svg")

	r.NoRoute(func(c *gin.Context) {
		if isReservedPublicPath(c.Request.URL.Path) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Not found"})
			return
		}
		serveFrontendIndexFSFile(c, frontendFS)
	})
}

func registerEmbeddedFrontendFile(r *gin.Engine, frontendFS fs.FS, routePath string, filename string) {
	if stat, err := fs.Stat(frontendFS, filename); err == nil && !stat.IsDir() {
		r.GET(routePath, func(c *gin.Context) {
			serveFrontendFSFile(c, frontendFS, filename)
		})
	}
}

func registerExternalFrontend(r *gin.Engine) {
	webDir := config.GetWebDir()
	indexFile := filepath.Join(webDir, "index.html")
	assetsDir := filepath.Join(webDir, "assets")

	webStat, err := os.Stat(webDir)
	if err != nil || !webStat.IsDir() {
		return
	}

	if assetsStat, err := os.Stat(assetsDir); err == nil && assetsStat.IsDir() {
		registerImmutableFrontendAssets(r, http.StripPrefix("/assets/", http.FileServer(http.Dir(assetsDir))))
	}
	registerExternalFrontendFile(r, webDir, "/favicon.ico", "favicon.ico")
	registerExternalFrontendFile(r, webDir, "/HexLM.svg", "HexLM.svg")

	// SPA 路由支持：所有未匹配的路由返回 index.html
	r.NoRoute(func(c *gin.Context) {
		// API 请求返回 404
		if isReservedPublicPath(c.Request.URL.Path) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Not found"})
			return
		}
		if !core.IsRuntimeInstalled() {
			serveFrontendIndexFile(c, indexFile)
			return
		}
		serveFrontendIndexFile(c, indexFile)
	})
}

func registerImmutableFrontendAssets(r *gin.Engine, handler http.Handler) {
	serveAsset := func(c *gin.Context) {
		c.Header("Cache-Control", immutableFrontendAssetCacheControl)
		handler.ServeHTTP(c.Writer, c.Request)
	}
	r.GET("/assets/*filepath", serveAsset)
	r.HEAD("/assets/*filepath", serveAsset)
}

func registerExternalFrontendFile(r *gin.Engine, webDir string, routePath string, filename string) {
	filePath := filepath.Join(webDir, filename)
	if stat, err := os.Stat(filePath); err == nil && !stat.IsDir() {
		r.StaticFile(routePath, filePath)
	}
}

func isReservedPublicPath(requestPath string) bool {
	for _, prefix := range []string{"/api", "/auth", "/client", "/assets", "/downloads"} {
		if requestPath == prefix || strings.HasPrefix(requestPath, prefix+"/") {
			return true
		}
	}
	return false
}

func serveFrontendFSFile(c *gin.Context, frontendFS fs.FS, filename string) {
	data, err := fs.ReadFile(frontendFS, filename)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Not found"})
		return
	}

	modTime := time.Time{}
	if stat, err := fs.Stat(frontendFS, filename); err == nil {
		modTime = stat.ModTime()
	}
	http.ServeContent(c.Writer, c.Request, path.Base(filename), modTime, bytes.NewReader(data))
}

func serveFrontendIndexFSFile(c *gin.Context, frontendFS fs.FS) {
	setFrontendIndexCacheHeaders(c)
	serveFrontendFSFile(c, frontendFS, "index.html")
}

func serveFrontendIndexFile(c *gin.Context, indexFile string) {
	setFrontendIndexCacheHeaders(c)
	c.File(indexFile)
}

func setFrontendIndexCacheHeaders(c *gin.Context) {
	c.Header("Cache-Control", frontendIndexCacheControl)
	c.Header("Pragma", "no-cache")
	c.Header("Expires", "0")
}
