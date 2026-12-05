/******************************************************************************
 *  File: deploy/redis_profile_test.go
 *  Description: Unit tests for redis_profile module
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-07-08
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package deploy_test

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"hexlm/config"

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

func TestPostgresComposeProfileUsesHealthyPostgresAndRedis(t *testing.T) {
	compose := readCompose(t, "compose/docker-compose.postgres.yml")
	services := compose["services"].(map[string]interface{})
	hexlm := services["hexlm"].(map[string]interface{})
	migration := services["dbmigrate"].(map[string]interface{})
	postgres := services["postgres"].(map[string]interface{})

	for name, service := range map[string]map[string]interface{}{
		"hexlm":     hexlm,
		"dbmigrate": migration,
	} {
		env := service["environment"].(map[string]interface{})
		require.Equal(t, "postgres", env["DB_TYPE"], name)
		require.Equal(t, "postgres", env["DB_HOST"], name)
		require.Equal(t, 5432, env["DB_PORT"], name)
		require.Equal(t, "disable", env["DB_SSL_MODE"], name)

		dependencies := service["depends_on"].(map[string]interface{})
		postgresDependency := dependencies["postgres"].(map[string]interface{})
		require.Equal(t, "service_healthy", postgresDependency["condition"], name)
	}

	require.Equal(t, "postgres:17.5-alpine", postgres["image"])
	require.NotEmpty(t, postgres["healthcheck"])
	require.NotEmpty(t, postgres["volumes"])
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

func TestPostgresEnvironmentUsesTLSOutsideTheComposeNetwork(t *testing.T) {
	postgresEnv := readText(t, "env/.env.postgres.example")
	require.Contains(t, postgresEnv, "DB_TYPE=postgres")
	require.Contains(t, postgresEnv, "DB_HOST=postgres")
	require.Contains(t, postgresEnv, "DB_PORT=5432")
	require.Contains(t, postgresEnv, "DB_SSL_MODE=disable")
	require.Contains(t, postgresEnv, "REDIS_REQUIRED=true")
}

func TestSQLiteEnvironmentUsesOneBackgroundWorker(t *testing.T) {
	sqliteEnv := readText(t, "env/.env.sqlite.example")
	require.Contains(t, sqliteEnv, "QUEUE_WORKERS=1")
}

func TestDeploymentDocsDescribeRedisBackedMySQLProfile(t *testing.T) {
	deployment := readText(t, "../docs/DEPLOYMENT.md")
	require.Contains(t, deployment, "MySQL Compose 默认启动 Redis")
	require.Contains(t, deployment, "SQLite 轻量部署仍默认使用进程内缓存")

	configuration := readText(t, "../docs/CONFIGURATION.md")
	require.Contains(t, configuration, "`REDIS_REQUIRED`")
	require.Contains(t, configuration, "MySQL 和 PostgreSQL Docker Compose")
}

func TestProxyRateLimitTemplatesProtectPublicTrafficWithoutLimitingAdminAPI(t *testing.T) {
	nginx := readText(t, "nginx/hexlm.conf")
	// The terminal protocol and hosted transfers replaced /client; sign-up travels inside /term,
	// so no path is left for a separate registration bucket.
	require.NotContains(t, nginx, "hexlm_register")
	require.NotContains(t, nginx, "client/")
	require.Contains(t, nginx, "limit_conn_zone $binary_remote_addr zone=hexlm_per_ip:10m;")
	require.Contains(t, nginx, "limit_req_zone $binary_remote_addr zone=hexlm_public_api:10m rate=20r/s;")
	// limit_conn takes the bare zone name; "zone=" belongs to limit_conn_zone only and fails nginx -t.
	require.Contains(t, nginx, "limit_conn hexlm_per_ip 10;")
	require.NotContains(t, nginx, "limit_conn zone=")
	require.Contains(t, nginx, "location ~ ^/(auth/|api/install/|api/oauth/callback/|api/store/|store/|order/|pay/back/|pay/notify/|ping$|health$|ready$) {")
	// Terminal frames are public traffic too, in a location of their own for the body cap.
	require.Contains(t, nginx, "location = /term {\n        client_max_body_size 16m;\n        limit_req zone=hexlm_public_api burst=40 nodelay;")
	// The retired /public paths are answered by the application with 404; no proxy rule names them.
	require.NotContains(t, nginx, "public/|")
	// Order answers carry card numbers: rate limited like the rest of the store, never compressed.
	require.Contains(t, nginx, "location ^~ /api/order/ {\n        gzip off;")
	// Hosted transfers are rate limited like the rest of the public traffic and carry whole files.
	require.Contains(t, nginx, "location ^~ /api/xfer/ {\n        client_max_body_size 10m;\n        limit_req zone=hexlm_public_api burst=40 nodelay;")
	require.Contains(t, nginx, "limit_req zone=hexlm_public_api burst=40 nodelay;")
	require.NotContains(t, nginx, "limit_req zone=hexlm_api")
	require.Contains(t, nginx, "proxy_set_header X-Real-IP $remote_addr;")

	caddy := readText(t, "caddy/Caddyfile")
	require.Contains(t, caddy, "zone hexlm_public_api")
	require.Contains(t, caddy, "path /auth/* /api/install/* /api/oauth/callback/* /api/store/* /api/order/* /store/* /order/* /pay/back/* /term /api/xfer/* /pay/notify/* /ping /health /ready")
	require.NotContains(t, caddy, "/public/")
	require.NotContains(t, caddy, "hexlm_register")
	require.NotContains(t, caddy, "/client")
	require.Contains(t, caddy, "@compressible not path /api/order/*")
	require.Contains(t, caddy, "encode @compressible zstd gzip")
	require.NotContains(t, caddy, "zone hexlm_api")

	deployment := readText(t, "../docs/DEPLOYMENT.md")
	require.Contains(t, deployment, "deploy/nginx/hexlm.conf")
	require.Contains(t, deployment, "最多 10 个并发连接")
	require.Contains(t, deployment, "`/api/v1/*` 不受代理通用请求限流")
}

func TestProxyDeploymentAssetsSupportNginxCaddyAndDirectFallback(t *testing.T) {
	nginx := readText(t, "nginx/hexlm.conf")
	require.Contains(t, nginx, "__HEXLM_UPSTREAM__")
	require.Contains(t, nginx, "__SERVER_NAME__")

	caddy := readText(t, "caddy/Caddyfile")
	require.Contains(t, caddy, "rate_limit {")
	require.Contains(t, caddy, "events 20")
	require.Contains(t, caddy, "window 1s")
	require.Contains(t, caddy, "__SERVER_NAME__")
	require.Contains(t, caddy, "__HEXLM_UPSTREAM__")

	deployScript := readText(t, "deploy.sh")
	require.Contains(t, deployScript, "detect_proxy_mode")
	require.Contains(t, deployScript, "install_nginx_proxy")
	require.Contains(t, deployScript, "install_caddy_proxy")
	require.Contains(t, deployScript, "fallback_to_direct")
	require.Contains(t, deployScript, "certbot")
	require.Contains(t, deployScript, "disable_managed_proxy")
	require.Contains(t, deployScript, "service_managed")
	require.Contains(t, deployScript, "start_or_reload_service")
	require.Contains(t, deployScript, "trusted_proxies_for_hexlm")
	require.Contains(t, deployScript, "printf '127.0.0.1,%s' \"$gateway\"")
	require.Contains(t, deployScript, "HTTP port must be an integer between 1 and 65535")
	require.Contains(t, deployScript, "falling back to direct mode\" >&2")

	deployment := readText(t, "../docs/DEPLOYMENT.md")
	require.Contains(t, deployment, "Nginx/Caddy/直连")
	require.Contains(t, deployment, "SERVER_TRUSTED_PROXIES")
}

func TestComposeProfilesPassProxyBoundaryEnvironment(t *testing.T) {
	for _, path := range []string{
		"compose/docker-compose.yml",
		"compose/docker-compose.local.yml",
		"compose/docker-compose.sqlite.yml",
		"compose/docker-compose.sqlite.local.yml",
	} {
		t.Run(path, func(t *testing.T) {
			compose := readCompose(t, path)
			services := compose["services"].(map[string]interface{})
			hexlm := services["hexlm"].(map[string]interface{})
			env := hexlm["environment"].(map[string]interface{})
			require.Equal(t, "${SERVER_PROXY_MODE:-direct}", env["SERVER_PROXY_MODE"])
			require.Equal(t, "${SERVER_TRUSTED_PROXIES:-}", env["SERVER_TRUSTED_PROXIES"])
		})
	}
}

func TestComposeProfilesProvideExplicitMigrationJob(t *testing.T) {
	for _, path := range []string{
		"compose/docker-compose.yml",
		"compose/docker-compose.local.yml",
		"compose/docker-compose.sqlite.yml",
		"compose/docker-compose.sqlite.local.yml",
	} {
		t.Run(path, func(t *testing.T) {
			compose := readCompose(t, path)
			services := compose["services"].(map[string]interface{})
			migration, ok := services["dbmigrate"]
			require.True(t, ok, "compose profile must provide a migration job")
			job := migration.(map[string]interface{})

			require.Equal(t, []interface{}{"migration"}, job["profiles"])
			require.Equal(t, []interface{}{"/app/dbmigrate"}, job["entrypoint"])
			require.Equal(t, "no", job["restart"])
			require.NotEmpty(t, job["volumes"])
			env := job["environment"].(map[string]interface{})
			require.NotEmpty(t, env["DB_TYPE"])
		})
	}
}

func TestProductionDeploymentExamplesDisableAutomaticMigrationAndEnableHTTPSHeaders(t *testing.T) {
	for _, path := range []string{"env/.env.example", "env/.env.sqlite.example"} {
		require.Contains(t, readText(t, path), "DB_AUTO_MIGRATE=false", path)
	}

	configExample := readText(t, "config/config.example.yaml")
	require.Contains(t, configExample, "auto_migrate: false")
	require.Contains(t, configExample, "cookie_secure: true")
	require.Contains(t, configExample, "hsts:")
	require.Contains(t, configExample, "enabled: true")
}

func TestNginxTransferBodyCapCoversLargestHostedFile(t *testing.T) {
	saved := config.ConfigData
	t.Cleanup(func() { config.ConfigData = saved })
	// Ask for more than the platform allows; what comes back is the largest file anyone can upload.
	config.ConfigData = &config.Config{DataHost: config.DataHostConfig{MaxFileBytes: 1 << 40, MaxUserBytes: 1 << 40}}
	largest := config.GetDataHostLimits().MaxFileBytes
	require.Zero(t, largest%(1<<20), "the Nginx cap is written in whole megabytes")

	nginx := readText(t, "nginx/hexlm.conf")
	require.Contains(t, nginx, fmt.Sprintf("location ^~ /api/xfer/ {\n        client_max_body_size %dm;", largest>>20))
}

func TestNginxTermBodyCapCoversLargestFrame(t *testing.T) {
	saved := config.ConfigData
	t.Cleanup(func() { config.ConfigData = saved })
	// An out-of-range size_cap_bytes falls back to the default instead of being clamped, so the
	// largest frame anyone can configure is the largest value the getter returns unchanged.
	accepted := func(n int) bool {
		config.ConfigData = &config.Config{TerminalProtocol: config.TerminalProtocolConfig{SizeCapBytes: n}}
		return config.GetTerminalSizeCap() == n
	}
	low, high := config.DefaultTerminalSizeCapBytes, 1<<40
	require.True(t, accepted(low))
	require.False(t, accepted(high))
	for high-low > 1 {
		if mid := low + (high-low)/2; accepted(mid) {
			low = mid
		} else {
			high = mid
		}
	}
	largest := low
	require.Zero(t, largest%(1<<20), "the Nginx cap is written in whole megabytes")

	nginx := readText(t, "nginx/hexlm.conf")
	require.Contains(t, nginx, fmt.Sprintf("location = /term {\n        client_max_body_size %dm;", largest>>20))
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
