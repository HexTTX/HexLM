package bootstrap

import (
	"hexlm/config"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestStaticFallbackServesEmbeddedFrontendIndex(t *testing.T) {
	gin.SetMode(gin.TestMode)
	restore := setEmbeddedFrontendFSForTest(embeddedFrontendFixture())
	defer restore()

	router := gin.New()
	registerStaticAndFallback(router)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/dashboard/apps", nil)
	router.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)
	require.Contains(t, recorder.Body.String(), "embedded-index")
	require.Contains(t, recorder.Header().Get("Content-Type"), "text/html")
	require.Equal(t, frontendIndexCacheControl, recorder.Header().Get("Cache-Control"))
	require.Equal(t, "no-cache", recorder.Header().Get("Pragma"))
	require.Equal(t, "0", recorder.Header().Get("Expires"))
}

func TestStaticFallbackServesEmbeddedAssetsAndFavicon(t *testing.T) {
	gin.SetMode(gin.TestMode)
	restore := setEmbeddedFrontendFSForTest(embeddedFrontendFixture())
	defer restore()

	router := gin.New()
	registerStaticAndFallback(router)

	assetRecorder := httptest.NewRecorder()
	assetRequest := httptest.NewRequest(http.MethodGet, "/assets/app.js", nil)
	router.ServeHTTP(assetRecorder, assetRequest)

	require.Equal(t, http.StatusOK, assetRecorder.Code)
	require.Equal(t, "console.log('embedded')", assetRecorder.Body.String())
	require.Equal(t, immutableFrontendAssetCacheControl, assetRecorder.Header().Get("Cache-Control"))

	headRecorder := httptest.NewRecorder()
	headRequest := httptest.NewRequest(http.MethodHead, "/assets/app.js", nil)
	router.ServeHTTP(headRecorder, headRequest)

	require.Equal(t, http.StatusOK, headRecorder.Code)
	require.Empty(t, headRecorder.Body.String())
	require.Equal(t, immutableFrontendAssetCacheControl, headRecorder.Header().Get("Cache-Control"))
	require.Contains(t, headRecorder.Header().Get("Content-Type"), "javascript")

	faviconRecorder := httptest.NewRecorder()
	faviconRequest := httptest.NewRequest(http.MethodGet, "/favicon.ico", nil)
	router.ServeHTTP(faviconRecorder, faviconRequest)

	require.Equal(t, http.StatusOK, faviconRecorder.Code)
	require.Equal(t, "ico", faviconRecorder.Body.String())

	svgRecorder := httptest.NewRecorder()
	svgRequest := httptest.NewRequest(http.MethodGet, "/HexLM.svg", nil)
	router.ServeHTTP(svgRecorder, svgRequest)

	require.Equal(t, http.StatusOK, svgRecorder.Code)
	require.Equal(t, "<svg>hexlm</svg>", svgRecorder.Body.String())
	require.Contains(t, svgRecorder.Header().Get("Content-Type"), "image/svg+xml")
}

func TestStaticFallbackKeepsAPIPrefixesAsJSON404(t *testing.T) {
	gin.SetMode(gin.TestMode)
	restore := setEmbeddedFrontendFSForTest(embeddedFrontendFixture())
	defer restore()

	router := gin.New()
	registerStaticAndFallback(router)

	for _, requestPath := range []string{"/api/missing", "/auth/missing", "/client/missing"} {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, requestPath, nil)
		router.ServeHTTP(recorder, request)

		require.Equal(t, http.StatusNotFound, recorder.Code, requestPath)
		require.Contains(t, recorder.Header().Get("Content-Type"), "application/json", requestPath)
		require.JSONEq(t, `{"error":"Not found"}`, recorder.Body.String(), requestPath)
	}
}

func TestStaticFallbackUsesExternalWebDirWhenEmbeddedAssetsAreAbsent(t *testing.T) {
	gin.SetMode(gin.TestMode)
	restoreEmbedded := setEmbeddedFrontendFSForTest(nil)
	defer restoreEmbedded()
	restoreConfig := setConfigDirForTest(t.TempDir())
	defer restoreConfig()

	webDir := config.GetWebDir()
	require.NoError(t, os.MkdirAll(filepath.Join(webDir, "assets"), 0755))
	require.NoError(t, os.WriteFile(filepath.Join(webDir, "index.html"), []byte("<html>external-index</html>"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(webDir, "assets", "external.js"), []byte("console.log('external')"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(webDir, "HexLM.svg"), []byte("<svg>external</svg>"), 0644))

	router := gin.New()
	registerStaticAndFallback(router)

	indexRecorder := httptest.NewRecorder()
	indexRequest := httptest.NewRequest(http.MethodGet, "/agent/home", nil)
	router.ServeHTTP(indexRecorder, indexRequest)

	require.Equal(t, http.StatusOK, indexRecorder.Code)
	require.Contains(t, indexRecorder.Body.String(), "external-index")
	require.Equal(t, frontendIndexCacheControl, indexRecorder.Header().Get("Cache-Control"))
	require.Equal(t, "no-cache", indexRecorder.Header().Get("Pragma"))
	require.Equal(t, "0", indexRecorder.Header().Get("Expires"))

	assetRecorder := httptest.NewRecorder()
	assetRequest := httptest.NewRequest(http.MethodGet, "/assets/external.js", nil)
	router.ServeHTTP(assetRecorder, assetRequest)

	require.Equal(t, http.StatusOK, assetRecorder.Code)
	require.Equal(t, "console.log('external')", assetRecorder.Body.String())
	require.Equal(t, immutableFrontendAssetCacheControl, assetRecorder.Header().Get("Cache-Control"))

	headRecorder := httptest.NewRecorder()
	headRequest := httptest.NewRequest(http.MethodHead, "/assets/external.js", nil)
	router.ServeHTTP(headRecorder, headRequest)

	require.Equal(t, http.StatusOK, headRecorder.Code)
	require.Empty(t, headRecorder.Body.String())
	require.Equal(t, immutableFrontendAssetCacheControl, headRecorder.Header().Get("Cache-Control"))

	svgRecorder := httptest.NewRecorder()
	svgRequest := httptest.NewRequest(http.MethodGet, "/HexLM.svg", nil)
	router.ServeHTTP(svgRecorder, svgRequest)

	require.Equal(t, http.StatusOK, svgRecorder.Code)
	require.Equal(t, "<svg>external</svg>", svgRecorder.Body.String())
	require.Contains(t, svgRecorder.Header().Get("Content-Type"), "image/svg+xml")
}

func embeddedFrontendFixture() fstest.MapFS {
	return fstest.MapFS{
		"index.html": {
			Data: []byte("<html>embedded-index</html>"),
		},
		"assets/app.js": {
			Data: []byte("console.log('embedded')"),
		},
		"favicon.ico": {
			Data: []byte("ico"),
		},
		"HexLM.svg": {
			Data: []byte("<svg>hexlm</svg>"),
		},
	}
}

func setEmbeddedFrontendFSForTest(fsys fs.FS) func() {
	previous := embeddedFrontendFS
	SetEmbeddedFrontendFS(fsys)
	return func() {
		SetEmbeddedFrontendFS(previous)
	}
}

func setConfigDirForTest(configDir string) func() {
	previousConfigPath := config.ConfigPath
	config.ConfigPath = filepath.Join(configDir, "config.yaml")
	return func() {
		config.ConfigPath = previousConfigPath
	}
}
