package bootstrap

import (
	"os"
	"testing"

	"hexlm/config"
	"hexlm/database/core"
	"hexlm/internal/kit/queue"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestInitQueueRegistersClientLoginLogHandler(t *testing.T) {
	source, err := os.ReadFile("bootstrap.go")
	require.NoError(t, err)

	require.Contains(t, string(source), "services.RegisterClientLoginLogQueueHandler()")
}

func TestInitGinModeRejectsInvalidConfiguration(t *testing.T) {
	t.Setenv("GIN_MODE", "invalid")
	require.Error(t, InitGinMode())
}

func TestInitGinModeDefaultsToRelease(t *testing.T) {
	t.Setenv("GIN_MODE", "")
	require.NoError(t, InitGinMode())
	require.Equal(t, gin.ReleaseMode, gin.Mode())
}

func TestInitQueueReturnsConfigurationErrors(t *testing.T) {
	oldConfig := config.ConfigData
	oldGlobal := queue.Global
	config.ConfigData = config.DefaultConfig()
	config.ConfigData.Queue.Driver = "invalid"
	queue.Global = nil
	t.Cleanup(func() {
		config.ConfigData = oldConfig
		queue.Global = oldGlobal
	})

	oldDB := core.DB
	core.DB = nil
	t.Cleanup(func() { core.DB = oldDB })

	require.Error(t, InitQueue())
}
