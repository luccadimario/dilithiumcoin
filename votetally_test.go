//go:build votetally

// Counts the December 2026 holder vote on dividing all balances (see the
// proposal in Discord). Anyone can rerun it against their own copy of the
// chain and the published vote files:
//
//	CHAIN_DIR=/path/to/datadir VOTES_DIR=/path/to/votes SNAPSHOT_HEIGHT=N \
//	  go test -tags votetally -run TestVoteTally -v -timeout 30m .
//
// Each vote file is the unchanged output of
//
//	dilithium-cli sign-message --message "DLT redenomination vote: <NO|4x|10x|20x>"
//
// Files are read in name order and a later vote from the same address
// replaces an earlier one, so name files by posting time (e.g. 2026-12-16T10-04_name.txt).
// Weight = the address's balance after block SNAPSHOT_HEIGHT.
package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/cloudflare/circl/sign/dilithium/mode3"
)

var voteRe = regexp.MustCompile(`(?i)^DLT redenomination vote: (NO|4x|10x|20x)$`)

// Reductions from smallest to largest: a tie goes to the earlier one.
var voteOrder = []string{"NO", "4X", "10X", "20X"}

// parseSignedVote verifies sign-message output and returns the message and
// the raw address derived from the public key.
func parseSignedVote(text string) (msg, addr string, err error) {
	var sigHex, pkHex, claimed string
	var haveMsg bool
	sc := bufio.NewScanner(strings.NewReader(text))
	sc.Buffer(make([]byte, 64*1024), 64*1024)
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), "\r")
		switch {
		case strings.HasPrefix(line, "Message:   "):
			msg, haveMsg = strings.TrimPrefix(line, "Message:   "), true
		case strings.HasPrefix(line, "Address:"):
			claimed = strings.TrimSpace(strings.TrimPrefix(line, "Address:"))
		case strings.HasPrefix(line, "Signature:"):
			sigHex = strings.TrimSpace(strings.TrimPrefix(line, "Signature:"))
		case strings.HasPrefix(line, "PublicKey:"):
			pkHex = strings.TrimSpace(strings.TrimPrefix(line, "PublicKey:"))
		}
	}
	if !haveMsg || sigHex == "" || pkHex == "" {
		return "", "", fmt.Errorf("missing Message, Signature or PublicKey line")
	}
	sig, err := hex.DecodeString(sigHex)
	if err != nil || len(sig) != mode3.SignatureSize {
		return "", "", fmt.Errorf("malformed signature")
	}
	pkBytes, err := hex.DecodeString(pkHex)
	if err != nil || len(pkBytes) != mode3.PublicKeySize {
		return "", "", fmt.Errorf("malformed public key")
	}
	var pk mode3.PublicKey
	if err := pk.UnmarshalBinary(pkBytes); err != nil {
		return "", "", fmt.Errorf("malformed public key")
	}
	if !mode3.Verify(&pk, []byte(msg), sig) {
		return "", "", fmt.Errorf("bad signature")
	}
	h := sha256.Sum256(pkBytes)
	addr = hex.EncodeToString(h[:])[:40]
	if claimed != "" {
		raw, err := NormalizeAddress(strings.ToLower(claimed))
		if err != nil || raw != addr {
			return "", "", fmt.Errorf("Address line does not match the public key")
		}
	}
	return msg, addr, nil
}

func TestVoteTally(t *testing.T) {
	dir, votesDir := os.Getenv("CHAIN_DIR"), os.Getenv("VOTES_DIR")
	snap, err := strconv.ParseInt(os.Getenv("SNAPSHOT_HEIGHT"), 10, 64)
	if dir == "" || votesDir == "" || err != nil {
		t.Skip("set CHAIN_DIR, VOTES_DIR and SNAPSHOT_HEIGHT")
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
	if int64(len(blocks)) <= snap {
		t.Fatalf("chain has %d blocks; snapshot %d not reached", len(blocks), snap)
	}
	t.Logf("snapshot: balances after block %d (hash %s)", snap, blocks[snap].Hash)

	bc := &Blockchain{Blocks: blocks[:snap+1]}
	bc.GetBalance("") // builds the balance cache for this height
	var total int64
	for a, b := range bc.balanceCache {
		if a != "SYSTEM" && b > 0 {
			total += b
		}
	}
	t.Logf("all coins at snapshot: %.8f DLT", float64(total)/float64(DLTUnit))

	files, _ := filepath.Glob(filepath.Join(votesDir, "*"))
	sort.Strings(files)
	votes := map[string]string{} // raw address -> choice
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		msg, addr, err := parseSignedVote(string(data))
		if err != nil {
			t.Logf("REJECTED %s: %v", filepath.Base(f), err)
			continue
		}
		m := voteRe.FindStringSubmatch(strings.TrimSpace(msg))
		if m == nil {
			t.Logf("REJECTED %s: message %q is not a valid vote", filepath.Base(f), msg)
			continue
		}
		if prev, ok := votes[addr]; ok {
			t.Logf("%s: %s replaces earlier vote %s from %s", filepath.Base(f), strings.ToUpper(m[1]), prev, addr[:12])
		}
		votes[addr] = strings.ToUpper(m[1])
	}

	weight := map[string]int64{}
	addrs := make([]string, 0, len(votes))
	for a := range votes {
		addrs = append(addrs, a)
	}
	sort.Slice(addrs, func(i, j int) bool { return bc.GetBalance(addrs[i]) > bc.GetBalance(addrs[j]) })
	for _, a := range addrs {
		b := bc.GetBalance(a)
		weight[votes[a]] += b
		t.Logf("  %s  %-3s  %18.8f DLT  %5.2f%% of all coins", a, votes[a], float64(b)/float64(DLTUnit), 100*float64(b)/float64(total))
	}

	var forReduction int64
	t.Log("totals:")
	for _, c := range voteOrder {
		t.Logf("  %-3s %18.8f DLT  %5.2f%%", c, float64(weight[c])/float64(DLTUnit), 100*float64(weight[c])/float64(total))
		if c != "NO" {
			forReduction += weight[c]
		}
	}
	if 2*forReduction <= total {
		t.Logf("RESULT: does not pass (%.2f%% of all coins voted for a reduction; more than 50%% needed)", 100*float64(forReduction)/float64(total))
		return
	}
	best := ""
	for _, c := range voteOrder[1:] {
		if best == "" || weight[c] > weight[best] {
			best = c
		}
	}
	t.Logf("RESULT: passes with %.2f%% of all coins for a reduction; ratio %s", 100*float64(forReduction)/float64(total), best)
}
