#!/usr/bin/env bash
# Validates ETH RPC health for the Dilithium Exchange.
# Runs as a cron job; logs to /var/log/dilithium-eth-check.log
# and sends a desktop/email alert on failure.

set -euo pipefail

ETH_RPC="${ETH_RPC_URL:-https://eth.llamarpc.com}"
LOG="/var/log/dilithium-eth-check.log"
ALERT_EMAIL="${ALERT_EMAIL:-}"        # set to email address to receive alerts
MAX_BLOCK_LAG=60                      # alert if chain is more than 60 blocks behind
TIMEOUT=10

timestamp() { date '+%Y-%m-%d %H:%M:%S'; }
log()  { echo "[$(timestamp)] $*" | tee -a "$LOG"; }
fail() { log "FAIL: $*"; send_alert "$*"; exit 1; }

send_alert() {
  local msg="$1"
  # Log clearly so monitoring tools (e.g. systemd, Grafana) can pick it up
  echo "[$(timestamp)] ALERT: $msg" >> "$LOG"
  # Optional email alert
  if [[ -n "$ALERT_EMAIL" ]]; then
    echo "Subject: [Dilithium] ETH RPC Alert
$msg" | sendmail "$ALERT_EMAIL" 2>/dev/null || true
  fi
}

# ── 1. Basic connectivity ──────────────────────────────────────────────────
log "Checking ETH RPC: $ETH_RPC"

RESPONSE=$(curl -sf --max-time "$TIMEOUT" \
  -X POST "$ETH_RPC" \
  -H 'Content-Type: application/json' \
  -d '{"jsonrpc":"2.0","method":"eth_blockNumber","params":[],"id":1}' 2>&1) \
  || fail "ETH RPC unreachable ($ETH_RPC)"

# ── 2. Parse block number ──────────────────────────────────────────────────
HEX_BLOCK=$(echo "$RESPONSE" | grep -o '"result":"0x[0-9a-fA-F]*"' | grep -o '0x[0-9a-fA-F]*')
[[ -z "$HEX_BLOCK" ]] && fail "No block number in response: $RESPONSE"

BLOCK_NUM=$(printf '%d' "$HEX_BLOCK")
log "Latest block: #$BLOCK_NUM (0x$(printf '%x' "$BLOCK_NUM"))"

# ── 3. Sanity check — block number must be > 0 ────────────────────────────
[[ "$BLOCK_NUM" -lt 1 ]] && fail "Block number suspiciously low: $BLOCK_NUM"

# ── 4. Compare against a second public RPC to detect lag ──────────────────
BACKUP_RPC="https://cloudflare-eth.com"
BACKUP_RESPONSE=$(curl -sf --max-time "$TIMEOUT" \
  -X POST "$BACKUP_RPC" \
  -H 'Content-Type: application/json' \
  -d '{"jsonrpc":"2.0","method":"eth_blockNumber","params":[],"id":1}' 2>/dev/null) || true

if [[ -n "$BACKUP_RESPONSE" ]]; then
  BACKUP_HEX=$(echo "$BACKUP_RESPONSE" | grep -o '"result":"0x[0-9a-fA-F]*"' | grep -o '0x[0-9a-fA-F]*')
  BACKUP_BLOCK=$(printf '%d' "$BACKUP_HEX" 2>/dev/null || echo 0)
  LAG=$(( BACKUP_BLOCK - BLOCK_NUM ))
  if [[ "$LAG" -gt "$MAX_BLOCK_LAG" ]]; then
    fail "ETH RPC is $LAG blocks behind backup ($BLOCK_NUM vs $BACKUP_BLOCK)"
  fi
  log "Block lag vs backup: $LAG blocks (ok)"
fi

# ── 5. Fetch latest block to confirm RPC returns valid data ───────────────
BLOCK_RESPONSE=$(curl -sf --max-time "$TIMEOUT" \
  -X POST "$ETH_RPC" \
  -H 'Content-Type: application/json' \
  -d "{\"jsonrpc\":\"2.0\",\"method\":\"eth_getBlockByNumber\",\"params\":[\"$HEX_BLOCK\",false],\"id\":1}" 2>&1) \
  || fail "Could not fetch block $HEX_BLOCK"

echo "$BLOCK_RESPONSE" | grep -q '"hash":"0x' || fail "Block response missing hash field"

log "ETH RPC OK — block #$BLOCK_NUM validated"
exit 0
