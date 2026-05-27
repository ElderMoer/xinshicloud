#!/usr/bin/env bash
set -Eeuo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BACKEND_DIR="$ROOT_DIR/backend"
FRONTEND_DIR="$ROOT_DIR/frontend"
EXAMPLE_CONFIG="$ROOT_DIR/deploy/config.example.yaml"
BACKEND_CONFIG="$BACKEND_DIR/config.yaml"
RUN_DIR="$ROOT_DIR/.run"
LOG_DIR="$ROOT_DIR/logs"
BACKEND_LOG="$LOG_DIR/backend.log"
FRONTEND_LOG="$LOG_DIR/frontend.log"
BACKEND_PID_FILE="$RUN_DIR/backend.pid"
FRONTEND_PID_FILE="$RUN_DIR/frontend.pid"

BACKEND_HOST="${BACKEND_HOST:-0.0.0.0}"
BACKEND_PORT="${BACKEND_PORT:-8080}"
FRONTEND_HOST="${FRONTEND_HOST:-0.0.0.0}"
FRONTEND_PORT="${FRONTEND_PORT:-3000}"
DATABASE_HOST="${DATABASE_HOST:-localhost}"
DATABASE_PORT="${DATABASE_PORT:-5432}"
DATABASE_USER="${DATABASE_USER:-postgres}"
DATABASE_PASSWORD="${DATABASE_PASSWORD:-postgres}"
DATABASE_DBNAME="${DATABASE_DBNAME:-sub2api}"
REDIS_HOST="${REDIS_HOST:-localhost}"
REDIS_PORT="${REDIS_PORT:-6379}"
RUN_MODE="${RUN_MODE:-standard}"
NO_INSTALL="${NO_INSTALL:-0}"

COMMAND="${1:-start}"
case "$COMMAND" in
  start|daemon|stop|restart|status|logs|help|-h|--help)
    shift || true
    ;;
  *)
    COMMAND="start"
    ;;
esac

usage() {
  cat <<'EOF'
Usage:
  bash start-all-linux.sh                 Start frontend + backend in foreground
  bash start-all-linux.sh daemon          Start frontend + backend in background
  bash start-all-linux.sh stop            Stop background services
  bash start-all-linux.sh restart         Restart in background
  bash start-all-linux.sh status          Show process status
  bash start-all-linux.sh logs            Tail backend/frontend logs

Options:
  --simple              Start backend with RUN_MODE=simple
  --no-install          Skip frontend pnpm install even if node_modules is missing
  --backend-port PORT   Backend port, default: 8080
  --frontend-port PORT  Frontend port, default: 3000

Environment overrides:
  BACKEND_HOST BACKEND_PORT FRONTEND_HOST FRONTEND_PORT
  DATABASE_HOST DATABASE_PORT DATABASE_USER DATABASE_PASSWORD DATABASE_DBNAME
  REDIS_HOST REDIS_PORT RUN_MODE NO_INSTALL

Install basics on Debian:
  apt update
  apt install -y curl ca-certificates git nodejs npm redis-server postgresql postgresql-contrib
  npm install -g pnpm

Install Go if missing:
  apt install -y golang-go
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --simple)
      RUN_MODE="simple"
      shift
      ;;
    --no-install)
      NO_INSTALL="1"
      shift
      ;;
    --backend-port)
      BACKEND_PORT="${2:?missing backend port}"
      shift 2
      ;;
    --frontend-port)
      FRONTEND_PORT="${2:?missing frontend port}"
      shift 2
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "Unknown option: $1" >&2
      usage
      exit 1
      ;;
  esac
done

mkdir -p "$RUN_DIR" "$LOG_DIR"

print_install_hint() {
  case "$1" in
    go)
      cat >&2 <<'EOF'
Missing command: go
Install on Debian:
  apt update
  apt install -y golang-go

If the repository requires a newer Go than Debian provides, install official Go manually.
EOF
      ;;
    node)
      cat >&2 <<'EOF'
Missing command: node
Install on Debian:
  apt update
  apt install -y nodejs npm
EOF
      ;;
    pnpm)
      cat >&2 <<'EOF'
Missing command: pnpm
Install:
  npm install -g pnpm
EOF
      ;;
    *)
      echo "Missing command: $1" >&2
      ;;
  esac
}

need_cmd() {
  if ! command -v "$1" >/dev/null 2>&1; then
    print_install_hint "$1"
    exit 1
  fi
}

is_running() {
  local pid_file="$1"
  [[ -f "$pid_file" ]] || return 1
  local pid
  pid="$(cat "$pid_file" 2>/dev/null || true)"
  [[ -n "$pid" ]] || return 1
  kill -0 "$pid" >/dev/null 2>&1
}

stop_pid_file() {
  local name="$1"
  local pid_file="$2"

  if ! is_running "$pid_file"; then
    rm -f "$pid_file"
    echo "$name is not running"
    return 0
  fi

  local pid
  pid="$(cat "$pid_file")"
  echo "Stopping $name (pid $pid)..."
  kill "$pid" >/dev/null 2>&1 || true

  for _ in $(seq 1 20); do
    if ! kill -0 "$pid" >/dev/null 2>&1; then
      rm -f "$pid_file"
      echo "$name stopped"
      return 0
    fi
    sleep 0.2
  done

  echo "$name did not stop cleanly; killing..."
  kill -9 "$pid" >/dev/null 2>&1 || true
  rm -f "$pid_file"
}

stop_all() {
  stop_pid_file "frontend" "$FRONTEND_PID_FILE"
  stop_pid_file "backend" "$BACKEND_PID_FILE"
}

status_all() {
  if is_running "$BACKEND_PID_FILE"; then
    echo "backend:  running (pid $(cat "$BACKEND_PID_FILE"))"
  else
    echo "backend:  stopped"
  fi

  if is_running "$FRONTEND_PID_FILE"; then
    echo "frontend: running (pid $(cat "$FRONTEND_PID_FILE"))"
  else
    echo "frontend: stopped"
  fi

  echo "backend log:  $BACKEND_LOG"
  echo "frontend log: $FRONTEND_LOG"
}

check_tcp() {
  local host="$1"
  local port="$2"

  if command -v nc >/dev/null 2>&1; then
    nc -z -w 1 "$host" "$port" >/dev/null 2>&1
    return $?
  fi

  timeout 1 bash -c "cat < /dev/null > /dev/tcp/$host/$port" >/dev/null 2>&1
}

prepare() {
  if [[ ! -f "$BACKEND_DIR/go.mod" ]]; then
    echo "backend/go.mod not found. Please run from project root." >&2
    exit 1
  fi

  if [[ ! -f "$FRONTEND_DIR/package.json" ]]; then
    echo "frontend/package.json not found. Please run from project root." >&2
    exit 1
  fi

  need_cmd go
  need_cmd node

  if ! command -v pnpm >/dev/null 2>&1; then
    if command -v corepack >/dev/null 2>&1; then
      echo "pnpm not found. Enabling pnpm with corepack..."
      corepack enable
      corepack prepare pnpm@9 --activate
    else
      print_install_hint pnpm
      exit 1
    fi
  fi

  if [[ ! -f "$BACKEND_CONFIG" ]]; then
    if [[ ! -f "$EXAMPLE_CONFIG" ]]; then
      echo "deploy/config.example.yaml not found. Cannot create backend/config.yaml." >&2
      exit 1
    fi
    cp "$EXAMPLE_CONFIG" "$BACKEND_CONFIG"
    echo "Created backend/config.yaml from deploy/config.example.yaml"
  fi

  if [[ "$NO_INSTALL" != "1" && ! -d "$FRONTEND_DIR/node_modules" ]]; then
    echo "frontend/node_modules not found. Installing frontend dependencies..."
    (cd "$FRONTEND_DIR" && pnpm install --frozen-lockfile)
  fi

  if ! check_tcp "$DATABASE_HOST" "$DATABASE_PORT"; then
    echo "Warning: PostgreSQL is not reachable at $DATABASE_HOST:$DATABASE_PORT. Backend may fail." >&2
  fi

  if ! check_tcp "$REDIS_HOST" "$REDIS_PORT"; then
    echo "Warning: Redis is not reachable at $REDIS_HOST:$REDIS_PORT. Backend may fail." >&2
  fi
}

print_start_info() {
  echo
  echo "Backend:       http://localhost:$BACKEND_PORT"
  echo "Frontend:      http://localhost:$FRONTEND_PORT"
  echo "Backend DB:    $DATABASE_USER@$DATABASE_HOST:$DATABASE_PORT/$DATABASE_DBNAME"
  echo "Backend Redis: $REDIS_HOST:$REDIS_PORT"
  echo "Run mode:      $RUN_MODE"
  echo "Backend log:   $BACKEND_LOG"
  echo "Frontend log:  $FRONTEND_LOG"
  echo
}

start_backend() {
  (
    cd "$BACKEND_DIR"
    export SERVER_HOST="$BACKEND_HOST"
    export SERVER_PORT="$BACKEND_PORT"
    export SERVER_MODE="debug"
    export RUN_MODE="$RUN_MODE"
    export DATABASE_HOST="$DATABASE_HOST"
    export DATABASE_PORT="$DATABASE_PORT"
    export DATABASE_USER="$DATABASE_USER"
    export DATABASE_PASSWORD="$DATABASE_PASSWORD"
    export DATABASE_DBNAME="$DATABASE_DBNAME"
    export DATABASE_SSLMODE="disable"
    export REDIS_HOST="$REDIS_HOST"
    export REDIS_PORT="$REDIS_PORT"
    exec go run ./cmd/server
  ) >>"$BACKEND_LOG" 2>&1 &
  echo $! > "$BACKEND_PID_FILE"
}

start_frontend() {
  (
    cd "$FRONTEND_DIR"
    export VITE_DEV_PORT="$FRONTEND_PORT"
    export VITE_DEV_PROXY_TARGET="http://127.0.0.1:$BACKEND_PORT"
    exec pnpm run dev -- --host "$FRONTEND_HOST"
  ) >>"$FRONTEND_LOG" 2>&1 &
  echo $! > "$FRONTEND_PID_FILE"
}

start_all_background() {
  if is_running "$BACKEND_PID_FILE" || is_running "$FRONTEND_PID_FILE"; then
    echo "Some service is already running. Use restart or stop first."
    status_all
    exit 1
  fi

  prepare
  : > "$BACKEND_LOG"
  : > "$FRONTEND_LOG"
  print_start_info
  start_backend
  start_frontend
  status_all
}

start_all_foreground() {
  start_all_background
  echo
  echo "Foreground mode. Press Ctrl+C to stop both services."
  trap stop_all EXIT INT TERM
  tail -n +1 -f "$BACKEND_LOG" "$FRONTEND_LOG" &
  local tail_pid=$!
  while is_running "$BACKEND_PID_FILE" && is_running "$FRONTEND_PID_FILE"; do
    sleep 1
  done
  kill "$tail_pid" >/dev/null 2>&1 || true
}

case "$COMMAND" in
  help|-h|--help)
    usage
    ;;
  stop)
    stop_all
    ;;
  status)
    status_all
    ;;
  logs)
    touch "$BACKEND_LOG" "$FRONTEND_LOG"
    tail -f "$BACKEND_LOG" "$FRONTEND_LOG"
    ;;
  restart)
    stop_all
    start_all_background
    ;;
  daemon)
    start_all_background
    ;;
  start)
    start_all_foreground
    ;;
esac
