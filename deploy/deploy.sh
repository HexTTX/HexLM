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

IP2REGION_XDB_URL="${IP2REGION_XDB_URL:-https://raw.githubusercontent.com/lionsoul2014/ip2region/82a73fa60d8c/data/ip2region_v4.xdb}"
IP2REGION_XDB_SHA256="${IP2REGION_XDB_SHA256:-cabf0493883e94015da95ce9ef22b514d9494eb47f66b22942c7710c5d6720be}"
IP2REGION_XDB_PATH="${IP2REGION_XDB_PATH:-assets/ip2region.xdb}"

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
  local path="$IP2REGION_XDB_PATH"
  mkdir -p "$(dirname "$path")"

  if [[ -f "$path" ]] && printf "%s  %s\n" "$IP2REGION_XDB_SHA256" "$path" | sha256sum -c - >/dev/null 2>&1; then
    success "ip2region database is ready"
    return
  fi

  info "Downloading ip2region database..."
  local tmp="${path}.tmp"
  rm -f "$tmp"
  download_file "$IP2REGION_XDB_URL" "$tmp"
  printf "%s  %s\n" "$IP2REGION_XDB_SHA256" "$tmp" | sha256sum -c - >/dev/null
  mv "$tmp" "$path"
  success "Downloaded ip2region database"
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
}

write_env_sqlite() {
  cp deploy/env/.env.sqlite.example .env
  set_env BIND_HOST "$bind_host"
  set_env HEXLM_PORT "$port"
  set_env HEXLM_IMAGE "$image"
  set_env JWT_SECRET "$jwt_secret"
  set_env HEXLM_MASTER_SALT "$master_salt"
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

main() {
  banner
  ensure_ip2region_asset
  ensure_docker
  compose="$(compose_cmd)"
  build_arg=""

  choose_mode
  ask "Bind host" "$default_bind" bind_host
  ask "HTTP port" "8080" port
  ask "Docker image" "ghcr.io/hexttx/hexlm:latest" image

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
  success "HexLM is starting at http://${bind_host}:${port}"
  info "Logs: $compose --env-file .env -f $compose_file logs -f hexlm"
}

main "$@"
