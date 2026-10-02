package bootstrap

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestStoreAddressMovesRetiredLinksAndServesThePage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	require.NoError(t, kit.InitLogger("", "error", false))
	oldDB, oldConfig, oldLimiter := core.DB, config.ConfigData, kit.CurrentRateLimiter()
	t.Cleanup(func() {
		core.DB, config.ConfigData = oldDB, oldConfig
		kit.SetGlobalRateLimiter(oldLimiter)
	})
	config.ConfigData = config.DefaultConfig()
	kit.InitRateLimiter(true, "token_bucket", 1000, 1000, time.Minute)
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.App{}, &models.StoreLink{}))
	core.DB = db
	restore := setEmbeddedFrontendFSForTest(embeddedFrontendFixture())
	defer restore()

	now := time.Now()
	agent := "agent-1"
	ownerKey, agentKey := models.StoreLinkActiveKey("line-1", nil), models.StoreLinkActiveKey("line-1", &agent)
	require.NoError(t, db.Create(&models.App{AppID: "line-1", UserID: "owner-1", Name: "绘图工坊"}).Error)
	for _, link := range []models.StoreLink{
		{StoreID: "stOwnerCurrent0001", AppID: "line-1", Status: models.StoreLinkActive, ActiveKey: &ownerKey, CreatedAt: now},
		{StoreID: "stAgentCurrent0001", AppID: "line-1", AgentID: &agent, Status: models.StoreLinkActive, ActiveKey: &agentKey, CreatedAt: now},
		{StoreID: "stAgentRetired0001", AppID: "line-1", AgentID: &agent, Status: models.StoreLinkRetired, CreatedAt: now},
	} {
		require.NoError(t, db.Create(&link).Error)
	}

	router := gin.New()
	registerPublicRoutes(router)
	get := func(path string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		return recorder
	}

	moved := get("/store/stAgentRetired0001?from=qr")
	require.Equal(t, http.StatusMovedPermanently, moved.Code)
	require.Equal(t, "/store/stAgentCurrent0001?from=qr", moved.Header().Get("Location"))

	current := get("/store/stAgentCurrent0001")
	require.Equal(t, http.StatusOK, current.Code)
	require.Equal(t, "<html>embedded-index</html>", current.Body.String())
	require.Contains(t, current.Header().Get("Cache-Control"), "no-cache")

	unknown := get("/store/stNoSuchLink000001")
	require.Equal(t, http.StatusNotFound, unknown.Code)
	require.Equal(t, "<html>embedded-index</html>", unknown.Body.String(), "the page says the store is not there")

	// Page loads past the burst are turned away with a real 429, from a bucket of their own.
	status := 0
	for range 40 {
		if status = get("/store/stOwnerCurrent0001").Code; status == http.StatusTooManyRequests {
			break
		}
	}
	require.Equal(t, http.StatusTooManyRequests, status)
	allowed, err := kit.CurrentRateLimiter().AllowWithLimit(t.Context(), "192.0.2.1", 2*time.Second, 10)
	require.NoError(t, err)
	require.True(t, allowed, "the console's own bucket for the address is untouched")
}
