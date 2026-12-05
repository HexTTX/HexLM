#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
CYAN='\033[0;36m'
BOLD='\033[1m'
NC='\033[0m'

IP2REGION_XDB_URL="${IP2REGION_XDB_URL:-https://raw.githubusercontent.com/lionsoul2014/ip2region/268430d02355c190558c7f3dde77a9092a2eb5e1/data/ip2region_v4.xdb}"
IP2REGION_XDB_SHA256="${IP2REGION_XDB_SHA256:-8e31bbdccb5bf21028af10592d4312ec975da0bffa108c0c5d862a12190f9ad3}"
IP2REGION_XDB_PATH="${IP2REGION_XDB_PATH:-assets/ip2region.xdb}"
IP2REGION_V6_XDB_URL="${IP2REGION_V6_XDB_URL:-https://raw.githubusercontent.com/lionsoul2014/ip2region/268430d02355c190558c7f3dde77a9092a2eb5e1/data/ip2region_v6.xdb}"
IP2REGION_V6_XDB_SHA256="${IP2REGION_V6_XDB_SHA256:-939f6b46bd2b8bec3cf7c5ceb8ba782266ae9b1f35b5ba7916700dec0b7506ed}"
IP2REGION_V6_XDB_PATH="${IP2REGION_V6_XDB_PATH:-assets/ip2region_v6.xdb}"

info() { printf "${CYAN}▸ %s${NC}\n" "$*"; }
success() { printf "${GREEN}✔ %s${NC}\n" "$*"; }
warn() { printf "${YELLOW}⚠ %s${NC}\n" "$*"; }
error() { printf "${RED}✘ %s${NC}\n" "$*" >&2; exit 1; }

banner() {
  printf "\n${BOLD}${CYAN}HexLM Deployment${NC}\n"
  printf "Self-hosted license management platform\n\n"
}

input_fd="/dev/tty"
[[ -r "$input_fd" ]] || input_fd="/dev/stdin"

ask() {
  local prompt="$1" default="$2" varname="$3" input
  if [[ -n "$default" ]]; then
    printf "${BOLD}%s${NC} [${GREEN}%s${NC}]: " "$prompt" "$default"
  else
    printf "${BOLD}%s${NC}: " "$prompt"
  fi
  read -r input < "$input_fd"
  printf -v "$varname" "%s" "${input:-$default}"
}

gen_secret() {
  if command -v openssl >/dev/null 2>&1; then
    openssl rand -hex 32
  elif [[ -r /dev/urandom ]]; then
    LC_ALL=C tr -dc 'A-Za-z0-9' < /dev/urandom | head -c 64
  else
    date +%s%N | sha256sum | head -c 64
  fi
}

compose_cmd() {
  if docker compose version >/dev/null 2>&1; then
    echo "docker compose"
  elif command -v docker-compose >/dev/null 2>&1; then
    echo "docker-compose"
  else
    error "Docker Compose was not found. Install Docker with Compose support first."
  fi
}

ensure_docker() {
  command -v docker >/dev/null 2>&1 || error "Docker was not found. Install Docker first."
}

download_file() {
  local url="$1" path="$2"
  if command -v curl >/dev/null 2>&1; then
    curl -fsSL "$url" -o "$path"
  elif command -v wget >/dev/null 2>&1; then
    wget -qO "$path" "$url"
  else
    error "curl or wget is required to download $path."
  fi
}

ensure_ip2region_asset() {
  local label="$1" path="$2" url="$3" checksum="$4"
  mkdir -p "$(dirname "$path")"

  if [[ -f "$path" ]] && printf "%s  %s\n" "$checksum" "$path" | sha256sum -c - >/dev/null 2>&1; then
    success "ip2region ${label} database is ready"
    return
  fi

  info "Downloading ip2region ${label} database..."
  local tmp="${path}.tmp"
  rm -f "$tmp"
  download_file "$url" "$tmp"
  printf "%s  %s\n" "$checksum" "$tmp" | sha256sum -c - >/dev/null
  mv "$tmp" "$path"
  success "Downloaded ip2region ${label} database"
}

DEPLOY_STATE_FILE="${DEPLOY_STATE_FILE:-.env.deploy-state}"
HEXLM_HEALTH_TIMEOUT="${HEXLM_HEALTH_TIMEOUT:-60}"

get_env_value() {
  local file="$1" key="$2"
  [[ -f "$file" ]] || return 0
  ENV_KEY="$key" awk '
    BEGIN { k = ENVIRON["ENV_KEY"] }
    index($0, k "=") == 1 {
      val = substr($0, length(k) + 2)
      sub(/\r$/, "", val)
      print val
      exit
    }
  ' "$file"
}

is_placeholder_secret() {
  local value="${1:-}"
  [[ -z "$value" || "$value" == *"-change-me"* ]]
}

default_release_tag() {
  local version=""
  if [[ -f "api/system_about.go" ]]; then
    version="$(sed -nE 's/^[[:space:]]*Version[[:space:]]*=[[:space:]]*"([^"]+)".*/\1/p' api/system_about.go | head -n 1)"
  fi
  if [[ -n "$version" ]]; then
    printf 'v%s' "${version#v}"
    return
  fi
  if command -v git >/dev/null 2>&1 && version="$(git describe --tags --abbrev=0 2>/dev/null)" && [[ -n "$version" ]]; then
    printf '%s' "$version"
    return
  fi
  printf 'v3.8.3'
}

backup_existing_env() {
  [[ -f .env ]] || return 0
  local backup_path=".env.backup.$(date +%Y%m%d-%H%M%S)"
  cp .env "$backup_path"
  chmod 600 "$backup_path"
  printf '%s' "$backup_path"
}

ensure_env_file() {
  local template="$1"
  if [[ ! -f .env ]]; then
    cp "$template" .env
    chmod 600 .env
    return
  fi
  # Backfill newly introduced template keys while preserving all existing secrets and overrides.
  local line key
  while IFS= read -r line || [[ -n "$line" ]]; do
    line="${line%$'\r'}"
    [[ -z "$line" || "$line" =~ ^[[:space:]]*# ]] && continue
    [[ "$line" == *=* ]] || continue
    key="${line%%=*}"
    if ! grep -q "^${key}=" .env; then
      printf "%s\n" "$line" >> .env
    fi
  done < "$template"
  chmod 600 .env
}

record_deploy_state() {
  local prev_image="$1" prev_compose="$2" prev_env_backup="$3" prev_mode="$4"
  local tmp
  tmp="$(mktemp)"
  {
    printf 'PREVIOUS_IMAGE=%s\n' "$prev_image"
    printf 'PREVIOUS_COMPOSE_FILE=%s\n' "$prev_compose"
    printf 'PREVIOUS_ENV_BACKUP=%s\n' "$prev_env_backup"
    printf 'PREVIOUS_MODE=%s\n' "$prev_mode"
    printf 'UPDATED_AT=%s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)"
  } > "$tmp"
  chmod 600 "$tmp"
  mv "$tmp" "$DEPLOY_STATE_FILE"
}

write_env_mysql() {
  ensure_env_file deploy/env/.env.example
  set_env DEPLOY_MODE "$mode"
  set_env DEPLOY_COMPOSE_FILE "$compose_file"
  set_env BIND_HOST "$bind_host"
  set_env HEXLM_PORT "$port"
  set_env HEXLM_IMAGE "$image"
  set_env JWT_SECRET "$jwt_secret"
  set_env DB_PASSWORD "$mysql_password"
  set_env HEXLM_MYSQL_ROOT_PASSWORD "$mysql_root_password"
  set_env HEXLM_MYSQL_PASSWORD "$mysql_password"
  set_env REDIS_PASSWORD "$redis_password"
  write_proxy_env
}

write_env_postgres() {
  ensure_env_file deploy/env/.env.postgres.example
  set_env DEPLOY_MODE "$mode"
  set_env DEPLOY_COMPOSE_FILE "$compose_file"
  set_env BIND_HOST "$bind_host"
  set_env HEXLM_PORT "$port"
  set_env HEXLM_IMAGE "$image"
  set_env JWT_SECRET "$jwt_secret"
  set_env DB_PASSWORD "$postgres_password"
  set_env HEXLM_POSTGRES_PASSWORD "$postgres_password"
  set_env REDIS_PASSWORD "$redis_password"
  write_proxy_env
}

write_env_sqlite() {
  ensure_env_file deploy/env/.env.sqlite.example
  set_env DEPLOY_MODE "$mode"
  set_env DEPLOY_COMPOSE_FILE "$compose_file"
  set_env BIND_HOST "$bind_host"
  set_env HEXLM_PORT "$port"
  set_env HEXLM_IMAGE "$image"
  set_env JWT_SECRET "$jwt_secret"
  write_proxy_env
}

write_proxy_env() {
  set_env PROXY_MODE "$proxy_mode"
  set_env PROXY_DOMAIN "$proxy_domain"
  set_env SERVER_PROXY_MODE "$proxy_mode"
  set_env SERVER_TRUSTED_PROXIES "${trusted_proxies:-}"
}

set_env() {
  local key="$1" value="$2" tmp
  tmp="$(mktemp)"
  # Pass via ENVIRON so awk -v never interprets backslash escapes in secrets.
  ENV_KEY="$key" ENV_VAL="$value" awk '
    BEGIN {
      k = ENVIRON["ENV_KEY"]
      v = ENVIRON["ENV_VAL"]
      updated = 0
    }
    index($0, k "=") == 1 { print k "=" v; updated = 1; next }
    { print }
    END { if (!updated) print k "=" v }
  ' .env > "$tmp"
  chmod 600 "$tmp"
  mv "$tmp" .env
}

resolve_mode_settings() {
  local selected="$1"
  build_arg=""
  case "$selected" in
    1) compose_file="deploy/compose/docker-compose.yml"; env_kind="mysql"; default_bind="0.0.0.0" ;;
    2) compose_file="deploy/compose/docker-compose.local.yml"; env_kind="mysql"; default_bind="0.0.0.0"; build_arg="--build" ;;
    3) compose_file="deploy/compose/docker-compose.sqlite.yml"; env_kind="sqlite"; default_bind="127.0.0.1" ;;
    4) compose_file="deploy/compose/docker-compose.sqlite.local.yml"; env_kind="sqlite"; default_bind="127.0.0.1"; build_arg="--build" ;;
    5) compose_file="deploy/compose/docker-compose.postgres.yml"; env_kind="postgres"; default_bind="0.0.0.0" ;;
    *) error "Invalid mode: $selected" ;;
  esac
}

choose_mode() {
  local default_mode="${existing_mode:-3}"
  cat <<'EOF'
Choose deployment mode:
  1) Docker image + MySQL
  2) Local source build + MySQL
  3) Docker image + SQLite
  4) Local source build + SQLite
  5) Docker image + PostgreSQL
EOF
  ask "Mode" "$default_mode" mode
  resolve_mode_settings "$mode"
}

service_active() {
  command -v systemctl >/dev/null 2>&1 && systemctl is-active --quiet "$1"
}

service_managed() {
  command -v systemctl >/dev/null 2>&1 && systemctl cat "$1" >/dev/null 2>&1
}

caddy_rate_limit_available() {
  command -v caddy >/dev/null 2>&1 && caddy list-modules 2>/dev/null | grep -qx 'http.handlers.rate_limit'
}

detect_proxy_mode() {
  local requested="$1"
  case "$requested" in
    direct)
      echo "direct"
      ;;
    nginx)
      if command -v nginx >/dev/null 2>&1 && service_managed nginx; then
        echo "nginx"
      else
        echo "direct"
      fi
      ;;
    caddy)
      if caddy_rate_limit_available && service_managed caddy; then
        echo "caddy"
      else
        echo "direct"
      fi
      ;;
    auto)
      if command -v nginx >/dev/null 2>&1 && service_managed nginx; then
        echo "nginx"
      elif caddy_rate_limit_available && service_managed caddy; then
        echo "caddy"
      else
        echo "direct"
      fi
      ;;
    *)
      warn "Unknown proxy mode '$requested'; falling back to direct mode" >&2
      echo "direct"
      ;;
  esac
}

require_sudo() {
  command -v sudo >/dev/null 2>&1 && sudo -v
}

start_or_reload_service() {
  local service="$1"
  sudo systemctl enable "$service"
  if service_active "$service"; then
    sudo systemctl reload "$service"
  else
    sudo systemctl start "$service"
  fi
}

proxy_server_name() {
  if [[ -n "$proxy_domain" ]]; then
    printf '%s' "$proxy_domain"
  else
    printf '%s' "_"
  fi
}

caddy_site_address() {
  if [[ -n "$proxy_domain" ]]; then
    printf '%s' "$proxy_domain"
  else
    printf '%s' ":80"
  fi
}

render_proxy_template() {
  local template="$1" output="$2" server_name="$3"
  sed \
    -e "s|__HEXLM_UPSTREAM__|127.0.0.1:${port}|g" \
    -e "s|__SERVER_NAME__|${server_name}|g" \
    "$template" > "$output"
}

ensure_certbot() {
  command -v certbot >/dev/null 2>&1 && return 0
  if command -v apt-get >/dev/null 2>&1; then
    sudo apt-get update && sudo apt-get install -y certbot python3-certbot-nginx
  elif command -v dnf >/dev/null 2>&1; then
    sudo dnf install -y certbot python3-certbot-nginx
  elif command -v yum >/dev/null 2>&1; then
    sudo yum install -y certbot python3-certbot-nginx
  else
    warn "Certbot is unavailable and this system has no supported package manager"
    return 1
  fi
}

install_nginx_proxy() {
  local config_path="${HEXLM_NGINX_CONFIG_PATH:-/etc/nginx/conf.d/hexlm.conf}"
  local tmp

  require_sudo || return 1
  tmp="$(mktemp)"
  render_proxy_template deploy/nginx/hexlm.conf "$tmp" "$(proxy_server_name)"
  sudo install -d -m 0755 "$(dirname "$config_path")"
  sudo install -m 0644 "$tmp" "$config_path"
  rm -f "$tmp"
  if ! sudo nginx -t; then
    sudo rm -f "$config_path"
    return 1
  fi
  start_or_reload_service nginx || return 1

  if [[ -n "$proxy_domain" ]]; then
    if [[ -z "$proxy_acme_email" ]]; then
      warn "Nginx HTTPS needs an ACME email address"
      return 1
    fi
    ensure_certbot || return 1
    sudo certbot --nginx --non-interactive --agree-tos --redirect \
      --email "$proxy_acme_email" -d "$proxy_domain" || return 1
  fi
}

install_caddy_proxy() {
  local caddyfile_path="${HEXLM_CADDYFILE_PATH:-/etc/caddy/Caddyfile}"
  local config_path="${HEXLM_CADDY_CONFIG_PATH:-/etc/caddy/Caddyfile.d/hexlm.caddy}"
  local include_line="import $(dirname "$config_path")/*.caddy"
  local tmp

  require_sudo || return 1
  tmp="$(mktemp)"
  render_proxy_template deploy/caddy/Caddyfile "$tmp" "$(caddy_site_address)"
  sudo install -d -m 0755 "$(dirname "$config_path")"
  sudo install -m 0644 "$tmp" "$config_path"
  rm -f "$tmp"
  if ! sudo grep -Fqx "$include_line" "$caddyfile_path"; then
    printf '\n# HexLM managed proxy includes\n%s\n' "$include_line" | sudo tee -a "$caddyfile_path" >/dev/null
  fi
  sudo caddy validate --config "$caddyfile_path" --adapter caddyfile || {
    sudo rm -f "$config_path"
    return 1
  }
  start_or_reload_service caddy
}

disable_managed_proxy() {
  local mode="$1"
  require_sudo || return 0
  case "$mode" in
    nginx)
      sudo rm -f "${HEXLM_NGINX_CONFIG_PATH:-/etc/nginx/conf.d/hexlm.conf}"
      sudo nginx -t >/dev/null 2>&1 && sudo systemctl reload nginx || true
      ;;
    caddy)
      sudo rm -f "${HEXLM_CADDY_CONFIG_PATH:-/etc/caddy/Caddyfile.d/hexlm.caddy}"
      sudo caddy validate --config "${HEXLM_CADDYFILE_PATH:-/etc/caddy/Caddyfile}" --adapter caddyfile >/dev/null 2>&1 && sudo systemctl reload caddy || true
      ;;
  esac
}

initial_trusted_proxies_for_mode() {
  local mode="$1" existing="${2:-}"
  if [[ "$mode" == "direct" ]]; then
    return 0
  fi
  if [[ -n "${existing//[[:space:]]/}" ]]; then
    printf '%s' "$existing"
    return 0
  fi
  # Seed loopback so production security preflight passes on initial container startup
  # before activate_proxy_mode inspects the live Compose network gateway.
  printf '127.0.0.1'
}

trusted_proxies_for_hexlm() {
  local container_id gateway
  container_id="$($compose --env-file .env -f "$compose_file" ps -q hexlm)"
  [[ -n "$container_id" ]] || return 1
  gateway="$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.Gateway}}{{end}}' "$container_id")"
  [[ -n "$gateway" ]] || return 1
  # Docker's published-port forwarding can arrive from either address.
  printf '127.0.0.1,%s' "$gateway"
}

fallback_to_direct() {
  local reason="$1" failed_mode="$2"
  warn "$reason; continuing in direct mode"
  disable_managed_proxy "$failed_mode"
  proxy_mode="direct"
  bind_host="$direct_bind_host"
  trusted_proxies=""
  set_env BIND_HOST "$bind_host"
  write_proxy_env
  $compose --env-file .env -f "$compose_file" up -d
}

activate_proxy_mode() {
  [[ "$proxy_mode" != "direct" ]] || return 0
  local detected_proxies
  detected_proxies="$(trusted_proxies_for_hexlm)" || return 1
  if [[ "$detected_proxies" != "${trusted_proxies:-}" ]]; then
    trusted_proxies="$detected_proxies"
    set_env SERVER_TRUSTED_PROXIES "$trusted_proxies"
    $compose --env-file .env -f "$compose_file" up -d
    wait_for_hexlm_healthy || return 1
  fi
  case "$proxy_mode" in
    nginx) install_nginx_proxy ;;
    caddy) install_caddy_proxy ;;
  esac
}

runtime_is_installed() {
  $compose --env-file .env -f "$compose_file" --profile migration run --rm --no-deps \
    --entrypoint sh dbmigrate -c 'test -f /app/runtime/data/install.lock' >/dev/null 2>&1
}

run_db_migrations() {
  if [[ -n "$build_arg" ]]; then
    info "Building application and migration images..."
    $compose --env-file .env -f "$compose_file" --profile migration build hexlm dbmigrate
  else
    info "Pulling image $image..."
    $compose --env-file .env -f "$compose_file" pull hexlm
  fi

  if [[ "$env_kind" == "mysql" ]]; then
    info "Ensuring MySQL and Redis services are running..."
    $compose --env-file .env -f "$compose_file" up -d mysql redis
  elif [[ "$env_kind" == "postgres" ]]; then
    info "Ensuring PostgreSQL and Redis services are running..."
    $compose --env-file .env -f "$compose_file" up -d postgres redis
  fi

  if runtime_is_installed; then
    info "Existing installation detected; running versioned database migrations via dbmigrate..."
    if ! $compose --env-file .env -f "$compose_file" --profile migration run --rm dbmigrate; then
      warn "Database migration failed; the new hexlm container was not started."
      if [[ -n "${env_backup_path:-}" ]]; then
        warn "To restore the previous configuration and image, run: ./deploy/deploy.sh rollback"
      fi
      error "Aborting deployment because dbmigrate failed."
    fi
    success "Database migrations completed"
  else
    info "Fresh installation detected; skipping dbmigrate (the web install wizard will initialize the schema)"
  fi
}

wait_for_hexlm_healthy() {
  local timeout="${HEXLM_HEALTH_TIMEOUT:-60}" elapsed=0 container_id status
  container_id="$($compose --env-file .env -f "$compose_file" ps -q hexlm)"
  if [[ -z "$container_id" ]]; then
    warn "Could not locate running hexlm container for health verification"
    return 1
  fi

  info "Waiting for hexlm healthcheck (up to ${timeout}s)..."
  while (( elapsed < timeout )); do
    status="$(docker inspect --format '{{if .State.Health}}{{.State.Health.Status}}{{else}}{{.State.Status}}{{end}}' "$container_id" 2>/dev/null || echo "unknown")"
    case "$status" in
      healthy)
        success "hexlm container is healthy"
        return 0
        ;;
      unhealthy|exited|dead)
        warn "hexlm container reported status: $status"
        return 1
        ;;
    esac
    sleep 2
    elapsed=$((elapsed + 2))
  done
  warn "Timed out waiting for hexlm healthcheck after ${timeout}s (last status: ${status:-unknown})"
  return 1
}

rollback_deployment() {
  local backup_override="${1:-}"
  ensure_docker
  compose="$(compose_cmd)"

  local state_backup=""
  local prev_backup="$backup_override"
  local prev_compose=""
  local prev_image=""

  if [[ -f "$DEPLOY_STATE_FILE" ]]; then
    state_backup="$(get_env_value "$DEPLOY_STATE_FILE" PREVIOUS_ENV_BACKUP)"
    [[ -n "$prev_backup" ]] || prev_backup="$state_backup"
    # Only inherit compose/image metadata from state when rolling back to the state's own backup.
    if [[ -z "$backup_override" ]] || [[ -n "$state_backup" && "${backup_override#./}" == "${state_backup#./}" ]]; then
      prev_compose="$(get_env_value "$DEPLOY_STATE_FILE" PREVIOUS_COMPOSE_FILE)"
      prev_image="$(get_env_value "$DEPLOY_STATE_FILE" PREVIOUS_IMAGE)"
    fi
  fi

  [[ -n "$prev_backup" && -f "$prev_backup" ]] || error "No .env backup found for rollback. Pass a backup file path: ./deploy/deploy.sh rollback .env.backup.<timestamp>"

  [[ -n "$prev_compose" ]] || prev_compose="$(get_env_value "$prev_backup" DEPLOY_COMPOSE_FILE)"
  [[ -n "$prev_compose" ]] || prev_compose="deploy/compose/docker-compose.sqlite.yml"
  [[ -n "$prev_image" ]] || prev_image="$(get_env_value "$prev_backup" HEXLM_IMAGE)"

  info "Restoring .env from $prev_backup..."
  cp "$prev_backup" .env
  chmod 600 .env
  compose_file="$prev_compose"

  info "Rolling back hexlm using $compose_file (${prev_image:-local build})..."
  if [[ "$compose_file" == *".local.yml" ]]; then
    $compose --env-file .env -f "$compose_file" up -d --build
  else
    $compose --env-file .env -f "$compose_file" pull hexlm
    $compose --env-file .env -f "$compose_file" up -d
  fi

  if wait_for_hexlm_healthy; then
    success "Rollback completed and hexlm is healthy"
  else
    warn "Rollback container did not become healthy within timeout; inspect logs with: $compose --env-file .env -f $compose_file logs -f hexlm"
    exit 1
  fi
  warn "If schema migrations ran before rollback, restore your database snapshot (SQLite: /app/runtime/data/backups/pre-migration-*.db; MySQL/Postgres: external backup)."
}

main() {
  if [[ "${1:-}" == "rollback" ]]; then
    banner
    rollback_deployment "${2:-}"
    return
  fi

  banner
  # Docker images bake ip2region*.xdb during build; only fetch host copies when explicitly requested.
  if [[ "${HEXLM_DOWNLOAD_HOST_IP2REGION:-false}" == "true" ]]; then
    ensure_ip2region_asset "IPv4" "$IP2REGION_XDB_PATH" "$IP2REGION_XDB_URL" "$IP2REGION_XDB_SHA256"
    ensure_ip2region_asset "IPv6" "$IP2REGION_V6_XDB_PATH" "$IP2REGION_V6_XDB_URL" "$IP2REGION_V6_XDB_SHA256"
  fi
  ensure_docker
  compose="$(compose_cmd)"
  build_arg=""

  existing_env=false
  env_backup_path=""
  existing_mode=""
  existing_compose=""
  existing_bind=""
  existing_port=""
  existing_image=""
  existing_proxy_mode=""
  existing_proxy_domain=""
  existing_trusted_proxies=""
  existing_jwt=""
  existing_mysql_root=""
  existing_mysql_pass=""
  existing_postgres_pass=""
  existing_redis_pass=""

  if [[ -f .env ]]; then
    existing_env=true
    existing_mode="$(get_env_value .env DEPLOY_MODE)"
    existing_compose="$(get_env_value .env DEPLOY_COMPOSE_FILE)"
    existing_bind="$(get_env_value .env BIND_HOST)"
    existing_port="$(get_env_value .env HEXLM_PORT)"
    existing_image="$(get_env_value .env HEXLM_IMAGE)"
    existing_proxy_mode="$(get_env_value .env PROXY_MODE)"
    existing_proxy_domain="$(get_env_value .env PROXY_DOMAIN)"
    existing_trusted_proxies="$(get_env_value .env SERVER_TRUSTED_PROXIES)"
    existing_jwt="$(get_env_value .env JWT_SECRET)"
    existing_mysql_root="$(get_env_value .env HEXLM_MYSQL_ROOT_PASSWORD)"
    existing_mysql_pass="$(get_env_value .env HEXLM_MYSQL_PASSWORD)"
    [[ -n "$existing_mysql_pass" ]] || existing_mysql_pass="$(get_env_value .env DB_PASSWORD)"
    existing_postgres_pass="$(get_env_value .env HEXLM_POSTGRES_PASSWORD)"
    [[ -n "$existing_postgres_pass" ]] || existing_postgres_pass="$(get_env_value .env DB_PASSWORD)"
    existing_redis_pass="$(get_env_value .env REDIS_PASSWORD)"
    info "Existing .env detected; existing secrets will be preserved and backed up before updating."
  fi

  choose_mode
  ask "Bind host" "${existing_bind:-$default_bind}" bind_host
  direct_bind_host="$bind_host"
  ask "HTTP port" "${existing_port:-8080}" port
  if ! [[ "$port" =~ ^[1-9][0-9]{0,4}$ ]] || (( port > 65535 )); then
    error "HTTP port must be an integer between 1 and 65535"
  fi
  pinned_default_image="ghcr.io/hexttx/hexlm:$(default_release_tag)"
  if [[ -n "$existing_image" && "$existing_image" != *":latest" ]]; then
    image_prompt_default="$existing_image"
  else
    image_prompt_default="$pinned_default_image"
  fi
  ask "Docker image (pinned release tag recommended)" "$image_prompt_default" image
  if [[ "$image" == *":latest" ]]; then
    warn "Using ':latest' makes upgrades non-reproducible; prefer a pinned release tag such as ${pinned_default_image}."
  fi
  ask "Proxy mode (auto/nginx/caddy/direct)" "${existing_proxy_mode:-auto}" requested_proxy_mode
  ask "Proxy domain (blank for HTTP :80)" "${existing_proxy_domain:-}" proxy_domain
  if [[ -n "$proxy_domain" && ! "$proxy_domain" =~ ^[A-Za-z0-9.-]+$ ]]; then
    error "Proxy domain must be a DNS hostname without a protocol or path"
  fi
  proxy_mode="$(detect_proxy_mode "$requested_proxy_mode")"
  trusted_proxies="$(initial_trusted_proxies_for_mode "$proxy_mode" "$existing_trusted_proxies")"
  proxy_acme_email=""
  if [[ "$proxy_mode" == "nginx" && -n "$proxy_domain" ]]; then
    ask "ACME email" "" proxy_acme_email
  fi
  if [[ "$proxy_mode" == "direct" && "$requested_proxy_mode" != "direct" ]]; then
    warn "No usable requested reverse proxy was found; using direct mode"
  elif [[ "$proxy_mode" != "direct" ]]; then
    bind_host="127.0.0.1"
    info "Using $proxy_mode; HexLM will bind to localhost and the proxy will expose public HTTP(S)"
  else
    disable_managed_proxy nginx
    disable_managed_proxy caddy
  fi

  if ! is_placeholder_secret "$existing_jwt"; then
    jwt_secret="$existing_jwt"
    info "Preserving existing JWT_SECRET from .env"
  else
    jwt_secret="$(gen_secret)"
  fi

  if [[ "$env_kind" == "mysql" ]]; then
    if ! is_placeholder_secret "$existing_mysql_root"; then
      mysql_root_password="$existing_mysql_root"
      info "Preserving existing HEXLM_MYSQL_ROOT_PASSWORD from .env"
    else
      ask "MySQL root password" "$(gen_secret)" mysql_root_password
    fi
    if ! is_placeholder_secret "$existing_mysql_pass"; then
      mysql_password="$existing_mysql_pass"
      info "Preserving existing MySQL app password from .env"
    else
      ask "MySQL app password" "$(gen_secret)" mysql_password
    fi
    if ! is_placeholder_secret "$existing_redis_pass"; then
      redis_password="$existing_redis_pass"
      info "Preserving existing REDIS_PASSWORD from .env"
    else
      ask "Redis password" "$(gen_secret)" redis_password
    fi
  elif [[ "$env_kind" == "postgres" ]]; then
    if ! is_placeholder_secret "$existing_postgres_pass"; then
      postgres_password="$existing_postgres_pass"
      info "Preserving existing PostgreSQL app password from .env"
    else
      ask "PostgreSQL app password" "$(gen_secret)" postgres_password
    fi
    if ! is_placeholder_secret "$existing_redis_pass"; then
      redis_password="$existing_redis_pass"
      info "Preserving existing REDIS_PASSWORD from .env"
    else
      ask "Redis password" "$(gen_secret)" redis_password
    fi
  fi

  if [[ "$existing_env" == true ]]; then
    env_backup_path="$(backup_existing_env)"
    success "Backed up previous .env to $env_backup_path"
    record_deploy_state "${existing_image:-$image}" "${existing_compose:-$compose_file}" "$env_backup_path" "${existing_mode:-$mode}"
  fi

  if [[ "$env_kind" == "mysql" ]]; then
    write_env_mysql
  elif [[ "$env_kind" == "postgres" ]]; then
    write_env_postgres
  else
    write_env_sqlite
  fi

  success "Updated .env for $compose_file"
  run_db_migrations
  info "Starting HexLM..."
  $compose --env-file .env -f "$compose_file" up -d $build_arg
  if ! wait_for_hexlm_healthy; then
    warn "HexLM failed post-start health check."
    if [[ -n "$env_backup_path" ]]; then
      warn "To roll back to the previous configuration and image, run: ./deploy/deploy.sh rollback"
    fi
    error "Deployment failed health verification; check logs with: $compose --env-file .env -f $compose_file logs -f hexlm"
  fi
  if [[ "$proxy_mode" != "direct" ]] && ! activate_proxy_mode; then
    fallback_to_direct "Failed to activate $proxy_mode proxy mode" "$proxy_mode"
  fi
  success "HexLM is running at http://${bind_host}:${port}"
  info "Logs: $compose --env-file .env -f $compose_file logs -f hexlm"
  if [[ -n "$env_backup_path" ]]; then
    info "Rollback: ./deploy/deploy.sh rollback (restores $env_backup_path)"
  fi
  info "The installer writes /app/secrets/hexlm-secrets.json on its own volume; back it up apart from the database"
}

if [[ "${BASH_SOURCE[0]}" == "$0" ]]; then
  cd "$REPO_ROOT"
  main "$@"
fi
