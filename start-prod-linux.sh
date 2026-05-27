#!/usr/bin/env bash
set -Eeuo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BACKEND_DIR="$ROOT_DIR/backend"
FRONTEND_DIR="$ROOT_DIR/frontend"
EXAMPLE_CONFIG="$ROOT_DIR/deploy/config.example.yaml"
BACKEND_CONFIG="$BACKEND_DIR/config.yaml"
RUN_DIR="$ROOT_DIR/.run"
LOG_DIR="$ROOT_DIR/logs"
BIN_DIR="$ROOT_DIR/bin"
PID_FILE="$RUN_DIR/sub2api.pid"
LOG_FILE="$LOG_DIR/sub2api.log"
BIN_FILE="$BIN_DIR/sub2api"

SERVER_HOST="${SERVER_HOST:-0.0.0.0}"
SERVER_PORT="${SERVER_PORT:-8080}"
DATABASE_HOST="${DATABASE_HOST:-127.0.0.1}"
DATABASE_PORT="${DATABASE_PORT:-5432}"
DATABASE_USER="${DATABASE_USER:-postgres}"
DATABASE_PASSWORD="${DATABASE_PASSWORD:-postgres}"
DATABASE_DBNAME="${DATABASE_DBNAME:-sub2api}"
REDIS_HOST="${REDIS_HOST:-127.0.0.1}"
REDIS_PORT="${REDIS_PORT:-6379}"
RUN_MODE="${RUN_MODE:-standard}"
SWAP_SIZE="${SWAP_SIZE:-4G}"
NODE_OPTIONS="${NODE_OPTIONS:---max-old-space-size=768}"
GO_BUILD_PROCS="${GO_BUILD_PROCS:-1}"
GOMEMLIMIT="${GOMEMLIMIT:-900MiB}"

COMMAND="${1:-daemon}"
case "$COMMAND" in
  install-deps|swap|build|daemon|start|stop|restart|status|logs|help|-h|--help)
    shift || true
    ;;
  *)
    COMMAND="daemon"
    ;;
esac

usage() {
  cat <<'EOF'
Usage:
  bash start-prod-linux.sh install-deps  Install Debian basics
  bash start-prod-linux.sh swap          Add 4G swap if missing
  bash start-prod-linux.sh build         Build frontend once + backend binary
  bash start-prod-linux.sh daemon        Build if needed, then start in background
  bash start-prod-linux.sh start         Start in foreground
  bash start-prod-linux.sh stop          Stop service
  bash start-prod-linux.sh restart       Restart service
  bash start-prod-linux.sh status        Show status
  bash start-prod-linux.sh logs          Tail logs

2H2G recommended first run:
  bash start-prod-linux.sh install-deps
  bash start-prod-linux.sh swap
  bash start-prod-linux.sh daemon

Environment:
  SERVER_PORT=8080
  DATABASE_HOST=127.0.0.1 DATABASE_PORT=5432 DATABASE_USER=postgres DATABASE_PASSWORD=postgres DATABASE_DBNAME=sub2api
  REDIS_HOST=127.0.0.1 REDIS_PORT=6379
  SWAP_SIZE=4G NODE_OPTIONS=--max-old-space-size=768 GOMEMLIMIT=900MiB GO_BUILD_PROCS=1
EOF
}

mkdir -p "$RUN_DIR" "$LOG_DIR" "$BIN_DIR"

need_root_for_apt() {
  if [[ "$(id -u)" -ne 0 ]]; then
    echo "This command needs root. Run as root or use sudo." >&2
    exit 1
  fi
}

need_cmd() {
  if ! command -v "$1" >/dev/null 2>&1; then
    echo "Missing command: $1" >&2
    return 1
  fi
}

install_deps() {
  need_root_for_apt
  apt update
  apt install -y curl ca-certificates git build-essential golang-go nodejs npm redis-server postgresql postgresql-contrib
  if ! command -v pnpm >/dev/null 2>&1; then
    npm install -g pnpm
  fi
  systemctl enable --now redis-server postgresql || true
}

ensure_swap() {
  need_root_for_apt
  if swapon --show | awk '{print $1}' | grep -qx "/swapfile"; then
    echo "Swap already enabled:"
    swapon --show
    return 0
  fi

  if [[ ! -f /swapfile ]]; then
    echo "Creating /swapfile ($SWAP_SIZE)..."
    fallocate -l "$SWAP_SIZE" /swapfile || dd if=/dev/zero of=/swapfile bs=1M count=4096
    chmod 600 /swapfile
    mkswap /swapfile
  fi

  swapon /swapfile
  if ! grep -q '^/swapfile ' /etc/fstab; then
    echo '/swapfile none swap sw 0 0' >> /etc/fstab
  fi
  free -h
}

ensure_config() {
  if [[ ! -f "$BACKEND_CONFIG" ]]; then
    if [[ ! -f "$EXAMPLE_CONFIG" ]]; then
      echo "deploy/config.example.yaml not found. Cannot create backend/config.yaml." >&2
      exit 1
    fi
    cp "$EXAMPLE_CONFIG" "$BACKEND_CONFIG"
    echo "Created backend/config.yaml from deploy/config.example.yaml"
  fi
}

ensure_tools() {
  need_cmd go || {
    echo "Install Go: apt install -y golang-go" >&2
    exit 1
  }
  need_cmd node || {
    echo "Install Node: apt install -y nodejs npm" >&2
    exit 1
  }
  if ! command -v pnpm >/dev/null 2>&1; then
    if command -v corepack >/dev/null 2>&1; then
      corepack enable
      corepack prepare pnpm@9 --activate
    else
      echo "Install pnpm: npm install -g pnpm" >&2
      exit 1
    fi
  fi
}

build_all() {
  ensure_tools
  ensure_config

  echo "Building frontend without dev watcher..."
  (
    cd "$FRONTEND_DIR"
    export NODE_OPTIONS="$NODE_OPTIONS"
    pnpm install --frozen-lockfile
    pnpm exec vite build
  )

  echo "Building backend binary with embedded frontend..."
  (
    cd "$BACKEND_DIR"
    version="$(tr -d '\r\n' < ./cmd/server/VERSION 2>/dev/null || echo dev)"
    export GOMEMLIMIT="$GOMEMLIMIT"
    export GOMAXPROCS="$GO_BUILD_PROCS"
    CGO_ENABLED=0 go build \
      -p "$GO_BUILD_PROCS" \
      -tags embed \
      -trimpath \
      -ldflags="-s -w -X main.Version=$version -X main.BuildType=release" \
      -o "$BIN_FILE" \
      ./cmd/server
  )

  chmod +x "$BIN_FILE"
  echo "Built: $BIN_FILE"
}

is_running() {
  [[ -f "$PID_FILE" ]] || return 1
  local pid
  pid="$(cat "$PID_FILE" 2>/dev/null || true)"
  [[ -n "$pid" ]] || return 1
  kill -0 "$pid" >/dev/null 2>&1
}

stop_service() {
  if ! is_running; then
    rm -f "$PID_FILE"
    echo "sub2api is not running"
    return 0
  fi

  local pid
  pid="$(cat "$PID_FILE")"
  echo "Stopping sub2api (pid $pid)..."
  kill "$pid" >/dev/null 2>&1 || true

  for _ in $(seq 1 30); do
    if ! kill -0 "$pid" >/dev/null 2>&1; then
      rm -f "$PID_FILE"
      echo "sub2api stopped"
      return 0
    fi
    sleep 0.2
  done

  kill -9 "$pid" >/dev/null 2>&1 || true
  rm -f "$PID_FILE"
  echo "sub2api killed"
}

start_env() {
  export SERVER_HOST="$SERVER_HOST"
  export SERVER_PORT="$SERVER_PORT"
  export SERVER_MODE="release"
  export RUN_MODE="$RUN_MODE"
  export DATABASE_HOST="$DATABASE_HOST"
  export DATABASE_PORT="$DATABASE_PORT"
  export DATABASE_USER="$DATABASE_USER"
  export DATABASE_PASSWORD="$DATABASE_PASSWORD"
  export DATABASE_DBNAME="$DATABASE_DBNAME"
  export DATABASE_SSLMODE="disable"
  export REDIS_HOST="$REDIS_HOST"
  export REDIS_PORT="$REDIS_PORT"
  export GOMEMLIMIT="${RUNTIME_GOMEMLIMIT:-512MiB}"
  export GOMAXPROCS="${RUNTIME_GOMAXPROCS:-2}"
}

print_info() {
  echo
  echo "URL:       http://$(hostname -I 2>/dev/null | awk '{print $1}'):$SERVER_PORT"
  echo "Local:     http://127.0.0.1:$SERVER_PORT"
  echo "DB:        $DATABASE_USER@$DATABASE_HOST:$DATABASE_PORT/$DATABASE_DBNAME"
  echo "Redis:     $REDIS_HOST:$REDIS_PORT"
  echo "Log:       $LOG_FILE"
  echo "PID file:  $PID_FILE"
  echo
}

daemon_service() {
  if [[ ! -x "$BIN_FILE" ]]; then
    build_all
  fi

  if is_running; then
    echo "sub2api is already running (pid $(cat "$PID_FILE"))"
    return 0
  fi

  ensure_config
  start_env
  print_info
  : > "$LOG_FILE"
  (
    cd "$BACKEND_DIR"
    exec "$BIN_FILE"
  ) >>"$LOG_FILE" 2>&1 &
  echo $! > "$PID_FILE"
  echo "sub2api started (pid $(cat "$PID_FILE"))"
}

foreground_service() {
  if [[ ! -x "$BIN_FILE" ]]; then
    build_all
  fi

  ensure_config
  start_env
  print_info
  cd "$BACKEND_DIR"
  exec "$BIN_FILE"
}

status_service() {
  if is_running; then
    echo "sub2api: running (pid $(cat "$PID_FILE"))"
  else
    echo "sub2api: stopped"
  fi
  echo "log: $LOG_FILE"
  if command -v free >/dev/null 2>&1; then
    free -h
  fi
}

case "$COMMAND" in
  help|-h|--help)
    usage
    ;;
  install-deps)
    install_deps
    ;;
  swap)
    ensure_swap
    ;;
  build)
    build_all
    ;;
  daemon)
    daemon_service
    ;;
  start)
    foreground_service
    ;;
  stop)
    stop_service
    ;;
  restart)
    stop_service
    daemon_service
    ;;
  status)
    status_service
    ;;
  logs)
    touch "$LOG_FILE"
    tail -f "$LOG_FILE"
    ;;
esac
