#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
cd "$REPO_ROOT"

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

write_env_mysql() {
  cp deploy/env/.env.example .env
  set_env BIND_HOST "$bind_host"
  set_env HEXLM_PORT "$port"
  set_env HEXLM_IMAGE "$image"
  set_env JWT_SECRET "$jwt_secret"
  set_env HEXLM_MASTER_SALT "$master_salt"
  set_env DB_PASSWORD "$mysql_password"
  set_env HEXLM_MYSQL_ROOT_PASSWORD "$mysql_root_password"
  set_env HEXLM_MYSQL_PASSWORD "$mysql_password"
  set_env REDIS_PASSWORD "$redis_password"
  write_proxy_env
}

write_env_sqlite() {
  cp deploy/env/.env.sqlite.example .env
  set_env BIND_HOST "$bind_host"
  set_env HEXLM_PORT "$port"
  set_env HEXLM_IMAGE "$image"
  set_env JWT_SECRET "$jwt_secret"
  set_env HEXLM_MASTER_SALT "$master_salt"
  write_proxy_env
}

write_proxy_env() {
  set_env PROXY_MODE "$proxy_mode"
  set_env PROXY_DOMAIN "$proxy_domain"
  set_env SERVER_PROXY_MODE "$proxy_mode"
  set_env SERVER_TRUSTED_PROXIES "${trusted_proxies:-}"
}

set_env() {
  local key="$1" value="$2"
  if grep -q "^${key}=" .env; then
    sed -i.bak "s|^${key}=.*|${key}=${value}|" .env
  else
    printf "%s=%s\n" "$key" "$value" >> .env
  fi
  rm -f .env.bak
}

choose_mode() {
  cat <<'EOF'
Choose deployment mode:
  1) Docker image + MySQL
  2) Local source build + MySQL
  3) Docker image + SQLite
  4) Local source build + SQLite
EOF
  ask "Mode" "3" mode
  case "$mode" in
    1) compose_file="deploy/compose/docker-compose.yml"; env_kind="mysql"; default_bind="0.0.0.0" ;;
    2) compose_file="deploy/compose/docker-compose.local.yml"; env_kind="mysql"; default_bind="0.0.0.0"; build_arg="--build" ;;
    3) compose_file="deploy/compose/docker-compose.sqlite.yml"; env_kind="sqlite"; default_bind="127.0.0.1" ;;
    4) compose_file="deploy/compose/docker-compose.sqlite.local.yml"; env_kind="sqlite"; default_bind="127.0.0.1"; build_arg="--build" ;;
    *) error "Invalid mode: $mode" ;;
  esac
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
  $compose --env-file .env -f "$compose_file" up -d $build_arg
}

activate_proxy_mode() {
  [[ "$proxy_mode" != "direct" ]] || return 0
  trusted_proxies="$(trusted_proxies_for_hexlm)" || return 1
  set_env SERVER_TRUSTED_PROXIES "$trusted_proxies"
  $compose --env-file .env -f "$compose_file" up -d $build_arg
  case "$proxy_mode" in
    nginx) install_nginx_proxy ;;
    caddy) install_caddy_proxy ;;
  esac
}

main() {
  banner
  ensure_ip2region_asset "IPv4" "$IP2REGION_XDB_PATH" "$IP2REGION_XDB_URL" "$IP2REGION_XDB_SHA256"
  ensure_ip2region_asset "IPv6" "$IP2REGION_V6_XDB_PATH" "$IP2REGION_V6_XDB_URL" "$IP2REGION_V6_XDB_SHA256"
  ensure_docker
  compose="$(compose_cmd)"
  build_arg=""

  choose_mode
  ask "Bind host" "$default_bind" bind_host
  direct_bind_host="$bind_host"
  ask "HTTP port" "8080" port
  if ! [[ "$port" =~ ^[1-9][0-9]{0,4}$ ]] || (( port > 65535 )); then
    error "HTTP port must be an integer between 1 and 65535"
  fi
  ask "Docker image" "ghcr.io/hexttx/hexlm:latest" image
  ask "Proxy mode (auto/nginx/caddy/direct)" "auto" requested_proxy_mode
  ask "Proxy domain (blank for HTTP :80)" "" proxy_domain
  if [[ -n "$proxy_domain" && ! "$proxy_domain" =~ ^[A-Za-z0-9.-]+$ ]]; then
    error "Proxy domain must be a DNS hostname without a protocol or path"
  fi
  proxy_mode="$(detect_proxy_mode "$requested_proxy_mode")"
  trusted_proxies=""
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

  jwt_secret="$(gen_secret)"
  master_salt="$(gen_secret)"

  if [[ "$env_kind" == "mysql" ]]; then
    ask "MySQL root password" "$(gen_secret)" mysql_root_password
    ask "MySQL app password" "$(gen_secret)" mysql_password
    ask "Redis password" "$(gen_secret)" redis_password
    write_env_mysql
  else
    write_env_sqlite
  fi

  success "Wrote .env for $compose_file"
  info "Starting HexLM..."
  $compose --env-file .env -f "$compose_file" up -d $build_arg
  if [[ "$proxy_mode" != "direct" ]] && ! activate_proxy_mode; then
    fallback_to_direct "Failed to activate $proxy_mode proxy mode" "$proxy_mode"
  fi
  success "HexLM is starting at http://${bind_host}:${port}"
  info "Logs: $compose --env-file .env -f $compose_file logs -f hexlm"
}

main "$@"
