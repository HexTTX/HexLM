package deploy_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAppContainerDefinesHealthcheckAndGracefulStopBudget(t *testing.T) {
	dockerfile, err := os.ReadFile(filepath.Join("..", "Dockerfile"))
	require.NoError(t, err)
	require.Contains(t, string(dockerfile), "HEALTHCHECK ")
	require.Contains(t, string(dockerfile), "/health")

	composeFiles := []string{
		"compose/docker-compose.yml",
		"compose/docker-compose.local.yml",
		"compose/docker-compose.postgres.yml",
		"compose/docker-compose.sqlite.yml",
		"compose/docker-compose.sqlite.local.yml",
		"compose/docker-compose.external.yml",
	}
	for _, path := range composeFiles {
		compose := readCompose(t, path)
		services := compose["services"].(map[string]interface{})
		hexlm := services["hexlm"].(map[string]interface{})
		require.Equal(t, "35s", hexlm["stop_grace_period"], path)
		healthcheck, ok := hexlm["healthcheck"].(map[string]interface{})
		require.True(t, ok, "missing healthcheck in %s", path)
		require.NotEmpty(t, healthcheck["test"], path)
	}
}
