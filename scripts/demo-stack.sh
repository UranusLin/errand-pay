#!/usr/bin/env bash
# Local demo / e2e stack: anvil (chain 44005) + contracts against a mock tUSD8 + Postgres database
# errand_e2e_web + `errand serve` + the web dashboard on http://localhost:${WEB_PORT:-3100}.
# Everything is torn down on exit (Ctrl-C, SIGTERM). Prints ERRAND_STACK_READY when usable.
#
# Env: WEB_PORT (3100), WEB_MODE (prod = next build + start, dev = next dev), STACK_INFO
# (path of a JSON file describing the stack for tests; default web/e2e/.stack.json).
# Keys below are anvil's well-known public dev keys: never use them anywhere real.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
WEB_PORT="${WEB_PORT:-3100}"
WEB_MODE="${WEB_MODE:-prod}"
STACK_INFO="${STACK_INFO:-$ROOT/web/e2e/.stack.json}"
DB_NAME="errand_e2e_web"
FALLBACK_COMMIT="c7d8099"

RELAYER_PK="0xac0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80"  # anvil #0
DEPLOYER_PK="0x2a871d0798f97d79848a013d4936a73bf4cc922c825d33c1cf7073dff6d409c6" # anvil #9
OWNER_ADDR="0x70997970C51812dc3A010C7d01b50e0d17dc79C8"                            # anvil #1 (test wallet)

TMP="$(mktemp -d "${TMPDIR:-/tmp}/errand-stack.XXXXXX")"
PIDS=()
WORKTREE=""

log() { printf '[stack] %s\n' "$*" >&2; }

cleanup() {
  local code=$?
  trap - EXIT INT TERM
  log "shutting down"
  for ((i = ${#PIDS[@]} - 1; i >= 0; i--)); do
    kill "${PIDS[i]}" 2>/dev/null || true
  done
  for p in ${PIDS[@]+"${PIDS[@]}"}; do wait "$p" 2>/dev/null || true; done
  if [[ -n "$WORKTREE" ]]; then git -C "$ROOT" worktree remove --force "$WORKTREE" >/dev/null 2>&1 || true; fi
  rm -f "$STACK_INFO"
  rm -rf "$TMP"
  exit "$code"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

free_port() { python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1]); s.close()'; }

wait_for() { # url, what, seconds
  local url="$1" what="$2" secs="${3:-60}"
  for ((i = 0; i < secs * 4; i++)); do
    if curl -fsS -o /dev/null "$url" 2>/dev/null; then return 0; fi
    sleep 0.25
  done
  log "timed out waiting for $what ($url)"
  return 1
}

for bin in anvil forge cast go docker pnpm curl python3 jq; do
  command -v "$bin" >/dev/null || { log "missing $bin"; exit 1; }
done
if curl -fsS -o /dev/null "http://localhost:$WEB_PORT" 2>/dev/null; then
  log "port $WEB_PORT is already in use"; exit 1
fi

# ---------------------------------------------------------------- anvil
ANVIL_PORT="$(free_port)"
RPC="http://127.0.0.1:$ANVIL_PORT"
anvil --chain-id 44005 --port "$ANVIL_PORT" --silent &
PIDS+=($!)
for ((i = 0; i < 80; i++)); do cast chain-id --rpc-url "$RPC" >/dev/null 2>&1 && break; sleep 0.25; done
log "anvil on $RPC"

# ---------------------------------------------------------------- contracts (mock token)
cd "$ROOT/contracts"
forge build --quiet
DEPLOYER_ADDR="$(cast wallet address "$DEPLOYER_PK")"
create() { # contract, constructor args...
  local c="$1"; shift
  local args=()
  if (($#)); then args=(--constructor-args "$@"); fi
  forge create "$c" --rpc-url "$RPC" --private-key "$DEPLOYER_PK" --broadcast --json ${args[@]+"${args[@]}"} | jq -r .deployedTo
}
TOKEN="$(create test/mocks/MockTUSD8.sol:MockTUSD8 "$DEPLOYER_ADDR")"
CHANNEL="$(create src/PaymentChannel.sol:PaymentChannel)"
ESCROW="$(create src/Escrow.sol:Escrow "$TOKEN" 600 "$DEPLOYER_ADDR")"
FACTORY="$(create src/AgentVaultFactory.sol:AgentVaultFactory "$TOKEN" "$CHANNEL" "$ESCROW" "(5000000,2000000,false)")"
cast send "$TOKEN" "mint(address,uint256)" "$OWNER_ADDR" 1000000000 --rpc-url "$RPC" --private-key "$DEPLOYER_PK" >/dev/null
DEPLOYMENTS="$TMP/deployments.json"
jq -n --arg token "$TOKEN" --arg ch "$CHANNEL" --arg esc "$ESCROW" --arg fac "$FACTORY" --arg dep "$DEPLOYER_ADDR" \
  '{chainId: 44005, token: $token, paymentChannel: $ch, escrow: $esc, factory: $fac, startBlock: 0, disputeWindow: 600, arbiter: $dep, deployer: $dep}' \
  >"$DEPLOYMENTS"
log "contracts: factory $FACTORY token $TOKEN"
cd "$ROOT"

# ---------------------------------------------------------------- postgres (errand compose service only)
pg_container() { docker ps --filter "label=com.docker.compose.service=postgres" --filter "publish=55432" --format '{{.Names}}' | grep -i errand | head -n1 || true; }
PG="$(pg_container)"
if [[ -z "$PG" ]]; then
  log "starting Postgres (docker compose, port 55432)"
  docker compose -f "$ROOT/docker-compose.yml" up -d --wait postgres >/dev/null
  PG="$(pg_container)"
fi
[[ -n "$PG" ]] || { log "errand Postgres container not found"; exit 1; }
docker exec "$PG" psql -q -U errand -d errand -c "DROP DATABASE IF EXISTS $DB_NAME WITH (FORCE)" >/dev/null
docker exec "$PG" psql -q -U errand -d errand -c "CREATE DATABASE $DB_NAME" >/dev/null
log "database $DB_NAME recreated in $PG"

# ---------------------------------------------------------------- errand serve
SRC="$ROOT"
if ! (cd "$ROOT" && go build -o "$TMP/errand" ./cmd/errand) 2>"$TMP/build.log"; then
  sed 's/^/[stack]   /' "$TMP/build.log" >&2 || true
  if [[ "${E2E_ALLOW_FALLBACK:-}" != "1" ]]; then
    log "!!!!!!!! the Go tree does not build: refusing to test against an old server."
    log "!!!!!!!! set E2E_ALLOW_FALLBACK=1 to build from the pinned commit $FALLBACK_COMMIT instead."
    exit 1
  fi
  log "!!!!!!!! WARNING: FALLBACK SERVER from pinned commit $FALLBACK_COMMIT, NOT the working tree !!!!!!!!"
  WORKTREE="$TMP/worktree"
  git -C "$ROOT" worktree add --detach "$WORKTREE" "$FALLBACK_COMMIT" >/dev/null 2>&1
  SRC="$WORKTREE"
  (cd "$WORKTREE" && go build -o "$TMP/errand" ./cmd/errand)
fi
API_PORT="$(free_port)"
API="http://127.0.0.1:$API_PORT"
export ERRAND_DATABASE_URL="postgres://errand:errand@localhost:55432/$DB_NAME?sslmode=disable"
export ERRAND_SESSION_SECRET="$(openssl rand -hex 32)"
export ERRAND_RELAYER_PK="$RELAYER_PK"
export ERRAND_RPC_URL="$RPC"
export ERRAND_CHAIN_ID=44005
export ERRAND_DEPLOYMENTS="$DEPLOYMENTS"
export ERRAND_HTTP_ADDR="127.0.0.1:$API_PORT"
export ERRAND_PUBLIC_ORIGIN="http://localhost:$WEB_PORT"
export ERRAND_AGENT_ENABLED=false
export ERRAND_CONFIRMATIONS=0
export ERRAND_POLL_INTERVAL=500ms
export ERRAND_TRUST_PROXY=false
"$TMP/errand" migrate >/dev/null
(cd "$SRC" && exec "$TMP/errand" serve) 2>"$TMP/serve.log" &
PIDS+=($!)
wait_for "$API/healthz" "errand serve" 60 || { tail -n 40 "$TMP/serve.log" >&2; exit 1; }
log "api on $API (log: $TMP/serve.log)"

# ---------------------------------------------------------------- web
cd "$ROOT/web"
export ERRAND_API_URL="$API"
export ERRAND_WEB_DIST=".next-e2e"
export NEXT_TELEMETRY_DISABLED=1
# Explicit env only: these override anything in web/.env* (process env wins over Next's .env
# loading), so a developer's local files cannot point the e2e build elsewhere.
export NEXT_PUBLIC_WC_PROJECT_ID=""
export ERRAND_WEB_DEPLOYMENTS="$ROOT/contracts/script/deployments/44005.json"
# The dashboard's independent vault check reads factory.vaultOf(owner) from this chain.
export ERRAND_WEB_RPC_URL="$RPC"
export ERRAND_WEB_FACTORY="$FACTORY"
shopt -s nullglob
for f in "$ROOT"/web/.env*; do
  [[ "$(basename "$f")" == ".env.example" ]] && continue
  log "note: $(basename "$f") exists in web/; the e2e stack overrides every variable it uses"
done
shopt -u nullglob
if [[ "$WEB_MODE" == "dev" ]]; then
  ./node_modules/.bin/next dev -p "$WEB_PORT" >"$TMP/web.log" 2>&1 &
else
  ./node_modules/.bin/next build >"$TMP/web-build.log" 2>&1 || { tail -n 40 "$TMP/web-build.log" >&2; exit 1; }
  ./node_modules/.bin/next start -p "$WEB_PORT" >"$TMP/web.log" 2>&1 &
fi
PIDS+=($!)
wait_for "http://localhost:$WEB_PORT/" "web ($WEB_MODE)" 120 || { tail -n 40 "$TMP/web.log" >&2; exit 1; }

mkdir -p "$(dirname "$STACK_INFO")"
jq -n --arg rpc "$RPC" --arg api "$API" --arg web "http://localhost:$WEB_PORT" --arg token "$TOKEN" --arg factory "$FACTORY" \
  --arg deployerPk "$DEPLOYER_PK" --arg serveLog "$TMP/serve.log" \
  '{rpc: $rpc, api: $api, web: $web, token: $token, factory: $factory, deployerPk: $deployerPk, serveLog: $serveLog}' >"$STACK_INFO"

cat >&2 <<EOF
[stack] web  http://localhost:$WEB_PORT  ($WEB_MODE)
[stack] api  $API
[stack] rpc  $RPC  (chain 44005)
[stack] test wallet owner $OWNER_ADDR holds 1000 mock tUSD8
EOF
echo "ERRAND_STACK_READY http://localhost:$WEB_PORT"
wait
