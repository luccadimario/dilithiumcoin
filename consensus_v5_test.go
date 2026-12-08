package main

import (
	"fmt"
	"testing"
)

// These tests change ForkV5Height, so they must not run in parallel.

func withFork(t *testing.T, h int64) {
	t.Helper()
	orig := ForkV5Height
	ForkV5Height = h
	t.Cleanup(func() { ForkV5Height = orig })
}

// steadyChain builds n blocks, one every `spacing` seconds, all at `bits`.
// Hashes are unique labels; these helpers test difficulty math, not PoW.
func steadyChain(n int, spacing int64, bits int) []*Block {
	chain := make([]*Block, n)
	for i := range chain {
		chain[i] = &Block{
			Index:          int64(i),
			Timestamp:      1_800_000_000 + int64(i)*spacing,
			Hash:           fmt.Sprintf("h%d", i),
			DifficultyBits: bits,
		}
	}
	return chain
}

func TestStallDecay(t *testing.T) {
	for _, c := range []struct {
		gap  int64
		want int
	}{{0, 0}, {60, 0}, {9 * 60, 0}, {10 * 60, 0}, {10*60 + 1, 1}, {14*60 + 59, 1}, {15 * 60, 2}, {40 * 60, 7}, {60 * 60, 11}} {
		if got := stallDecay(c.gap); got != c.want {
			t.Errorf("stallDecay(%d) = %d, want %d", c.gap, got, c.want)
		}
	}
}

func TestMaxFutureDrift(t *testing.T) {
	withFork(t, 1000)
	if maxFutureDrift(999) != LegacyMaxFutureDrift || maxFutureDrift(1000) != V5MaxFutureDrift {
		t.Fatal("future drift not switched at the fork height")
	}
}

func TestCreditKey(t *testing.T) {
	withFork(t, 1000)
	raw := "609af1fa9f23f3f691eb0a2445549868c63dc32e"
	cs := AddressToChecksummed(raw)
	bad := cs[:47] + "0"
	if creditKey(cs, 999) != cs {
		t.Error("dlt1 credit merged before the fork")
	}
	if creditKey(cs, 1000) != raw {
		t.Error("dlt1 credit not merged at the fork")
	}
	if creditKey(bad, 1000) != bad {
		t.Error("bad-checksum dlt1 credit merged")
	}
	if creditKey(raw, 1000) != raw || creditKey("SYSTEM", 1000) != "SYSTEM" {
		t.Error("raw/SYSTEM keys changed")
	}
}

// The DAA ignores blocks below DAAForkHeight (600), so test chains are longer.

func TestV5BaseSteady(t *testing.T) {
	withFork(t, 650)
	chain := steadyChain(700, 60, 30) // on target: no change
	cache := map[string]int{}
	if got := v5BaseBits(chain, cache); got != 30 {
		t.Fatalf("steady base = %d, want 30", got)
	}
	withFork(t, 700)
	fast := steadyChain(700, 20, 30) // too fast: +1 at activation
	if got := v5BaseBits(fast, map[string]int{}); got != 31 {
		t.Fatalf("fast base = %d, want 31", got)
	}
}

func TestV5StallDecayAndRecovery(t *testing.T) {
	withFork(t, 650)
	chain := steadyChain(700, 60, 37)
	cache := map[string]int{}
	tip := chain[len(chain)-1]

	if got := v5RequiredBits(chain, tip.Timestamp+60, cache); got != 37 {
		t.Fatalf("no stall: required %d, want 37", got)
	}
	if got := v5RequiredBits(chain, tip.Timestamp+40*60, cache); got != 30 {
		t.Fatalf("40 min stall: required %d, want 30", got)
	}
	// Floor at the minimum difficulty.
	if got := v5RequiredBits(chain, tip.Timestamp+100*3600, cache); got != MinDifficultyBits {
		t.Fatalf("huge stall: required %d, want %d", got, MinDifficultyBits)
	}

	// A block mined at the decayed 30 bits after the 40 min gap must not drag
	// the next base down to 30: the LWMA sees one slow block at base 37 and
	// lowers the base by one bit.
	decayed := &Block{Index: 700, Timestamp: tip.Timestamp + 40*60, Hash: "decayed", DifficultyBits: 30}
	chain = append(chain, decayed)
	if got := v5BaseBits(chain, cache); got != 36 {
		t.Fatalf("base after decayed block = %d, want 36", got)
	}
	// And a fresh cache gives the same answer as the incremental one.
	if got := v5BaseBits(chain, map[string]int{}); got != 36 {
		t.Fatalf("base from empty cache = %d, want 36", got)
	}
}

func TestV5MatchesLegacyAtActivation(t *testing.T) {
	// At the fork height (no decay), v5 must give exactly what the reload
	// path computes for the same chain.
	withFork(t, 700)
	chain := steadyChain(700, 50, 33)
	for i := 680; i < 700; i++ { // some variety inside the window
		chain[i].Timestamp = chain[i-1].Timestamp + int64(20+(i*37)%150)
	}
	bc := &Blockchain{Blocks: chain}
	bc.recalcLWMADifficulty(len(chain))
	want := bc.DifficultyBits
	if got := v5BaseBits(chain, map[string]int{}); got != want {
		t.Fatalf("v5 base at activation = %d, legacy reload = %d", got, want)
	}
}

func TestCheckV5Block(t *testing.T) {
	withFork(t, 100)
	chain := steadyChain(150, 60, MinDifficultyBits)
	tip := chain[len(chain)-1]
	now := tip.Timestamp + 60

	mk := func(ts int64, bits int, to string) *Block {
		b := &Block{
			Index:          150,
			Timestamp:      ts,
			PreviousHash:   tip.Hash,
			DifficultyBits: bits,
			Difficulty:     difficultyBitsToHexDigits(bits),
			Transactions:   []*Transaction{{From: "SYSTEM", To: to, Amount: 50}},
		}
		b.MerkleRoot = ComputeMerkleRoot(b.Transactions)
		for b.Nonce = 0; ; b.Nonce++ { // 16 bits: quick
			b.Hash = b.CalculateHash()
			if meetsDifficultyBits(b.Hash, bits) {
				return b
			}
		}
	}
	raw := "609af1fa9f23f3f691eb0a2445549868c63dc32e"

	if err := CheckV5Block(chain, mk(now, MinDifficultyBits, raw), map[string]int{}, now); err != nil {
		t.Fatalf("valid block rejected: %v", err)
	}
	if err := CheckV5Block(chain, mk(now, MinDifficultyBits+1, raw), map[string]int{}, now); err == nil {
		t.Error("wrong difficulty accepted")
	}
	if err := CheckV5Block(chain, mk(tip.Timestamp-1, MinDifficultyBits, raw), map[string]int{}, now); err == nil {
		t.Error("timestamp before parent accepted")
	}
	if err := CheckV5Block(chain, mk(now+V5MaxFutureDrift+1, MinDifficultyBits, raw), map[string]int{}, now); err == nil {
		t.Error("timestamp too far in the future accepted")
	}
	if err := CheckV5Block(chain, mk(now, MinDifficultyBits, AddressToChecksummed(raw)), map[string]int{}, now); err == nil {
		t.Error("dlt1 coinbase accepted")
	}
	// Below the fork the checks don't apply.
	withFork(t, 1000)
	if err := CheckV5Block(chain, mk(now, MinDifficultyBits+1, raw), map[string]int{}, now); err != nil {
		t.Errorf("pre-fork block checked by v5 rules: %v", err)
	}
}

func TestDlt1RewardSpendableFromFork(t *testing.T) {
	miner, _ := NewWallet()
	dest, _ := NewWallet()
	cs := AddressToChecksummed(miner.Address)

	// Chain: genesis, then a block whose coinbase paid the dlt1 form.
	prev := []*Block{
		{Index: 0, Hash: "g"},
		{Index: 1, Hash: "b1", Transactions: []*Transaction{{From: "SYSTEM", To: cs, Amount: 50 * DLTUnit}}},
	}
	spend := NewTransaction(miner.Address, dest.Address, 10*DLTUnit, MinTransactionFee)
	if err := spend.Sign(miner); err != nil {
		t.Fatal(err)
	}
	block := func(index int64) *Block {
		tx := *spend // validation normalizes addresses in place
		return &Block{Index: index, Transactions: []*Transaction{
			{From: "SYSTEM", To: dest.Address, Amount: GetBlockReward(index) + tx.Fee},
			&tx,
		}}
	}
	bc := &Blockchain{}

	withFork(t, 3)
	if err := bc.ValidateBlockTransactions(block(2), prev); err == nil {
		t.Fatal("spend of dlt1-credited coins accepted before the fork")
	}
	withFork(t, 2)
	if err := bc.ValidateBlockTransactions(block(2), prev); err != nil {
		t.Fatalf("spend of dlt1-credited coins rejected at the fork: %v", err)
	}
}
