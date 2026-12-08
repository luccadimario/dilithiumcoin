package main

import (
	"fmt"
	"strings"
	"time"
)

// v5 hard fork (4.5.0). Every rule in this file applies only to blocks with
// Index >= ForkV5Height; earlier blocks are validated exactly as before, so the
// existing chain replays unchanged.
//
//  1. Rewards paid to the dlt1 form of an address count for the raw address
//     (they were credited to the literal "dlt1..." string and unspendable),
//     and a new coinbase may not pay a dlt1 address.
//  2. Stall decay: the required difficulty drops one bit for every 5 minutes
//     a block's timestamp is past a 10-minute gap since its parent, so a
//     chain left by most of its hashrate keeps moving.
//  3. The difficulty is computed from the chain alone (no in-memory state),
//     so a live node and one replaying from disk always agree, and it is
//     enforced on every path a block can arrive by, reorgs included.
//  4. Block timestamps may be at most 5 minutes ahead of the node's clock
//     (was 2 hours), so the decay can't be bought by faking the clock.

// ForkV5Height is the activation height. A var so tests can lower it.
var ForkV5Height int64 = 1 << 62 // set to the real height for the release

const (
	StallDecayStart      = 10 * 60 // seconds of gap before the difficulty starts to drop
	StallDecayStep       = 5 * 60  // seconds per further bit
	V5MaxFutureDrift     = 5 * 60  // max seconds a v5 block's timestamp may lead the clock
	LegacyMaxFutureDrift = 2 * 60 * 60
)

func isV5(height int64) bool { return height >= ForkV5Height }

// stallDecay returns how many bits the requirement drops for a block found
// gap seconds after its parent.
func stallDecay(gap int64) int {
	if gap <= StallDecayStart {
		return 0
	}
	return 1 + int((gap-StallDecayStart)/StallDecayStep)
}

// maxFutureDrift returns how far ahead of the local clock a block at height
// may be timestamped.
func maxFutureDrift(height int64) int64 {
	if isV5(height) {
		return V5MaxFutureDrift
	}
	return LegacyMaxFutureDrift
}

// creditKey returns the account a credit to addr is counted under when
// validating or reading balances for a block at height. From v5, a valid
// dlt1 address counts for the raw address it spells.
func creditKey(addr string, height int64) string {
	if isV5(height) && len(addr) == 48 && strings.HasPrefix(addr, "dlt1") {
		if raw, err := NormalizeAddress(addr); err == nil {
			return raw
		}
	}
	return addr
}

// v5BaseBits returns the undecayed difficulty for the block that would follow
// chain (height len(chain) >= ForkV5Height). cache maps a block's hash to the
// base of the block after it; it may be shared across calls because a hash
// fixes everything before it.
func v5BaseBits(chain []*Block, cache map[string]int) int {
	h := int64(len(chain))
	j := h
	for j > ForkV5Height {
		if _, ok := cache[chain[j-1].Hash]; ok {
			break
		}
		j--
	}
	for ; j <= h; j++ {
		key := chain[j-1].Hash
		if _, ok := cache[key]; !ok {
			cache[key] = v5LWMA(chain[:j], cache)
		}
	}
	return cache[chain[h-1].Hash]
}

// v5BlockBase is the base (undecayed) difficulty of block k of chain.
func v5BlockBase(chain []*Block, k int64, cache map[string]int) int {
	if k < ForkV5Height {
		return chain[k].getEffectiveDifficultyBits()
	}
	if b, ok := cache[chain[k-1].Hash]; ok {
		return b
	}
	return v5BaseBits(chain[:k], cache)
}

// v5LWMA is the v2 LWMA computed from the chain alone. Solve times are
// normalized by each block's base difficulty, so a block that was easy only
// because of stall decay counts as the slow block it was.
func v5LWMA(chain []*Block, cache map[string]int) int {
	h := int64(len(chain))
	currentBits := v5BlockBase(chain, h-1, cache)
	maxSolveTime := int64(TargetBlockTime) * 10

	var weightedSum, totalWeight float64
	for i := int64(0); i < DAAWindow; i++ {
		idx := h - DAAWindow + i
		if idx <= 0 || idx < DAAForkHeight {
			continue
		}
		solve := chain[idx].Timestamp - chain[idx-1].Timestamp
		if solve <= 0 {
			solve = 1
		}
		if solve > maxSolveTime {
			solve = maxSolveTime
		}
		adjusted := float64(solve)
		delta := currentBits - v5BlockBase(chain, idx, cache)
		if delta > 0 {
			adjusted *= float64(int64(1) << delta)
		} else if delta < 0 {
			adjusted /= float64(int64(1) << (-delta))
		}
		if adjusted > float64(maxSolveTime) {
			adjusted = float64(maxSolveTime)
		}
		if adjusted < 1 {
			adjusted = 1
		}
		w := float64(i + 1)
		weightedSum += adjusted * w
		totalWeight += w
	}
	if totalWeight == 0 {
		return currentBits
	}
	avg := weightedSum / totalWeight
	bits := currentBits
	if avg < float64(TargetBlockTime)*0.7 {
		bits++
	} else if avg > float64(TargetBlockTime)*1.3 {
		bits--
	}
	return clampBits(bits)
}

// v5RequiredBits is the exact difficulty a block following chain with
// timestamp ts must carry.
func v5RequiredBits(chain []*Block, ts int64, cache map[string]int) int {
	base := v5BaseBits(chain, cache)
	gap := ts - chain[len(chain)-1].Timestamp
	return clampBits(base - stallDecay(gap))
}

func clampBits(bits int) int {
	if bits < MinDifficultyBits {
		return MinDifficultyBits
	}
	if bits > MaxDifficultyBits {
		return MaxDifficultyBits
	}
	return bits
}

// v5Cache returns the node's base-difficulty cache (must hold bc.mutex).
func (bc *Blockchain) v5Cache() map[string]int {
	if bc.v5BaseCache == nil {
		bc.v5BaseCache = make(map[string]int)
	}
	return bc.v5BaseCache
}

// RequiredBitsLocked returns the difficulty the next block must carry if it
// is timestamped ts. Before the fork this is the usual next-block difficulty
// (independent of ts). Caller must hold bc.mutex (write lock: caches).
func (bc *Blockchain) RequiredBitsLocked(ts int64) int {
	if !isV5(int64(len(bc.Blocks))) {
		return bc.GetCurrentDifficultyBitsLocked()
	}
	return v5RequiredBits(bc.Blocks, ts, bc.v5Cache())
}

// WorkTimestampLocked is the timestamp a miner starting now should use: the
// clock, but never before the tip (blocks may not go back in time).
func (bc *Blockchain) WorkTimestampLocked() int64 {
	ts := time.Now().Unix()
	if tip := bc.Blocks[len(bc.Blocks)-1].Timestamp; ts < tip {
		ts = tip
	}
	return ts
}

// CheckV5Block applies the fork's header rules to block as the next block of
// chain (no-op below the fork): exact required difficulty, timestamp window,
// and no coinbase to a dlt1 address.
func CheckV5Block(chain []*Block, block *Block, cache map[string]int, now int64) error {
	if !isV5(block.Index) {
		return nil
	}
	parent := chain[len(chain)-1]
	if block.Timestamp < parent.Timestamp {
		return fmt.Errorf("block %d timestamp before its parent", block.Index)
	}
	if block.Timestamp > now+V5MaxFutureDrift {
		return fmt.Errorf("block %d timestamp more than %d s in the future", block.Index, V5MaxFutureDrift)
	}
	want := v5RequiredBits(chain, block.Timestamp, cache)
	if block.DifficultyBits != want {
		return fmt.Errorf("block %d difficulty %d bits, required %d", block.Index, block.DifficultyBits, want)
	}
	if !meetsDifficultyBits(block.Hash, want) {
		return fmt.Errorf("block %d does not meet %d bits", block.Index, want)
	}
	if addr, bad := coinbaseToChecksummed(block); bad {
		return fmt.Errorf("block %d coinbase pays the dlt1 form %s", block.Index, addr)
	}
	return nil
}

// MiningWork returns, consistently, the height, the tip hash a miner builds on, the
// timestamp to put in the block, and the difficulty such a block needs.
func (bc *Blockchain) MiningWork() (height int, lastHash string, ts int64, bits int) {
	bc.mutex.Lock()
	defer bc.mutex.Unlock()
	ts = bc.WorkTimestampLocked()
	return len(bc.Blocks), bc.Blocks[len(bc.Blocks)-1].Hash, ts, bc.RequiredBitsLocked(ts)
}
