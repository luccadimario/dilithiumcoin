# v4.5.0 hard fork: activates at block 205,000

Code: `consensus_v5.go` (rules), `consensus_v5_test.go`, `TestV5ReplayRecent` in
`chainaudit_test.go` (replays recent mainnet blocks under v5: 0 mismatches over
2,977 blocks where no decay applies).

Activation: block height H = 205,000 (ForkV5Height), expected around
December 12, 2026. Every rule below applies only to
blocks with Index >= H. Blocks below H are validated exactly as today, so the
existing chain replays unchanged.

## 1. Rewards paid to the dlt1 address form

Today: a coinbase To of "dlt1" + raw + checksum is credited to that literal
string; spends always come from the raw address, so the coins are stuck
(274,400 DLT across 7 addresses, all checksums valid).

Rule: when computing balances to validate a block at height >= H (and for the
balance shown by the API once the chain has reached H), a credit to a
well-formed dlt1 address with a valid checksum counts for its raw address.
Malformed or bad-checksum dlt1 strings stay where they are.

Also from H: a block whose coinbase pays a dlt1 address is invalid (prevents
new cases; 4.4.3 miners already never do this).

Where: block validation balance map, balance cache, address info/history,
mempool available balance, chain audit.

## 2. Stalled chain: difficulty decays with time since the last block

Today: difficulty only changes when a block is found, so when hashrate leaves
the remaining miners can wait hours or days (32 h gap before 192612, 22 h on
Dec 7-8, 41 days earlier).

Rule for a block at height >= H with parent P:

    gap       = block.Timestamp - P.Timestamp
    decay     = 0                                  if gap <= 10 min
              = 1 + floor((gap - 10 min) / 5 min)  otherwise
    required  = max(MinDifficultyBits, base - decay)

block.DifficultyBits must equal `required` exactly, and the hash must meet it.
Each bit halves the work. Example: base 37 bits with only a Pi mining
(about 30 bits' worth of hashrate): after a 40-minute gap the requirement is
30 bits and the Pi finds a block in about two minutes, instead of ~4 hours.

`base` is the existing LWMA (v2) result for height h, computed from the chain
alone, with one change: the "current bits" it starts from is the parent's
base (parent bits + parent decay, recomputable from the parent's and
grandparent's timestamps), so a decayed block does not drag every later block
down with it. The LWMA still lowers base by 1 bit per slow block, so lasting
hashrate loss is absorbed after the stall.

This also removes the known split-brain: from H the live node and a node
replaying from disk use the same chain-only computation.

## 3. Timestamps (so the decay can't be gamed)

From H: block.Timestamp <= node clock + 5 min (was 2 h). With decay starting
at a 10 min gap and 5 min per bit, a miner faking its clock can gain at most
one bit, and only when no block has been found for over 5 minutes.
Block.Timestamp >= parent timestamp stays.

## 4. Miners and templates

The mining template carries the node's current time and the bits required
for a block with that timestamp; miners must mine with that timestamp.
Miners re-fetch work at least every 60 s so the decay reaches them during a
stall. Old (4.4.x) miners stay valid (their template bits match their
template timestamp), they just don't benefit from decay until they refresh.

## 5. Rollout

1. Release 4.5.0 with H = 205,000 (released December 9, 2026, at height
   ~200,900: about 4,100 blocks of notice).
2. Upgrade seed1, deepspace9, the Pi; announce in Discord with the height.
3. Nodes still on 4.4.x after H reject the first block that uses a new rule
   and stall; they rejoin after upgrading.

## Tests

- full-chain replay below H unchanged (chain audit passes)
- dlt1 credit spendable at H, not at H-1; bad checksum stays stuck
- stall: gap of 9, 10, 11, 15, 60 min -> decay 0,0,1,2,11 bits; MinDifficulty floor
- base after a decayed block equals base before it (+/- LWMA step)
- timestamp 6 min in the future rejected at H, accepted below H
- live node and replay agree on every height in a simulated chain
- multi-node local testnet crossing H

## 6. Enforce the DAA on reorgs (found while implementing)

Today attemptReorg only checks that each peer block's hash meets the bits the
block itself claims; it never checks those bits against the DAA, and batch
sync routes any difficulty mismatch into attemptReorg. So a heavier competing
chain may use any difficulty schedule. From H, every block in a reorg (and in
batch sync) must carry exactly the required bits computed from the candidate
chain (chain-only base + decay), like blocks relayed one at a time.

## Also in this release (not consensus)

- getSubnet no longer panics on short IPv6 addresses (a remote crash).
- /status returns height, tip hash, work_timestamp and difficulty from one
  consistent snapshot.
- GUI miner: includes fees in the coinbase and keeps fee/data fields of pending
  transactions (its blocks were rejected whenever the mempool was not empty).
- Testnet: DILITHIUM_TESTNET_V5_HEIGHT rehearses the fork.
