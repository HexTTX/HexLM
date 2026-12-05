package deploy_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"hexlm/api"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestDeploymentAssetsPinReleaseImageInsteadOfLatest(t *testing.T) {
	expectedTag := "ghcr.io/hexttx/hexlm:v" + api.Version

	for _, path := range []string{
		"env/.env.example",
		"env/.env.external.example",
		"env/.env.postgres.example",
		"env/.env.sqlite.example",
		"env/.env.standard.mysql.example",
		"env/.env.standard.postgres.example",
		"compose/docker-compose.yml",
		"compose/docker-compose.sqlite.yml",
		"compose/docker-compose.postgres.yml",
		"compose/docker-compose.external.yml",
	} {
		content := readText(t, path)
		require.NotContains(t, content, "ghcr.io/hexttx/hexlm:latest", "%s must not default to :latest", path)
		require.Contains(t, content, expectedTag, "%s should pin %s", path, expectedTag)
	}
}

func TestComposeNamedVolumesAreDeclaredAtTopLevel(t *testing.T) {
	type composeService struct {
		Volumes []string `yaml:"volumes"`
	}
	type composeFile struct {
		Services map[string]composeService `yaml:"services"`
		Volumes  map[string]any            `yaml:"volumes"`
	}

	composeFiles, err := filepath.Glob("compose/docker-compose*.yml")
	require.NoError(t, err)
	require.NotEmpty(t, composeFiles)

	for _, path := range composeFiles {
		var parsed composeFile
		require.NoError(t, yaml.Unmarshal([]byte(readText(t, path)), &parsed), "parse %s", path)
		for serviceName, service := range parsed.Services {
			for _, mount := range service.Volumes {
				source := strings.SplitN(mount, ":", 2)[0]
				if source == "" || strings.HasPrefix(source, ".") || strings.HasPrefix(source, "/") || strings.Contains(source, "$") {
					continue
				}
				_, declared := parsed.Volumes[source]
				require.True(t, declared, "%s service %q references undeclared named volume %q", path, serviceName, source)
			}
		}
	}
}

func TestDeployScriptPreservesSecretsRunsMigrationsAndSupportsRollback(t *testing.T) {
	script := readText(t, "deploy.sh")

	for _, required := range []string{
		"get_env_value",
		"is_placeholder_secret",
		"default_release_tag",
		"backup_existing_env",
		"ensure_env_file",
		"record_deploy_state",
		"runtime_is_installed",
		"run_db_migrations",
		"--profile migration run --rm dbmigrate",
		"wait_for_hexlm_healthy",
		"rollback_deployment",
		"Preserving existing JWT_SECRET from .env",
		"Preserving existing MySQL app password from .env",
		"Preserving existing REDIS_PASSWORD from .env",
	} {
		require.Contains(t, script, required)
	}
	require.NotContains(t, script, `ask "Docker image" "ghcr.io/hexttx/hexlm:latest"`)
}

func TestDeployScriptBashSyntaxAndEnvPreservationBehavior(t *testing.T) {
	bashPath, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not available in PATH")
	}

	repoRoot, err := filepath.Abs("..")
	require.NoError(t, err)

	// Stage copies with LF line endings inside an isolated temp workspace so both
	// Git Bash, WSL bash, macOS bash and Linux CI run with relative POSIX paths.
	tmpDir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(tmpDir, "deploy", "env"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(tmpDir, "api"), 0o755))

	copyLF := func(src, dst string) {
		t.Helper()
		raw, readErr := os.ReadFile(src)
		require.NoError(t, readErr)
		normalized := strings.ReplaceAll(string(raw), "\r\n", "\n")
		require.NoError(t, os.WriteFile(dst, []byte(normalized), 0o600))
	}
	copyLF(filepath.Join(repoRoot, "deploy", "deploy.sh"), filepath.Join(tmpDir, "deploy", "deploy.sh"))
	copyLF(filepath.Join(repoRoot, "deploy", "env", ".env.example"), filepath.Join(tmpDir, "deploy", "env", ".env.example"))
	copyLF(filepath.Join(repoRoot, "api", "system_about.go"), filepath.Join(tmpDir, "api", "system_about.go"))

	// Syntax check first.
	syntaxCmd := exec.Command(bashPath, "-n", "deploy/deploy.sh")
	syntaxCmd.Dir = tmpDir
	out, err := syntaxCmd.CombinedOutput()
	require.NoError(t, err, "bash -n failed: %s", string(out))

	initialEnv := strings.Join([]string{
		"JWT_SECRET=keep-my-jwt-secret-with-|-and-&",
		"DB_PASSWORD=keep-my-db-pass",
		"HEXLM_MYSQL_PASSWORD=keep-my-db-pass",
		"HEXLM_MYSQL_ROOT_PASSWORD=keep-my-root-pass",
		"REDIS_PASSWORD=keep-my-redis-pass",
		"CUSTOM_OPERATOR_FLAG=stay-intact",
		"",
	}, "\n")
	require.NoError(t, os.WriteFile(filepath.Join(tmpDir, ".env"), []byte(initialEnv), 0o600))

	bashTest := `set -euo pipefail
source ./deploy/deploy.sh
tag="$(default_release_tag)"
[[ "$tag" == "v` + api.Version + `" ]] || { echo "unexpected tag: $tag"; exit 1; }
is_placeholder_secret "" || { echo "empty must be placeholder"; exit 1; }
is_placeholder_secret "hexlm-change-me" || { echo "change-me must be placeholder"; exit 1; }
! is_placeholder_secret "keep-my-db-pass" || { echo "real secret flagged as placeholder"; exit 1; }
backup="$(backup_existing_env)"
[[ -f "$backup" ]] || { echo "backup not created"; exit 1; }
ensure_env_file ./deploy/env/.env.example
set_env "HEXLM_IMAGE" "ghcr.io/hexttx/hexlm:${tag}"
set_env "SPECIAL_VALUE" "a|b&c/d"
[[ "$(get_env_value .env JWT_SECRET)" == "keep-my-jwt-secret-with-|-and-&" ]] || { echo "JWT_SECRET clobbered"; exit 1; }
[[ "$(get_env_value .env DB_PASSWORD)" == "keep-my-db-pass" ]] || { echo "DB_PASSWORD clobbered"; exit 1; }
[[ "$(get_env_value .env CUSTOM_OPERATOR_FLAG)" == "stay-intact" ]] || { echo "custom key lost"; exit 1; }
[[ "$(get_env_value .env DB_AUTO_MIGRATE)" == "false" ]] || { echo "template key not backfilled"; exit 1; }
[[ "$(get_env_value .env SPECIAL_VALUE)" == "a|b&c/d" ]] || { echo "special chars corrupted"; exit 1; }
record_deploy_state "ghcr.io/hexttx/hexlm:v3.7.0" "deploy/compose/docker-compose.yml" "$backup" "1"
[[ "$(get_env_value "$DEPLOY_STATE_FILE" PREVIOUS_IMAGE)" == "ghcr.io/hexttx/hexlm:v3.7.0" ]] || { echo "state file mismatch"; exit 1; }
`
	require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "run_test.sh"), []byte(bashTest), 0o600))
	runCmd := exec.Command(bashPath, "run_test.sh")
	runCmd.Dir = tmpDir
	out, err = runCmd.CombinedOutput()
	require.NoError(t, err, "bash helper behavior test failed: %s", string(out))
}
