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
				kind := "difficulty differs from DAA"
				if idx < DAAForkHeight {
					kind = "pre-fork (legacy) difficulty differs from replay"
				}
				flag(kind, idx)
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
	var hs []kv
	for a, v := range balances {
		hs = append(hs, kv{a, v})
	}
	sort.Slice(hs, func(i, j int) bool { return hs[i].v > hs[j].v })
	for i := 0; i < 8 && i < len(hs); i++ {
		t.Logf("  holder %d: %s… %s DLT (%.1f%%)", i+1, hs[i].a[:12], FormatDLT(hs[i].v), float64(hs[i].v)*100/float64(supply))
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
