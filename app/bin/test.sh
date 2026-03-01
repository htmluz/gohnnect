#!/usr/bin/env bash
#
# bin/test.sh — Full integration test runner for Gohnnect.
#
# Spins up a temporary PostgreSQL container via podman, runs all unit tests
# and integration (e2e) tests, then tears down the container.
#
# Usage:
#   ./bin/test.sh              # run all tests (unit + integration)
#   ./bin/test.sh --unit       # run only unit tests (no DB needed)
#   ./bin/test.sh --e2e        # run only integration tests
#   ./bin/test.sh --verbose    # verbose output
#   ./bin/test.sh --keep       # keep the postgres container running after tests
#
# Exit code: 0 on success, 1 on any test failure.

set -euo pipefail

# ---- Configuration -----------------------------------------------------------

CONTAINER_NAME="gohnnect-test-pg"
PG_IMAGE="docker.io/postgres:18-alpine"
PG_USER="gohnnect"
PG_PASS="gohnnect"
PG_DB="gohnnect"
PG_PORT="5433"  # Use non-default port to avoid conflict with dev DB
TEST_DB_URL="postgres://${PG_USER}:${PG_PASS}@localhost:${PG_PORT}/${PG_DB}?sslmode=disable"

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
APP_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"

# ---- Flags -------------------------------------------------------------------

RUN_UNIT=true
RUN_E2E=true
VERBOSE=""
KEEP_CONTAINER=false

for arg in "$@"; do
  case "$arg" in
    --unit)    RUN_E2E=false ;;
    --e2e)     RUN_UNIT=false ;;
    --verbose) VERBOSE="-v" ;;
    --keep)    KEEP_CONTAINER=true ;;
    --help|-h)
      echo "Usage: $0 [--unit] [--e2e] [--verbose] [--keep]"
      exit 0
      ;;
    *)
      echo "Unknown flag: $arg"
      exit 1
      ;;
  esac
done

# ---- Helpers -----------------------------------------------------------------

RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[0;33m'
CYAN='\033[0;36m'
NC='\033[0m'

info()  { echo -e "${CYAN}[INFO]${NC}  $*"; }
ok()    { echo -e "${GREEN}[OK]${NC}    $*"; }
warn()  { echo -e "${YELLOW}[WARN]${NC}  $*"; }
fail()  { echo -e "${RED}[FAIL]${NC}  $*"; }

cleanup() {
  if [ "$KEEP_CONTAINER" = true ]; then
    warn "Keeping container ${CONTAINER_NAME} running (--keep flag set)"
    warn "Stop it later with: podman rm -f ${CONTAINER_NAME}"
    return
  fi
  if podman container exists "${CONTAINER_NAME}" 2>/dev/null; then
    info "Removing test container ${CONTAINER_NAME}..."
    podman rm -f "${CONTAINER_NAME}" > /dev/null 2>&1 || true
  fi
}

trap cleanup EXIT

# ---- Vet + Build check ------------------------------------------------------

info "Running go vet..."
(cd "$APP_DIR" && go vet ./...)
ok "go vet passed"

info "Checking build (including integration tag)..."
(cd "$APP_DIR" && go build -tags integration ./...)
ok "Build OK"

# ---- Unit tests --------------------------------------------------------------

UNIT_EXIT=0
if [ "$RUN_UNIT" = true ]; then
  echo ""
  info "=== Unit Tests ==="
  if (cd "$APP_DIR" && go test $VERBOSE -count=1 ./...); then
    ok "Unit tests passed"
  else
    fail "Unit tests FAILED"
    UNIT_EXIT=1
  fi
fi

# ---- Integration tests (needs postgres) --------------------------------------

E2E_EXIT=0
if [ "$RUN_E2E" = true ]; then
  echo ""
  info "=== Integration Tests ==="

  # Start PostgreSQL container if not already running.
  if podman container exists "${CONTAINER_NAME}" 2>/dev/null; then
    info "Container ${CONTAINER_NAME} already exists, removing..."
    podman rm -f "${CONTAINER_NAME}" > /dev/null 2>&1
  fi

  info "Starting PostgreSQL container (${PG_IMAGE}) on port ${PG_PORT}..."
  podman run -d \
    --name "${CONTAINER_NAME}" \
    -e POSTGRES_USER="${PG_USER}" \
    -e POSTGRES_PASSWORD="${PG_PASS}" \
    -e POSTGRES_DB="${PG_DB}" \
    -p "${PG_PORT}:5432" \
    "${PG_IMAGE}" > /dev/null

  # Wait for postgres to be ready.
  info "Waiting for PostgreSQL to be ready..."
  RETRIES=30
  until podman exec "${CONTAINER_NAME}" pg_isready -U "${PG_USER}" -d "${PG_DB}" > /dev/null 2>&1; do
    RETRIES=$((RETRIES - 1))
    if [ "$RETRIES" -le 0 ]; then
      fail "PostgreSQL did not become ready in time"
      exit 1
    fi
    sleep 1
  done
  ok "PostgreSQL is ready"

  # Run integration tests.
  info "Running integration tests..."
  export TEST_DB_URL
  if (cd "$APP_DIR" && go test $VERBOSE -tags integration -count=1 -timeout 120s ./internal/e2e/...); then
    ok "Integration tests passed"
  else
    fail "Integration tests FAILED"
    E2E_EXIT=1
  fi
fi

# ---- Summary -----------------------------------------------------------------

echo ""
echo "============================================"
if [ "$UNIT_EXIT" -eq 0 ] && [ "$E2E_EXIT" -eq 0 ]; then
  ok "All tests passed"
  exit 0
else
  [ "$UNIT_EXIT" -ne 0 ] && fail "Unit tests failed"
  [ "$E2E_EXIT" -ne 0 ]  && fail "Integration tests failed"
  exit 1
fi
