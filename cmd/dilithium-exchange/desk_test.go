package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cloudflare/circl/sign/dilithium/mode3"
)

// ---------------------------------------------------------------- pricing

func TestLadderCostAcrossTranches(t *testing.T) {
	l := Ladder{
		{Amount: 100 * DLTUnit, PriceMicro: 50_000},  // $0.05
		{Amount: 100 * DLTUnit, PriceMicro: 100_000}, // $0.10
	}
	// 50 DLT at $0.05 = $2.50
	if c, _ := l.Cost(0, 50*DLTUnit); c != 2_500_000 {
		t.Fatalf("cost = %d, want 2500000", c)
	}
	// From position 80: 20 @ $0.05 + 30 @ $0.10 = $1 + $3 = $4
	if c, _ := l.Cost(80*DLTUnit, 50*DLTUnit); c != 4_000_000 {
		t.Fatalf("cross-tranche cost = %d, want 4000000", c)
	}
	if _, err := l.Cost(150*DLTUnit, 51*DLTUnit); err == nil {
		t.Fatal("expected sold-out error")
	}
	// Fractional DLT rounds cost up, never down.
	if c, _ := l.Cost(0, 1); c != 1 {
		t.Fatalf("1 base unit should cost 1 µUSD (rounded up), got %d", c)
	}
}

func TestLadderAmountForUSD(t *testing.T) {
	l := Ladder{
		{Amount: 100 * DLTUnit, PriceMicro: 50_000},
		{Amount: 100 * DLTUnit, PriceMicro: 100_000},
	}
	// $4 from position 80 buys 20 + 30 = 50 DLT.
	if a := l.AmountForUSD(80*DLTUnit, 4*microUSD, dltStepFromUSD); a != 50*DLTUnit {
		t.Fatalf("amount = %s, want 50", formatDLTShort(a))
	}
	// Result never costs more than the budget, for awkward budgets too.
	for _, usd := range []int64{1, 333_333, 4_999_999, 7_777_777, 14_999_999} {
		for _, pos := range []int64{0, 99*DLTUnit + 12345, 150 * DLTUnit} {
			a := l.AmountForUSD(pos, usd, dltStepFromUSD)
			if a == 0 {
				continue
			}
			c, err := l.Cost(pos, a)
			if err != nil || c > usd {
				t.Fatalf("pos=%d usd=%d: amount %d costs %d (err %v)", pos, usd, a, c, err)
			}
		}
	}
}

func TestDefaultLadder(t *testing.T) {
	l := DefaultLadder()
	if l.Total() != 300_000*DLTUnit {
		t.Fatalf("total = %s", formatDLTShort(l.Total()))
	}
	if p, _, _ := l.PriceAt(0); p != 50_000 {
		t.Fatalf("starting price = %s", formatUSD(p))
	}
	// $100 at the start buys 2000 DLT.
	if a := l.AmountForUSD(0, 100*microUSD, dltStepFromUSD); a != 2000*DLTUnit {
		t.Fatalf("$100 buys %s DLT, want 2000", formatDLTShort(a))
	}
}

func TestParseDecimal(t *testing.T) {
	ok := map[string]int64{"1": 100_000_000, "0.5": 50_000_000, ".25": 25_000_000, "1.00000000000": 100_000_000, "12345.6789": 1_234_567_890_000}
	for in, want := range ok {
		if got, err := parseDLT(in); err != nil || got != want {
			t.Errorf("parseDLT(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "-1", "1e5", "0x10", "1.000000001", "abc", "1.2.3", "+5"} {
		if _, err := parseDLT(bad); err == nil {
			t.Errorf("parseDLT(%q) should fail", bad)
		}
	}
	if v, _ := parseUSD("$100"); v != 100*microUSD {
		t.Errorf("parseUSD($100) = %d", v)
	}
}

func TestCryptoAmountFor(t *testing.T) {
	// $100 at $50,000/BTC = 0.002 BTC = 200,000 sats
	if v := cryptoAmountFor(CurBTC, 100*microUSD, 50_000*microUSD); v.Int64() != 200_000 {
		t.Fatalf("BTC = %s", v)
	}
	// $100 at $3,000/ETH = 0.0333… → rounded UP to 0.033334 ETH
	v := cryptoAmountFor(CurETH, 100*microUSD, 3_000*microUSD)
	if formatUnits(v, 18, 0) != "0.033334" {
		t.Fatalf("ETH = %s", formatUnits(v, 18, 0))
	}
	// USDC has 6 decimals = µUSD exactly
	if v := cryptoAmountFor(CurUSDC, 12_345_678, microUSD); v.Int64() != 12_345_678 {
		t.Fatalf("USDC = %s", v)
	}
}

// ---------------------------------------------------------------- addresses

func TestNormalizeDLTAddress(t *testing.T) {
	raw := strings.Repeat("ab", 20)
	cs := ChecksummedDLTAddress(raw)
	if len(cs) != 48 {
		t.Fatalf("checksummed length %d", len(cs))
	}
	for _, in := range []string{raw, strings.ToUpper(raw), cs, " " + cs + " "} {
		if got, err := NormalizeDLTAddress(in); err != nil || got != raw {
			t.Errorf("Normalize(%q) = %q, %v", in, got, err)
		}
	}
	typo := cs[:10] + "c" + cs[11:]
	if _, err := NormalizeDLTAddress(typo); err == nil {
		t.Error("typo in checksummed address should fail")
	}
	for _, bad := range []string{"", "dlt1", raw[:39], raw + "0", "zz" + raw[2:]} {
		if _, err := NormalizeDLTAddress(bad); err == nil {
			t.Errorf("Normalize(%q) should fail", bad)
		}
	}
}

// Standard BIP84 / BIP44 test vectors — proves the payment seed restores in
// ordinary wallets (Sparrow/Electrum for BTC, MetaMask for ETH/USDC).
func TestAddressDeriverVectors(t *testing.T) {
	d, err := NewAddressDeriver("abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about")
	if err != nil {
		t.Fatal(err)
	}
	if a, _ := d.Address(CurBTC, 0); a != "bc1qcr8te4kr609gcawutmrza0j4xv80jy8z306fyu" {
		t.Errorf("BTC m/84'/0'/0'/0/0 = %s", a)
	}
	if a, _ := d.Address(CurETH, 0); a != "0x9858EfFD232B4033E47d90003D41EC34EcaEda94" {
		t.Errorf("ETH m/44'/60'/0'/0/0 = %s", a)
	}
}

func TestDLTWalletTimestampsStrictlyIncrease(t *testing.T) {
	w := &DLTWallet{}
	prev := int64(0)
	for i := 0; i < 50; i++ {
		ts := w.nextTimestamp()
		if ts <= prev {
			t.Fatalf("timestamp %d not > %d", ts, prev)
		}
		prev = ts
	}
}

func TestSignDLTMatchesNodeFormat(t *testing.T) {
	pk, sk, err := mode3.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	pkb, _ := pk.MarshalBinary()
	h := sha256.Sum256(pkb)
	w := &DLTWallet{address: hex.EncodeToString(h[:])[:40], privateKey: sk, publicKey: pk}

	to := strings.Repeat("cd", 20)
	tx, err := w.SignDLT(ChecksummedDLTAddress(to), 5*DLTUnit, DefaultFee)
	if err != nil {
		t.Fatal(err)
	}
	var p struct {
		From, To, Signature, PublicKey string
		Amount, Fee, Timestamp         int64
	}
	if err := json.Unmarshal(tx.payload, &p); err != nil {
		t.Fatal(err)
	}
	if p.To != to {
		t.Fatalf("payload 'to' should be raw hex, got %s", p.To)
	}
	msg := fmt.Sprintf("dilithium-mainnet:%s%s%d%d%d", p.From, p.To, p.Amount, p.Fee, p.Timestamp)
	sig, _ := hex.DecodeString(p.Signature)
	if !mode3.Verify(pk, []byte(msg), sig) {
		t.Fatal("signature doesn't verify against node signing format")
	}
	if ok, err := VerifyDLTOwnership(p.From, msg, p.Signature, hex.EncodeToString(pkb)); !ok || err != nil {
		t.Fatalf("address/pubkey check failed: %v", err)
	}
}

// ---------------------------------------------------------------- BTC checker

func TestBTCCheckerConfirmations(t *testing.T) {
	addr := "bc1qtest"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/blocks/tip/height":
			fmt.Fprint(w, "1000")
		case "/address/" + addr + "/txs":
			fmt.Fprintf(w, `[
			 {"txid":"a","vout":[{"scriptpubkey_address":"%[1]s","value":1000},{"scriptpubkey_address":"other","value":5}],"status":{"confirmed":true,"block_height":999}},
			 {"txid":"b","vout":[{"scriptpubkey_address":"%[1]s","value":500}],"status":{"confirmed":true,"block_height":1000}},
			 {"txid":"c","vout":[{"scriptpubkey_address":"%[1]s","value":250}],"status":{"confirmed":false}}
			]`, addr)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c := &BTCChecker{APIBases: []string{"http://127.0.0.1:1", srv.URL}, Confirmations: 2, Client: srv.Client()} // first base is dead: exercises fallback
	st, err := c.Check(context.Background(), addr)
	if err != nil {
		t.Fatal(err)
	}
	if st.Seen.Int64() != 1750 || st.Confirmed.Int64() != 1000 {
		t.Fatalf("seen=%s confirmed=%s, want 1750/1000", st.Seen, st.Confirmed)
	}
	if len(st.TxIDs) != 3 {
		t.Fatalf("txids = %v", st.TxIDs)
	}
}

// ---------------------------------------------------------------- lifecycle

type fakeTreasury struct {
	mu        sync.Mutex
	balance   int64
	n         int
	submitErr error
	states    map[string]DLTTxState
	submitted []string
}

func (f *fakeTreasury) Address() string            { return strings.Repeat("ee", 20) }
func (f *fakeTreasury) GetBalance() (int64, error) { return f.balance, nil }
func (f *fakeTreasury) SignDLT(to string, amount, fee int64) (*SignedDLTTx, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.n++
	return &SignedDLTTx{ID: fmt.Sprintf("tx%d", f.n)}, nil
}
func (f *fakeTreasury) SubmitDLT(tx *SignedDLTTx) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.submitErr != nil {
		return f.submitErr
	}
	f.submitted = append(f.submitted, tx.ID)
	f.states[tx.ID] = DLTTxInMempool
	return nil
}
func (f *fakeTreasury) TxState(id string) (DLTTxState, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.states[id], nil
}

type fakeChecker struct {
	mu   sync.Mutex
	paid map[string][2]int64 // address -> {seen, confirmed}
}

func (f *fakeChecker) set(addr string, seen, conf int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.paid[addr] = [2]int64{seen, conf}
}
func (f *fakeChecker) Check(_ context.Context, addr string) (*PaymentStatus, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p := f.paid[addr]
	return &PaymentStatus{Seen: big.NewInt(p[0]), Confirmed: big.NewInt(p[1])}, nil
}

type fixedRates map[string]int64

func (r fixedRates) Rate(_ context.Context, c string) (int64, error) { return r[c], nil }

type harness struct {
	t        *testing.T
	desk     *Desk
	store    *DeskStore
	treasury *fakeTreasury
	checker  *fakeChecker
	clock    time.Time
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	store, err := OpenDeskStore(filepath.Join(t.TempDir(), "desk.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	deriver, _ := NewAddressDeriver("abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about")
	h := &harness{
		t: t, store: store,
		treasury: &fakeTreasury{balance: 1_000_000 * DLTUnit, states: map[string]DLTTxState{}},
		checker:  &fakeChecker{paid: map[string][2]int64{}},
		clock:    time.Unix(1_800_000_000, 0),
	}
	cfg := DefaultDeskConfig()
	h.desk = NewDesk(cfg, store, h.treasury, deriver,
		map[string]PaymentChecker{CurBTC: h.checker, CurETH: h.checker, CurUSDC: h.checker},
		fixedRates{CurBTC: 50_000 * microUSD, CurETH: 3_000 * microUSD, CurUSDC: microUSD})
	h.desk.now = func() time.Time { return h.clock }
	h.desk.logf = func(string, ...interface{}) {}
	return h
}

var nextIP = 0

func (h *harness) quote(usd string, cur string) *DeskOrder {
	h.t.Helper()
	nextIP++
	o, err := h.desk.CreateQuote(context.Background(), QuoteRequest{
		DLTAddress: ChecksummedDLTAddress(fmt.Sprintf("%040x", nextIP)),
		USDAmount:  usd, Currency: cur, Attest: true, ClientIP: fmt.Sprintf("10.0.0.%d", nextIP),
	})
	if err != nil {
		h.t.Fatalf("quote: %v", err)
	}
	return o
}

func (h *harness) reload(o *DeskOrder) *DeskOrder {
	h.t.Helper()
	n, err := h.store.GetByID(o.ID)
	if err != nil || n == nil {
		h.t.Fatalf("reload #%d: %v", o.ID, err)
	}
	return n
}

func (h *harness) tick() { h.desk.Tick(context.Background()) }

func TestHappyPath(t *testing.T) {
	h := newHarness(t)
	o := h.quote("50", CurBTC)
	if o.DLTAmount != 1000*DLTUnit || o.USDMicro != 50*microUSD {
		t.Fatalf("quote = %s DLT for $%s", formatDLTShort(o.DLTAmount), formatUSD(o.USDMicro))
	}
	if o.PayAmount.Int64() != 100_000 { // $50 @ $50k = 0.001 BTC
		t.Fatalf("pay amount = %s sats", o.PayAmount)
	}
	if !strings.HasPrefix(o.PayAddress, "bc1q") {
		t.Fatalf("pay address = %s", o.PayAddress)
	}

	h.tick()
	if s := h.reload(o).Status; s != StAwaiting {
		t.Fatalf("status = %s", s)
	}
	h.checker.set(o.PayAddress, 100_000, 0)
	h.tick()
	if s := h.reload(o).Status; s != StConfirming {
		t.Fatalf("status = %s, want confirming", s)
	}
	h.checker.set(o.PayAddress, 100_000, 100_000)
	h.tick()
	got := h.reload(o)
	if got.Status != StDelivered || got.DLTTxID == "" {
		t.Fatalf("status = %s tx=%q, want delivered", got.Status, got.DLTTxID)
	}
	h.treasury.states[got.DLTTxID] = DLTTxMined
	h.tick()
	if s := h.reload(o).Status; s != StCompleted {
		t.Fatalf("status = %s, want completed", s)
	}
	if len(h.treasury.submitted) != 1 {
		t.Fatalf("submitted %d txs", len(h.treasury.submitted))
	}
}

func TestConfirmationsCanFinishAfterExpiry(t *testing.T) {
	h := newHarness(t)
	o := h.quote("20", CurETH)
	h.checker.set(o.PayAddress, o.PayAmount.Int64(), 0)
	h.tick()
	h.clock = h.clock.Add(45 * time.Minute) // past expiry, still confirming
	h.tick()
	if s := h.reload(o).Status; s != StConfirming {
		t.Fatalf("status = %s, want confirming", s)
	}
	h.checker.set(o.PayAddress, o.PayAmount.Int64(), o.PayAmount.Int64())
	h.tick()
	if s := h.reload(o).Status; s != StDelivered {
		t.Fatalf("status = %s, want delivered", s)
	}
}

func TestUnderpayTolerance(t *testing.T) {
	h := newHarness(t)
	o := h.quote("100", CurUSDC)
	short := o.PayAmount.Int64() * 995 / 1000 // 0.5% short — within 1%
	h.checker.set(o.PayAddress, short, short)
	h.tick()
	if s := h.reload(o).Status; s != StDelivered {
		t.Fatalf("status = %s, want delivered", s)
	}
}

func TestUnderpaidThenApprovedProRata(t *testing.T) {
	h := newHarness(t)
	o := h.quote("100", CurUSDC) // 2000 DLT
	half := o.PayAmount.Int64() / 2
	h.checker.set(o.PayAddress, half, half)
	h.tick()
	h.clock = h.clock.Add(31*time.Minute + time.Hour)
	h.tick()
	got := h.reload(o)
	if got.Status != StUnderpaid || !got.NeedsReview {
		t.Fatalf("status = %s review=%v", got.Status, got.NeedsReview)
	}
	if len(h.treasury.submitted) != 0 {
		t.Fatal("must not send anything for an underpaid order")
	}
	got, err := h.desk.Approve(o.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != StDelivered || got.DLTAmount != 1000*DLTUnit {
		t.Fatalf("after approve: %s, %s DLT", got.Status, formatDLTShort(got.DLTAmount))
	}
}

func TestExpiryAndLatePayment(t *testing.T) {
	h := newHarness(t)
	o := h.quote("10", CurBTC)
	h.clock = h.clock.Add(36 * time.Minute)
	h.tick()
	if s := h.reload(o).Status; s != StExpired {
		t.Fatalf("status = %s, want expired", s)
	}
	// Expired orders release their place in the ladder.
	if pos, _ := h.desk.Position(); pos != 0 {
		t.Fatalf("position = %s after expiry", formatDLTShort(pos))
	}
	h.checker.set(o.PayAddress, o.PayAmount.Int64(), o.PayAmount.Int64())
	h.clock = h.clock.Add(6 * time.Minute)
	h.tick()
	got := h.reload(o)
	if got.Status != StLatePayment || !got.NeedsReview {
		t.Fatalf("status = %s, want late_payment", got.Status)
	}
	if len(h.treasury.submitted) != 0 {
		t.Fatal("late payments must not auto-deliver")
	}
}

func TestDeliveryFailureAndRetry(t *testing.T) {
	h := newHarness(t)
	o := h.quote("10", CurBTC)
	h.treasury.submitErr = fmt.Errorf("node down")
	h.checker.set(o.PayAddress, o.PayAmount.Int64(), o.PayAmount.Int64())
	h.tick()
	got := h.reload(o)
	if got.Status != StDeliveryFailed || !got.NeedsReview {
		t.Fatalf("status = %s", got.Status)
	}
	h.tick() // must not auto-retry
	if h.treasury.n != 1 {
		t.Fatalf("signed %d txs; failed deliveries must wait for the admin", h.treasury.n)
	}
	h.treasury.submitErr = nil
	got, err := h.desk.Retry(o.ID)
	if err != nil || got.Status != StDelivered {
		t.Fatalf("retry: %v status=%s", err, got.Status)
	}
	if _, err := h.desk.Retry(o.ID); err == nil {
		t.Fatal("retrying a delivered order must fail")
	}
}

func TestRetryDoesNotResendIfFirstTxLanded(t *testing.T) {
	h := newHarness(t)
	o := h.quote("10", CurBTC)
	h.treasury.submitErr = fmt.Errorf("timeout")
	h.checker.set(o.PayAddress, o.PayAmount.Int64(), o.PayAmount.Int64())
	h.tick()
	got := h.reload(o)
	// The node actually got it after all.
	h.treasury.states[got.DLTTxID] = DLTTxMined
	h.treasury.submitErr = nil
	got, err := h.desk.Retry(o.ID)
	if err != nil || got.Status != StCompleted {
		t.Fatalf("retry: %v status=%s", err, got.Status)
	}
	if len(h.treasury.submitted) != 0 {
		t.Fatal("must not resend when the first tx is on chain")
	}
}

func TestCrashRecoveryNeverResends(t *testing.T) {
	h := newHarness(t)
	a := h.quote("10", CurBTC)
	b := h.quote("10", CurBTC)
	for _, o := range []*DeskOrder{a, b} {
		o.Status, o.DLTTxID = StDelivering, "crash-"+itoa(o.ID)
		h.store.SaveOrder(o)
	}
	h.treasury.states["crash-"+itoa(a.ID)] = DLTTxInMempool // a made it to the node
	h.tick()
	if s := h.reload(a).Status; s != StDelivered {
		t.Fatalf("a = %s, want delivered", s)
	}
	if s := h.reload(b).Status; s != StDeliveryFailed {
		t.Fatalf("b = %s, want delivery_failed", s)
	}
	if h.treasury.n != 0 {
		t.Fatal("crash recovery must never sign new txs")
	}
}

func TestDroppedDeliveryFlagged(t *testing.T) {
	h := newHarness(t)
	o := h.quote("10", CurBTC)
	h.checker.set(o.PayAddress, o.PayAmount.Int64(), o.PayAmount.Int64())
	h.tick()
	got := h.reload(o)
	delete(h.treasury.states, got.DLTTxID) // vanished from mempool
	h.clock = h.clock.Add(11 * time.Minute)
	h.tick()
	if s := h.reload(o).Status; s != StDeliveryFailed {
		t.Fatalf("status = %s, want delivery_failed", s)
	}
}

func TestQuoteLimits(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	addr := ChecksummedDLTAddress(strings.Repeat("12", 20))
	try := func(req QuoteRequest) error {
		if req.Currency == "" {
			req.Currency = CurUSDC
		}
		if req.DLTAddress == "" {
			req.DLTAddress = addr
		}
		_, err := h.desk.CreateQuote(ctx, req)
		return err
	}
	expectErr := func(name, substr string, err error) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), substr) {
			t.Fatalf("%s: err = %v, want %q", name, err, substr)
		}
	}
	expectErr("no attest", "eligibility", try(QuoteRequest{USDAmount: "10", ClientIP: "a"}))
	expectErr("too big", "most you can buy", try(QuoteRequest{DLTAmount: "2001", Attest: true, ClientIP: "a"}))
	expectErr("too small", "minimum", try(QuoteRequest{DLTAmount: "10", Attest: true, ClientIP: "a"}))
	expectErr("bad addr", "DLT address", try(QuoteRequest{DLTAddress: "nope", USDAmount: "10", Attest: true, ClientIP: "a"}))
	expectErr("treasury addr", "desk's own", try(QuoteRequest{DLTAddress: h.treasury.Address(), USDAmount: "10", Attest: true, ClientIP: "a"}))
	expectErr("currency", "currency", try(QuoteRequest{Currency: "DOGE", USDAmount: "10", Attest: true, ClientIP: "a"}))

	// Per-IP open quote cap (3).
	for i := 0; i < 3; i++ {
		if err := try(QuoteRequest{DLTAddress: ChecksummedDLTAddress(fmt.Sprintf("%040x", 900+i)), USDAmount: "10", Attest: true, ClientIP: "ip1"}); err != nil {
			t.Fatal(err)
		}
	}
	expectErr("ip cap", "unpaid quotes", try(QuoteRequest{DLTAddress: ChecksummedDLTAddress(fmt.Sprintf("%040x", 999)), USDAmount: "10", Attest: true, ClientIP: "ip1"}))

	// Per-address daily cap ($300): 100 + 100 + 100 OK across IPs once paid, 4th fails.
	for i := 0; i < 3; i++ {
		o, err := h.desk.CreateQuote(ctx, QuoteRequest{DLTAddress: addr, USDAmount: "100", Currency: CurUSDC, Attest: true, ClientIP: fmt.Sprintf("x%d", i)})
		if err != nil {
			t.Fatalf("order %d: %v", i, err)
		}
		h.checker.set(o.PayAddress, o.PayAmount.Int64(), o.PayAmount.Int64())
		h.tick()
	}
	expectErr("address daily", "per 24 hours", try(QuoteRequest{USDAmount: "10", Attest: true, ClientIP: "y"}))
	// …and it resets after 24h.
	h.clock = h.clock.Add(25 * time.Hour)
	if err := try(QuoteRequest{USDAmount: "10", Attest: true, ClientIP: "y"}); err != nil {
		t.Fatalf("after 24h: %v", err)
	}

	// Pause.
	h.desk.SetPaused(true)
	expectErr("paused", "paused", try(QuoteRequest{USDAmount: "10", Attest: true, ClientIP: "z"}))
	h.desk.SetPaused(false)

	// Treasury can't cover.
	h.treasury.balance = 100 * DLTUnit
	expectErr("treasury", "enough DLT", try(QuoteRequest{DLTAddress: ChecksummedDLTAddress(strings.Repeat("34", 20)), USDAmount: "10", Attest: true, ClientIP: "z"}))
}

func TestPriceStepsUpAcrossTranche(t *testing.T) {
	h := newHarness(t)
	h.desk.cfg.Ladder = Ladder{
		{Amount: 1500 * DLTUnit, PriceMicro: 50_000},
		{Amount: 1500 * DLTUnit, PriceMicro: 100_000},
	}
	a := h.quote("50", CurUSDC) // 1000 DLT @ 0.05
	b := h.quote("50", CurUSDC) // 500 @ 0.05 ($25) + 250 @ 0.10 ($25) = 750 DLT
	if a.DLTAmount != 1000*DLTUnit || b.DLTAmount != 750*DLTUnit {
		t.Fatalf("a=%s b=%s", formatDLTShort(a.DLTAmount), formatDLTShort(b.DLTAmount))
	}
}

// ---------------------------------------------------------------- HTTP

func TestHTTPQuoteAndPrivacy(t *testing.T) {
	h := newHarness(t)
	srv := NewDeskServer(h.desk, strings.Repeat("t", 32), false, MainnetUSDC, 1)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	body, _ := json.Marshal(map[string]interface{}{
		"dlt_address": ChecksummedDLTAddress(strings.Repeat("56", 20)), "usd_amount": "25", "currency": "ETH", "attest": true,
	})
	resp, err := http.Post(ts.URL+"/api/desk/quote", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	var q map[string]interface{}
	json.NewDecoder(resp.Body).Decode(&q)
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("quote HTTP %d: %v", resp.StatusCode, q)
	}
	for _, leak := range []string{"client_ip", "note", "order_no", "internal_status"} {
		if _, ok := q[leak]; ok {
			t.Errorf("public order leaks %q", leak)
		}
	}
	if !strings.HasPrefix(q["pay_uri"].(string), "ethereum:0x") {
		t.Errorf("pay_uri = %v", q["pay_uri"])
	}

	r2, _ := http.Get(ts.URL + "/api/desk/order/" + q["id"].(string))
	if r2.StatusCode != 200 {
		t.Fatalf("order lookup HTTP %d", r2.StatusCode)
	}
	r2.Body.Close()

	// Admin requires the token.
	r3, _ := http.Get(ts.URL + "/api/admin/summary")
	if r3.StatusCode != 401 {
		t.Fatalf("admin without token: HTTP %d", r3.StatusCode)
	}
	req, _ := http.NewRequest("GET", ts.URL+"/api/admin/orders", nil)
	req.Header.Set("Authorization", "Bearer "+strings.Repeat("t", 32))
	r4, _ := http.DefaultClient.Do(req)
	var orders []map[string]interface{}
	json.NewDecoder(r4.Body).Decode(&orders)
	r4.Body.Close()
	if len(orders) != 1 || orders[0]["client_ip"] == nil {
		t.Fatalf("admin orders = %v", orders)
	}

	// Pages are served with a strict CSP.
	r5, _ := http.Get(ts.URL + "/")
	if r5.StatusCode != 200 || !strings.Contains(r5.Header.Get("Content-Security-Policy"), "default-src 'self'") {
		t.Fatalf("index: HTTP %d CSP=%q", r5.StatusCode, r5.Header.Get("Content-Security-Policy"))
	}
	r5.Body.Close()
	r6, _ := http.Get(ts.URL + "/order/" + q["id"].(string))
	if r6.StatusCode != 200 {
		t.Fatalf("order page HTTP %d", r6.StatusCode)
	}
	r6.Body.Close()
}
