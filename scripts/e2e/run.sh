#!/usr/bin/env bash
# Backend end-to-end run: throwaway PostgreSQL + freshly built server, agent
# and dist artifacts, then scripts/e2e/e2e.py against them. Everything it
# starts is stopped on exit.
#
#   scripts/e2e/run.sh [e2e.py args...]      e.g. --only D,E -v
#
# Environment overrides:
#   E2E_PG_NAME   (infradash-e2e-pg)  E2E_PG_PORT (55450)   E2E_PORT (18450)
#   E2E_DIST_DIR  use existing dist artifacts (default: cross-build into the work dir)
#   E2E_WORKDIR   keep logs there (default: a new temp dir, printed at the end)
#   E2E_KEEP=1    leave the server and database running for inspection
#
# Needs: go, docker, python3 (stdlib only), curl; sha256sum for the checksum
# check. Runs as an unprivileged user; ICMP monitors need
# net.ipv4.ping_group_range to include your GID (the run notes it otherwise).
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
PG_NAME="${E2E_PG_NAME:-infradash-e2e-pg}"
PG_PORT="${E2E_PG_PORT:-55450}"
PORT="${E2E_PORT:-18450}"
WORK="${E2E_WORKDIR:-$(mktemp -d "${TMPDIR:-/tmp}/infradash-e2e.XXXXXX")}"
BIN="$WORK/bin"
SERVER_PID=""
PG_STARTED=""

log() { printf '\033[1m==> %s\033[0m\n' "$*"; }

cleanup() {
	local code=$?
	if [[ "${E2E_KEEP:-}" == "1" ]]; then
		log "E2E_KEEP=1: server pid ${SERVER_PID:-?} and container $PG_NAME left running"
	else
		[[ -n "$SERVER_PID" ]] && kill "$SERVER_PID" 2>/dev/null && wait "$SERVER_PID" 2>/dev/null || true
		# Only stop a container this run started (never someone else's of the same name).
		[[ -n "$PG_STARTED" ]] && docker stop "$PG_NAME" >/dev/null 2>&1 || true
	fi
	log "logs: $WORK"
	exit "$code"
}
trap cleanup EXIT INT TERM

mkdir -p "$BIN"
log "building server and agent into $BIN"
(cd "$ROOT" && go build -o "$BIN/infradash-server" ./cmd/infradash-server && go build -o "$BIN/infradash-agent" ./cmd/infradash-agent)

DIST="${E2E_DIST_DIR:-}"
if [[ -z "$DIST" ]]; then
	DIST="$WORK/dist"
	log "cross-building dist artifacts into $DIST"
	mkdir -p "$DIST"
	for arch in amd64 arm64; do
		for b in infradash-agent infradash-installer; do
			(cd "$ROOT" && CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -trimpath -ldflags "-s -w" \
				-o "$DIST/linux-$arch-$b" "./cmd/$b")
		done
	done
	(cd "$DIST" && sha256sum linux-* >checksums.txt)
fi

log "starting PostgreSQL ($PG_NAME on 127.0.0.1:$PG_PORT)"
docker run -d --rm --name "$PG_NAME" -e POSTGRES_PASSWORD=test -p "127.0.0.1:$PG_PORT:5432" \
	postgres:17-alpine -c max_connections=200 >/dev/null
PG_STARTED=1
for _ in $(seq 1 60); do
	docker exec "$PG_NAME" pg_isready -U postgres -h 127.0.0.1 >/dev/null 2>&1 && break
	sleep 1
done

SETUP_TOKEN="e2e-setup-$(head -c 16 /dev/urandom | od -An -tx1 | tr -d ' \n')"
log "starting the server on 127.0.0.1:$PORT"
INFRADASH_DATABASE_URL="postgres://postgres:test@127.0.0.1:$PG_PORT/postgres?sslmode=disable" \
INFRADASH_SECRET_KEY="$(head -c 32 /dev/urandom | base64)" \
INFRADASH_LISTEN="127.0.0.1:$PORT" \
INFRADASH_PUBLIC_URL="http://127.0.0.1:$PORT" \
INFRADASH_INSECURE_COOKIES=true \
INFRADASH_DIST_DIR="$DIST" \
INFRADASH_SETUP_TOKEN="$SETUP_TOKEN" \
INFRADASH_LOG_LEVEL=debug \
INFRADASH_LOG_FORMAT=text \
	"$BIN/infradash-server" >"$WORK/server.log" 2>&1 &
SERVER_PID=$!
for _ in $(seq 1 100); do
	curl -sf "http://127.0.0.1:$PORT/readyz" >/dev/null 2>&1 && break
	kill -0 "$SERVER_PID" 2>/dev/null || { tail -30 "$WORK/server.log"; exit 1; }
	sleep 0.2
done

log "running scenarios"
python3 "$ROOT/scripts/e2e/e2e.py" --server "http://127.0.0.1:$PORT" --setup-token "$SETUP_TOKEN" \
	--agent-bin "$BIN/infradash-agent" --server-log "$WORK/server.log" --workdir "$WORK/scenarios" \
	--pg-container "$PG_NAME" "$@"
