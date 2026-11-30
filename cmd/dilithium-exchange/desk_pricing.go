package main

import (
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"strconv"
	"strings"
)

// Money in the desk is integer-only:
//   - USD amounts are micro-dollars (1 USD = 1_000_000 µUSD).
//   - DLT amounts are base units (1 DLT = DLTUnit = 1e8).
//   - Ladder prices are µUSD per whole DLT.
const microUSD int64 = 1_000_000

// Tranche is one step of the price ladder: Amount DLT sold at PriceMicro each.
type Tranche struct {
	Amount     int64 // DLT base units offered in this step
	PriceMicro int64 // µUSD per whole DLT
}

// Ladder is the ordered list of tranches. DLT is sold from the first tranche
// upwards; the position in the ladder is the total DLT sold or reserved.
type Ladder []Tranche

// DefaultLadder: 300,000 DLT in six 50k steps starting at $0.05.
func DefaultLadder() Ladder {
	prices := []string{"0.05", "0.06", "0.07", "0.085", "0.10", "0.12"}
	l := make(Ladder, len(prices))
	for i, p := range prices {
		pm, _ := parseUSD(p)
		l[i] = Tranche{Amount: 50_000 * DLTUnit, PriceMicro: pm}
	}
	return l
}

// ladderFile is the JSON shape of a ladder file:
// [{"dlt": 50000, "price_usd": "0.05"}, ...]
type ladderFileEntry struct {
	DLT      json.Number `json:"dlt"`
	PriceUSD string      `json:"price_usd"`
}

// LoadLadder reads a ladder from a JSON file.
func LoadLadder(path string) (Ladder, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var entries []ladderFileEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, fmt.Errorf("parse ladder: %w", err)
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("ladder is empty")
	}
	var l Ladder
	for i, e := range entries {
		amt, err := parseDLT(e.DLT.String())
		if err != nil || amt <= 0 {
			return nil, fmt.Errorf("tranche %d: bad dlt amount %q", i+1, e.DLT)
		}
		price, err := parseUSD(e.PriceUSD)
		if err != nil || price <= 0 {
			return nil, fmt.Errorf("tranche %d: bad price_usd %q", i+1, e.PriceUSD)
		}
		l = append(l, Tranche{Amount: amt, PriceMicro: price})
	}
	return l, nil
}

// Total is the total DLT offered.
func (l Ladder) Total() int64 {
	var t int64
	for _, tr := range l {
		t += tr.Amount
	}
	return t
}

// PriceAt returns the price of the next DLT at ladder position pos, and the
// tranche index (0-based). ok=false means the ladder is sold out.
func (l Ladder) PriceAt(pos int64) (priceMicro int64, idx int, ok bool) {
	var start int64
	for i, tr := range l {
		if pos < start+tr.Amount {
			return tr.PriceMicro, i, true
		}
		start += tr.Amount
	}
	return 0, -1, false
}

// Cost returns the µUSD cost of buying amount base units starting at ladder
// position pos. Each tranche's share is rounded up to the next µUSD so the
// desk never undercharges. Errors if the ladder doesn't have enough left.
func (l Ladder) Cost(pos, amount int64) (int64, error) {
	if amount <= 0 {
		return 0, fmt.Errorf("amount must be positive")
	}
	if pos < 0 || pos+amount > l.Total() {
		return 0, fmt.Errorf("not enough DLT left for sale")
	}
	var cost int64
	var start int64
	remaining := amount
	cur := pos
	for _, tr := range l {
		end := start + tr.Amount
		if cur < end && remaining > 0 {
			take := min64(end-cur, remaining)
			cost += ceilMulDiv(take, tr.PriceMicro, DLTUnit)
			cur += take
			remaining -= take
		}
		start = end
	}
	return cost, nil
}

// AmountForUSD returns how many base units usdMicro buys starting at pos,
// rounded down to a multiple of step. The cost of the returned amount is <= usdMicro.
func (l Ladder) AmountForUSD(pos, usdMicro, step int64) int64 {
	if usdMicro <= 0 || step <= 0 {
		return 0
	}
	var amount int64
	left := usdMicro
	var start int64
	cur := pos
	for _, tr := range l {
		end := start + tr.Amount
		if cur < end && left > 0 {
			capacity := end - cur
			affordable := mulDiv(left, DLTUnit, tr.PriceMicro) // floor
			take := min64(capacity, affordable)
			amount += take
			cur += take
			left -= ceilMulDiv(take, tr.PriceMicro, DLTUnit)
			if take < capacity {
				break
			}
		}
		start = end
	}
	amount -= amount % step
	// Per-tranche rounding can push the cost a hair over budget; step down until it fits.
	for amount > 0 {
		c, err := l.Cost(pos, amount)
		if err == nil && c <= usdMicro {
			break
		}
		amount -= step
	}
	if amount < 0 {
		return 0
	}
	return amount
}

// --- integer helpers ---

// mulDiv computes floor(a*b/c) without int64 overflow.
func mulDiv(a, b, c int64) int64 {
	r := new(big.Int).Mul(big.NewInt(a), big.NewInt(b))
	r.Quo(r, big.NewInt(c))
	return r.Int64()
}

// ceilMulDiv computes ceil(a*b/c) for non-negative inputs without overflow.
func ceilMulDiv(a, b, c int64) int64 {
	r := new(big.Int).Mul(big.NewInt(a), big.NewInt(b))
	r.Add(r, big.NewInt(c-1))
	r.Quo(r, big.NewInt(c))
	return r.Int64()
}

// parseDecimal parses a non-negative decimal string into an integer scaled by
// 10^decimals, rejecting more precision than decimals allows. No floats.
func parseDecimal(s string, decimals int) (*big.Int, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, fmt.Errorf("empty amount")
	}
	if strings.HasPrefix(s, "-") || strings.HasPrefix(s, "+") {
		return nil, fmt.Errorf("invalid amount %q", s)
	}
	whole, frac, _ := strings.Cut(s, ".")
	if whole == "" {
		whole = "0"
	}
	if len(frac) > decimals {
		// Allow trailing zeros beyond precision ("1.500000000"), reject real precision loss.
		if strings.Trim(frac[decimals:], "0") != "" {
			return nil, fmt.Errorf("too many decimal places in %q (max %d)", s, decimals)
		}
		frac = frac[:decimals]
	}
	frac += strings.Repeat("0", decimals-len(frac))
	for _, c := range whole + frac {
		if c < '0' || c > '9' {
			return nil, fmt.Errorf("invalid amount %q", s)
		}
	}
	v, ok := new(big.Int).SetString(whole+frac, 10)
	if !ok {
		return nil, fmt.Errorf("invalid amount %q", s)
	}
	return v, nil
}

func parseUSD(s string) (int64, error) {
	v, err := parseDecimal(strings.TrimPrefix(strings.TrimSpace(s), "$"), 6)
	if err != nil {
		return 0, err
	}
	if !v.IsInt64() {
		return 0, fmt.Errorf("amount too large")
	}
	return v.Int64(), nil
}

func parseDLT(s string) (int64, error) {
	v, err := parseDecimal(s, 8)
	if err != nil {
		return 0, err
	}
	if !v.IsInt64() {
		return 0, fmt.Errorf("amount too large")
	}
	return v.Int64(), nil
}

// formatUnits renders an integer amount with the given number of decimals,
// trimming trailing zeros (keeps at least minDecimals).
func formatUnits(v *big.Int, decimals, minDecimals int) string {
	if v == nil {
		v = new(big.Int)
	}
	neg := v.Sign() < 0
	abs := new(big.Int).Abs(v)
	s := abs.String()
	if len(s) <= decimals {
		s = strings.Repeat("0", decimals-len(s)+1) + s
	}
	whole, frac := s[:len(s)-decimals], s[len(s)-decimals:]
	for len(frac) > minDecimals && strings.HasSuffix(frac, "0") {
		frac = frac[:len(frac)-1]
	}
	out := whole
	if frac != "" {
		out += "." + frac
	}
	if neg {
		out = "-" + out
	}
	return out
}

// formatUSD keeps at least 2 decimals and up to 6, so "$0.085" reads correctly.
func formatUSD(micro int64) string { return formatUnits(big.NewInt(micro), 6, 2) }

func formatDLTShort(base int64) string { return formatUnits(big.NewInt(base), 8, 0) }

func itoa(v int64) string { return strconv.FormatInt(v, 10) }
