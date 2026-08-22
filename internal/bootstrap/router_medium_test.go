package bootstrap

import (
	"testing"

	"hexlm/config"
	"hexlm/internal/kit"

	"github.com/gin-gonic/gin"
)

func TestSetupMiddlewareAllowsNilLoggerAtDebugLevel(t *testing.T) {
	oldConfig := config.ConfigData
	oldLogger := kit.SugaredLogger
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Logging.Enabled = false
	config.ConfigData.Logging.Level = "debug"
	config.ConfigData.CORS.Enabled = true
	config.ConfigData.CSRF.Enabled = true
	kit.SugaredLogger = nil
	t.Cleanup(func() {
		config.ConfigData = oldConfig
		kit.SugaredLogger = oldLogger
	})

	gin.SetMode(gin.TestMode)
	r := gin.New()
	SetupMiddleware(r)
}
