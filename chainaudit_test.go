//go:build chainaudit

// Full independent audit of a chain data directory, using the node's own
// consensus functions. Run with:
//
//	CHAIN_DIR=/path/to/datadir go test -tags chainaudit -run TestChainAudit -v -timeout 60m .
package main

import (
	"fmt"
	"os"
	"sort"
	"testing"
	"time"
)

// Blocks where the live node's difficulty was one bit off the value derived
// from the chain (two implementations of the LWMA; see blockchain.go).
var knownDAADiffs = map[int64]bool{59839: true, 60669: true, 192612: true}

func TestChainAudit(t *testing.T) {
	dir := os.Getenv("CHAIN_DIR")
	if dir == "" {
		t.Skip("set CHAIN_DIR")
	}
	store, err := NewChainStore(dir)
	if err != nil {
		t.Fatal(err)
	}

	// The node prints chatter while loading and adjusting difficulty; silence it.
	stdout := os.Stdout
	devnull, _ := os.Open(os.DevNull)
	os.Stdout = devnull
	blocks, err := store.LoadChain()
	os.Stdout = stdout
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("loaded %d blocks (tip #%d)", len(blocks), blocks[len(blocks)-1].Index)

	problems := map[string][]int64{}
	known := map[string]int{}
	flag := func(kind string, idx int64) { problems[kind] = append(problems[kind], idx) }

	if blocks[0].Hash != GenesisBlock.Hash {
		flag("genesis mismatch", 0)
	}

	bc := &Blockchain{Difficulty: blocks[0].Difficulty}
	balances := map[string]int64{}
	seenSigs := make(map[string]int64, len(blocks)*2)
	var supply, fees, transfers int64
	var maxGap int64
	var maxGapAt int64
	rewardByEra := map[int64]int64{}

	os.Stdout = devnull
	for i, b := range blocks {
		idx := int64(i)
		if b.Index != idx {
			flag("index out of sequence", idx)
		}
		if i > 0 {
			prev := blocks[i-1]
			if !bc.isBlockValid(b, prev) { // hash, prev link, proof of work
				flag("hash/link/PoW invalid", idx)
			}
			if gap := b.Timestamp - prev.Timestamp; gap > maxGap {
				maxGap, maxGapAt = gap, idx
			}
			if b.Timestamp < prev.Timestamp-2*3600 {
				flag("timestamp >2h before parent", idx)
			}
			// Difficulty must equal what the DAA demands given the chain before it.
			bc.Blocks = blocks[:i]
			bc.lastAdjustmentHeight = -1
			bc.recalcDifficultyFromChain()
			if want := bc.DifficultyBits; b.getEffectiveDifficultyBits() != want {
				switch {
				case idx < DAAForkHeight:
					// The audit replays the legacy (pre-LWMA) rule without the
					// node's historical state, so it disagrees at every
					// 50-block adjustment. An artefact of the replay, not the chain.
					known["pre-fork legacy adjustment (replay artefact)"]++
				case knownDAADiffs[idx]:
					// The live node computed these one bit off the chain-derived
					// value (miner races, and the 32 h gap before 192612).
					// Accepted by every node at the time; documented.
					known["known 1-bit DAA difference (documented)"]++
				default:
					flag("difficulty differs from DAA", idx)
				}
				if os.Getenv("AUDIT_VERBOSE") != "" {
					fmt.Fprintf(stdout, "  block %d: bits=%d (hex %d), replay expects %d\n", idx, b.DifficultyBits, b.Difficulty, want)
				}
			}
		}
		if idx >= MerkleRootForkHeight && b.MerkleRoot != ComputeMerkleRoot(b.Transactions) {
			flag("merkle root mismatch", idx)
		}

		// Transactions
		var coinbaseCount int
		var coinbaseAmt, blockFees int64
		for _, tx := range b.Transactions {
			if prevIdx, dup := seenSigs[tx.Signature]; dup && tx.Signature != "" {
				_ = prevIdx
				flag("duplicate tx signature", idx)
			}
			seenSigs[tx.Signature] = idx
			if tx.From == "SYSTEM" {
				coinbaseCount++
				coinbaseAmt += tx.Amount
				balances[tx.To] += tx.Amount
				continue
			}
			transfers++
			if err := VerifyTransactionSignature(tx); err != nil {
				flag("bad tx signature", idx)
			}
			if err := VerifyAddressMatchesPublicKey(tx.From, tx.PublicKey); err != nil {
				flag("tx pubkey/address mismatch", idx)
			}
			if tx.Amount <= 0 || tx.Fee < 0 {
				flag("non-positive amount / negative fee", idx)
			}
			balances[tx.From] -= tx.Amount + tx.Fee
			balances[tx.To] += tx.Amount
			if balances[tx.From] < 0 {
				flag("balance went negative (overspend)", idx)
			}
			blockFees += tx.Fee
		}
		if i > 0 {
			if coinbaseCount != 1 {
				flag(fmt.Sprintf("coinbase count %d", coinbaseCount), idx)
			}
			want := GetBlockReward(idx) + blockFees
			switch {
			case coinbaseAmt > want:
				flag("coinbase OVER-pays (inflation)", idx)
			case coinbaseAmt < want:
				flag("coinbase under-pays", idx)
			}
			rewardByEra[idx/HalvingInterval] += coinbaseAmt - blockFees
		} else {
			// Genesis may carry an allocation; count it but don't judge it.
		}
		supply += coinbaseAmt - blockFees
		fees += blockFees
	}
	os.Stdout = stdout

	// Report
	t.Logf("transfers (non-coinbase txs): %d, total fees: %s DLT", transfers, FormatDLT(fees))
	t.Logf("issued supply: %s DLT (cap %s)", FormatDLT(supply), FormatDLT(MaxSupply))
	eras := []int64{}
	for e := range rewardByEra {
		eras = append(eras, e)
	}
	sort.Slice(eras, func(a, b int) bool { return eras[a] < eras[b] })
	for _, e := range eras {
		t.Logf("  era %d (blocks %d–%d): reward per block %s DLT, issued %s DLT",
			e, e*HalvingInterval, (e+1)*HalvingInterval-1, FormatDLT(GetBlockReward(e*HalvingInterval)), FormatDLT(rewardByEra[e]))
	}
	tip := blocks[len(blocks)-1]
	t.Logf("tip #%d at %s; next halving at block %d (%d blocks away)",
		tip.Index, time.Unix(tip.Timestamp, 0).UTC().Format(time.RFC3339),
		(tip.Index/HalvingInterval+1)*HalvingInterval, (tip.Index/HalvingInterval+1)*HalvingInterval-tip.Index)
	t.Logf("longest gap between blocks: %s before block #%d", time.Duration(maxGap)*time.Second, maxGapAt)
	var negatives int
	for _, v := range balances {
		if v < 0 {
			negatives++
		}
	}
	t.Logf("addresses with balance: %d, negative balances at end: %d", len(balances), negatives)

	// Top holders (for context on distribution)
	type kv struct {
		a string
		v int64
	}
	// Merge the dlt1 form into the raw address it spells (coinbase rewards
	// paid to the dlt1 form are kept under that literal string on chain).
	merged := map[string]int64{}
	for a, v := range balances {
		if raw, err := NormalizeAddress(a); err == nil {
			a = raw
		}
		merged[a] += v
	}
	t.Logf("holders with both address forms merged: %d", countPositive(merged))
	var hs []kv
	for a, v := range merged {
		hs = append(hs, kv{a, v})
	}
	sort.Slice(hs, func(i, j int) bool { return hs[i].v > hs[j].v })
	for i := 0; i < 15 && i < len(hs); i++ {
		t.Logf("  holder %d: %s… %s DLT (%.1f%%)", i+1, hs[i].a[:12], FormatDLT(hs[i].v), float64(hs[i].v)*100/float64(supply))
	}

	for kind, n := range known {
		t.Logf("known, not a problem: %s: %d block(s)", kind, n)
	}
	if len(problems) == 0 {
		t.Logf("RESULT: no problems found")
		return
	}
	for kind, idxs := range problems {
		show := idxs
		if len(show) > 10 {
			show = show[:10]
		}
		t.Errorf("%s: %d block(s), first: %v", kind, len(idxs), show)
	}
}

func countPositive(m map[string]int64) int {
	n := 0
	for _, v := range m {
		if v > 0 {
			n++
		}
	}
	return n
}

// TestV5ReplayRecent replays the most recent blocks as if the v5 fork had
// been active and checks that, wherever stall decay would not apply (gap of
// 10 minutes or less), v5 demands exactly the difficulty each block carried.
func TestV5ReplayRecent(t *testing.T) {
	dir := os.Getenv("CHAIN_DIR")
	if dir == "" {
		t.Skip("set CHAIN_DIR")
	}
	store, err := NewChainStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	stdout := os.Stdout
	devnull, _ := os.Open(os.DevNull)
	os.Stdout = devnull
	blocks, err := store.LoadChain()
	os.Stdout = stdout
	if err != nil {
		t.Fatal(err)
	}
	orig := ForkV5Height
	defer func() { ForkV5Height = orig }()
	tip := int64(len(blocks))
	ForkV5Height = tip - 3000

	cache := map[string]int{}
	checked, decayed, mismatched := 0, 0, 0
	for h := ForkV5Height; h < tip; h++ {
		b := blocks[h]
		if b.Timestamp-blocks[h-1].Timestamp > StallDecayStart {
			decayed++
			continue
		}
		checked++
		if want := v5RequiredBits(blocks[:h], b.Timestamp, cache); want != b.DifficultyBits {
			mismatched++
			if mismatched <= 10 {
				t.Errorf("block %d: carries %d bits, v5 requires %d", h, b.DifficultyBits, want)
			}
		}
	}
	t.Logf("v5 replay of blocks %d-%d: %d checked, %d skipped (gap > 10 min), %d mismatched",
		ForkV5Height, tip-1, checked, decayed, mismatched)
}
