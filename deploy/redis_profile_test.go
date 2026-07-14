package deploy_test

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestMySQLComposeProfilesRequireHealthyRedis(t *testing.T) {
	for _, path := range []string{"compose/docker-compose.yml", "compose/docker-compose.local.yml"} {
		t.Run(path, func(t *testing.T) {
			compose := readCompose(t, path)
			services := compose["services"].(map[string]interface{})
			hexlm := services["hexlm"].(map[string]interface{})
			redisService, ok := services["redis"]
			require.True(t, ok, "mysql compose profile must include redis service")
			redis := redisService.(map[string]interface{})

			env := hexlm["environment"].(map[string]interface{})
			require.Equal(t, "${REDIS_ENABLED:-true}", env["REDIS_ENABLED"])
			require.Equal(t, "${REDIS_REQUIRED:-true}", env["REDIS_REQUIRED"])
			require.Equal(t, "${REDIS_ADDR:-redis:6379}", env["REDIS_ADDR"])
			require.Equal(t, "${REDIS_PASSWORD:-hexlm-redis-change-me}", env["REDIS_PASSWORD"])

			dependencies := hexlm["depends_on"].(map[string]interface{})
			redisDependency := dependencies["redis"].(map[string]interface{})
			require.Equal(t, "service_healthy", redisDependency["condition"])

			require.Equal(t, "redis:7.4-alpine", redis["image"])
			require.NotEmpty(t, redis["healthcheck"])
			require.NotEmpty(t, redis["volumes"])
			require.NotEmpty(t, redis["mem_limit"])
		})
	}
}

func TestEnvironmentExamplesSeparateRedisProductionAndSQLiteFallback(t *testing.T) {
	mysqlEnv := readText(t, "env/.env.example")
	require.Contains(t, mysqlEnv, "REDIS_ENABLED=true")
	require.Contains(t, mysqlEnv, "REDIS_REQUIRED=true")
	require.Contains(t, mysqlEnv, "REDIS_ADDR=redis:6379")
	require.Contains(t, mysqlEnv, "REDIS_PASSWORD=hexlm-redis-change-me")

	sqliteEnv := readText(t, "env/.env.sqlite.example")
	require.Contains(t, sqliteEnv, "REDIS_ENABLED=false")
	require.Contains(t, sqliteEnv, "REDIS_REQUIRED=false")
	require.NotContains(t, sqliteEnv, "REDIS_REQUIRED=true")
}

func TestDeploymentDocsDescribeRedisBackedMySQLProfile(t *testing.T) {
	deployment := readText(t, "../docs/DEPLOYMENT.md")
	require.Contains(t, deployment, "MySQL Compose 默认启动 Redis")
	require.Contains(t, deployment, "SQLite 轻量部署仍默认使用进程内缓存")

	configuration := readText(t, "../docs/CONFIGURATION.md")
	require.Contains(t, configuration, "`REDIS_REQUIRED`")
	require.Contains(t, configuration, "MySQL Docker Compose")
}

func TestNginxRegisterRateLimitExampleProtectsBeforeApplication(t *testing.T) {
	nginx := readText(t, "nginx/hexlm.conf")
	require.Contains(t, nginx, "limit_req_zone $binary_remote_addr zone=hexlm_register:10m rate=1r/m;")
	require.Contains(t, nginx, "location = /client/register")
	require.Contains(t, nginx, "limit_req zone=hexlm_register;")
	require.NotContains(t, nginx, "limit_req zone=hexlm_register burst=")
	require.Contains(t, nginx, "limit_conn_zone $binary_remote_addr zone=hexlm_per_ip:10m;")
	require.Contains(t, nginx, "limit_req_zone $binary_remote_addr zone=hexlm_api:10m rate=20r/s;")
	require.Contains(t, nginx, "limit_conn zone=hexlm_per_ip 10;")
	require.Contains(t, nginx, "limit_req zone=hexlm_api burst=40 nodelay;")
	require.Contains(t, nginx, "proxy_set_header X-Real-IP $remote_addr;")

	deployment := readText(t, "../docs/DEPLOYMENT.md")
	require.Contains(t, deployment, "deploy/nginx/hexlm.conf")
	require.Contains(t, deployment, "最多 10 个并发连接")
}

func readCompose(t *testing.T, path string) map[string]interface{} {
	t.Helper()
	content := readText(t, path)
	var parsed map[string]interface{}
	require.NoError(t, yaml.Unmarshal([]byte(content), &parsed))
	return parsed
}

func readText(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	require.NoError(t, err)
	return strings.ReplaceAll(string(content), "\r\n", "\n")
}
