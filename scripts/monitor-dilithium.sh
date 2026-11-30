#!/usr/bin/env bash
# Dilithium Network Monitor
# Watches node health, chain height, peer count, and seed node availability.
# Runs as a persistent loop via systemd (or cron every minute).
#
# Usage:  ./monitor-dilithium.sh [--once]
#   --once   run a single check and exit (good for cron)
#   (no arg) loop forever, checking every 60 seconds

API_NODE="${DLT_API:-https://api.dilithiumcoin.com}"
LOG="${DLT_LOG:-$HOME/.logs/dilithium-monitor.log}"
STATE_DIR="${DLT_STATE:-$HOME/.dilithium-monitor}"
MIN_PEERS=2
MAX_STALL_MINUTES=15   # alert if height hasn't changed in this many minutes
CHECK_INTERVAL=60       # seconds between checks in loop mode

SEED_NODES=(
  "seed.dilithiumcoin.com:1701"
  "seed1.dilithiumcoin.com:1701"
  "seed2.dilithiumcoin.com:1701"
  "seed3.dilithiumcoin.com:1701"
  "seed4.dilithiumcoin.com:1701"
  "seed5.dilithiumcoin.com:1701"
  "seed6.dilithiumcoin.com:1701"
  "seed7.dilithiumcoin.com:1701"
  "seed8.dilithiumcoin.com:1701"
  "seed9.dilithiumcoin.com:1701"
)

mkdir -p "$STATE_DIR" "$(dirname "$LOG")"

ts()   { date '+%Y-%m-%d %H:%M:%S'; }
log()  { echo "[$(ts)] $*" | tee -a "$LOG"; }
warn() { echo "[$(ts)] WARN  $*" | tee -a "$LOG"; }
ok()   { echo "[$(ts)] OK    $*" | tee -a "$LOG"; }
fail() { echo "[$(ts)] FAIL  $*" | tee -a "$LOG"; }

run_check() {
  log "──────────────────────────────────────"

  # ── 1. API node health ───────────────────────────────────────────────────
  STATUS=$(curl -sf --max-time 8 "$API_NODE/status" 2>/dev/null)
  if [[ -z "$STATUS" ]]; then
    fail "API node unreachable: $API_NODE"
  else
    HEIGHT=$(echo "$STATUS" | python3 -c "import sys,json; d=json.load(sys.stdin); print(d['data']['blockchain_height'])" 2>/dev/null)
    PEERS=$(echo "$STATUS"  | python3 -c "import sys,json; d=json.load(sys.stdin); print(d['data']['peers']['total'])" 2>/dev/null)
    DIFF=$(echo "$STATUS"   | python3 -c "import sys,json; d=json.load(sys.stdin); print(d['data']['difficulty'])" 2>/dev/null)
    VERS=$(echo "$STATUS"   | python3 -c "import sys,json; d=json.load(sys.stdin); print(d['data']['version'])" 2>/dev/null)
    MEMPOOL=$(echo "$STATUS" | python3 -c "import sys,json; d=json.load(sys.stdin); print(d['data']['pending_transactions'])" 2>/dev/null)

    ok "Node v$VERS | height=$HEIGHT | peers=$PEERS | difficulty=$DIFF | mempool=$MEMPOOL"

    # ── 2. Peer count check ────────────────────────────────────────────────
    if [[ -n "$PEERS" && "$PEERS" -lt "$MIN_PEERS" ]]; then
      warn "Low peer count: $PEERS (minimum $MIN_PEERS)"
    fi

    # ── 3. Chain stall detection ───────────────────────────────────────────
    PREV_HEIGHT_FILE="$STATE_DIR/last_height"
    PREV_TIME_FILE="$STATE_DIR/last_height_time"
    NOW=$(date +%s)

    if [[ -f "$PREV_HEIGHT_FILE" ]]; then
      PREV_HEIGHT=$(cat "$PREV_HEIGHT_FILE")
      PREV_TIME=$(cat "$PREV_TIME_FILE")
      ELAPSED_MIN=$(( (NOW - PREV_TIME) / 60 ))

      if [[ "$HEIGHT" -gt "$PREV_HEIGHT" ]]; then
        BLOCKS_ADDED=$(( HEIGHT - PREV_HEIGHT ))
        ok "Chain growing: +$BLOCKS_ADDED blocks in ~${ELAPSED_MIN}m"
        echo "$HEIGHT" > "$PREV_HEIGHT_FILE"
        echo "$NOW"    > "$PREV_TIME_FILE"
      else
        if [[ "$ELAPSED_MIN" -ge "$MAX_STALL_MINUTES" ]]; then
          fail "Chain STALLED at height $HEIGHT for ${ELAPSED_MIN} minutes!"
        else
          log "Height unchanged at $HEIGHT (${ELAPSED_MIN}m — stall alert at ${MAX_STALL_MINUTES}m)"
        fi
      fi
    else
      echo "$HEIGHT" > "$PREV_HEIGHT_FILE"
      echo "$NOW"    > "$PREV_TIME_FILE"
      log "Baseline height set: $HEIGHT"
    fi
  fi

  # ── 4. Seed node connectivity ────────────────────────────────────────────
  SEEDS_UP=0
  SEEDS_DOWN=0
  DOWN_LIST=""
  for node in "${SEED_NODES[@]}"; do
    host="${node%:*}"
    port="${node#*:}"
    if nc -z -w 3 "$host" "$port" 2>/dev/null; then
      (( SEEDS_UP++ ))
    else
      (( SEEDS_DOWN++ ))
      DOWN_LIST="$DOWN_LIST $host"
    fi
  done

  TOTAL_SEEDS=${#SEED_NODES[@]}
  if [[ "$SEEDS_DOWN" -eq 0 ]]; then
    ok "All $TOTAL_SEEDS seed nodes reachable"
  elif [[ "$SEEDS_UP" -eq 0 ]]; then
    fail "ALL seed nodes unreachable!"
  else
    warn "$SEEDS_DOWN/$TOTAL_SEEDS seed nodes down:$DOWN_LIST"
  fi
}

# ── Main ─────────────────────────────────────────────────────────────────────
if [[ "${1:-}" == "--once" ]]; then
  run_check
else
  log "Dilithium monitor started (PID $$, interval ${CHECK_INTERVAL}s)"
  while true; do
    run_check
    sleep "$CHECK_INTERVAL"
  done
fi
