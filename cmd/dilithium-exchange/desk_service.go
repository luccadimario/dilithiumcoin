package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"math/big"
	"strings"
	"sync"
	"time"
)

// DeskConfig holds the desk's business rules. USD values are µUSD.
type DeskConfig struct {
	Ladder               Ladder
	Currencies           []string // enabled pay-with currencies, in display order
	MinOrderUSD          int64
	MaxOrderUSD          int64
	MaxAddressDailyUSD   int64 // per DLT address, rolling 24h
	MaxDailyUSD          int64 // whole desk, rolling 24h
	MaxOpenQuotesPerIP   int64
	QuoteTTL             time.Duration
	ExpiryGrace          time.Duration // payments first seen this long after expiry still count as on time
	UnderpayToleranceBPS int64         // accept payments this many basis points short (exchange-withdrawal fees)
	UnderpaidAfter       time.Duration // after expiry+this, a short payment becomes "underpaid"
	LateWatch            time.Duration // keep watching expired quotes for late payments this long
	StuckAfter           time.Duration // flag DLT deliveries not mined after this long
	DLTFee               int64         // DLT network fee per delivery, base units
	Confirmations        map[string]int64
}

func DefaultDeskConfig() DeskConfig {
	return DeskConfig{
		Ladder:               DefaultLadder(),
		Currencies:           []string{CurBTC, CurETH, CurUSDC},
		MinOrderUSD:          5 * microUSD,
		MaxOrderUSD:          100 * microUSD,
		MaxAddressDailyUSD:   300 * microUSD,
		MaxDailyUSD:          2000 * microUSD,
		MaxOpenQuotesPerIP:   3,
		QuoteTTL:             30 * time.Minute,
		ExpiryGrace:          5 * time.Minute,
		UnderpayToleranceBPS: 100, // 1%
		UnderpaidAfter:       time.Hour,
		LateWatch:            72 * time.Hour,
		StuckAfter:           time.Hour,
		DLTFee:               DefaultFee,
		Confirmations:        map[string]int64{CurBTC: 2, CurETH: 12, CurUSDC: 12},
	}
}

// QuoteError is a buyer-facing error (safe to show in the UI).
type QuoteError struct {
	Status int
	Msg    string
}

func (e *QuoteError) Error() string { return e.Msg }

func qerr(status int, format string, args ...interface{}) error {
	return &QuoteError{Status: status, Msg: fmt.Sprintf(format, args...)}
}

type Desk struct {
	cfg      DeskConfig
	store    *DeskStore
	treasury Treasury
	deriver  *AddressDeriver
	checkers map[string]PaymentChecker
	rates    RateSource
	now      func() time.Time
	logf     func(format string, args ...interface{})

	quoteMu   sync.Mutex // serializes quote creation (ladder position + limits)
	deliverMu sync.Mutex // serializes DLT sends

	lastLateCheck time.Time
}

func NewDesk(cfg DeskConfig, store *DeskStore, treasury Treasury, deriver *AddressDeriver,
	checkers map[string]PaymentChecker, rates RateSource) *Desk {
	return &Desk{
		cfg: cfg, store: store, treasury: treasury, deriver: deriver,
		checkers: checkers, rates: rates,
		now:  time.Now,
		logf: log.Printf,
	}
}

func (d *Desk) Paused() bool { return d.store.GetMeta("paused") == "1" }

func (d *Desk) SetPaused(p bool) error {
	v := "0"
	if p {
		v = "1"
	}
	return d.store.SetMeta("paused", v)
}

func (d *Desk) currencyEnabled(c string) bool {
	for _, x := range d.cfg.Currencies {
		if x == c {
			return d.checkers[c] != nil
		}
	}
	return false
}

// Position is how much of the ladder is sold or reserved.
func (d *Desk) Position() (int64, error) { return d.store.SumDLT(reservingStatuses...) }

// ---------------------------------------------------------------------------
// Quotes
// ---------------------------------------------------------------------------

type QuoteRequest struct {
	DLTAddress string
	DLTAmount  string // either this…
	USDAmount  string // …or this
	Currency   string
	Attest     bool
	ClientIP   string
}

const dltStepFromUSD = DLTUnit / 100 // USD-sized orders round down to 0.01 DLT

func (d *Desk) CreateQuote(ctx context.Context, req QuoteRequest) (*DeskOrder, error) {
	if d.Paused() {
		return nil, qerr(503, "The desk is paused right now. Please check back later.")
	}
	cur := strings.ToUpper(strings.TrimSpace(req.Currency))
	if !d.currencyEnabled(cur) {
		return nil, qerr(400, "Pick a payment currency: %s.", strings.Join(d.cfg.Currencies, ", "))
	}
	if !req.Attest {
		return nil, qerr(400, "Please confirm the eligibility statement to continue.")
	}
	addr, err := NormalizeDLTAddress(req.DLTAddress)
	if err != nil {
		return nil, qerr(400, "%s", capitalize(err.Error())+".")
	}
	if addr == strings.ToLower(d.treasury.Address()) {
		return nil, qerr(400, "That's the desk's own address — enter the DLT address you want to receive at.")
	}

	d.quoteMu.Lock()
	defer d.quoteMu.Unlock()

	pos, err := d.Position()
	if err != nil {
		return nil, err
	}
	total := d.cfg.Ladder.Total()
	if pos >= total {
		return nil, qerr(409, "Sold out — all %s DLT on offer has been sold.", formatDLTShort(total))
	}

	var amount int64
	switch {
	case strings.TrimSpace(req.DLTAmount) != "":
		if amount, err = parseDLT(req.DLTAmount); err != nil || amount <= 0 {
			return nil, qerr(400, "Enter a valid DLT amount.")
		}
	case strings.TrimSpace(req.USDAmount) != "":
		usd, err := parseUSD(req.USDAmount)
		if err != nil || usd <= 0 {
			return nil, qerr(400, "Enter a valid dollar amount.")
		}
		if usd > d.cfg.MaxOrderUSD {
			return nil, qerr(400, "The most you can buy per order is $%s.", formatUSD(d.cfg.MaxOrderUSD))
		}
		amount = d.cfg.Ladder.AmountForUSD(pos, usd, dltStepFromUSD)
		if amount <= 0 {
			return nil, qerr(400, "That amount is too small.")
		}
	default:
		return nil, qerr(400, "Enter how much DLT (or how many dollars' worth) you want.")
	}
	if pos+amount > total {
		return nil, qerr(409, "Only %s DLT is left for sale.", formatDLTShort(total-pos))
	}

	cost, err := d.cfg.Ladder.Cost(pos, amount)
	if err != nil {
		return nil, qerr(409, "%s", err.Error())
	}
	if cost < d.cfg.MinOrderUSD {
		return nil, qerr(400, "The minimum order is $%s.", formatUSD(d.cfg.MinOrderUSD))
	}
	if cost > d.cfg.MaxOrderUSD {
		maxDLT := d.cfg.Ladder.AmountForUSD(pos, d.cfg.MaxOrderUSD, dltStepFromUSD)
		return nil, qerr(400, "The most you can buy per order is $%s (about %s DLT right now).",
			formatUSD(d.cfg.MaxOrderUSD), formatDLTShort(maxDLT))
	}

	if n, _ := d.store.CountAwaitingByIP(req.ClientIP); n >= d.cfg.MaxOpenQuotesPerIP {
		return nil, qerr(429, "You have %d unpaid quotes open. Pay or let one expire before starting another.", n)
	}
	if n, _ := d.store.CountAwaitingByAddress(addr); n >= 2 {
		return nil, qerr(429, "There are already unpaid quotes for this DLT address. Pay or let one expire first.")
	}
	since := d.now().Add(-24 * time.Hour).Unix()
	if used, err := d.store.SumUSDSince(since, addr); err != nil {
		return nil, err
	} else if used+cost > d.cfg.MaxAddressDailyUSD {
		return nil, qerr(429, "Each address can buy up to $%s per 24 hours (you have $%s left).",
			formatUSD(d.cfg.MaxAddressDailyUSD), formatUSD(max64(0, d.cfg.MaxAddressDailyUSD-used)))
	}
	if used, err := d.store.SumUSDSince(since, ""); err != nil {
		return nil, err
	} else if used+cost > d.cfg.MaxDailyUSD {
		return nil, qerr(429, "The desk has hit its daily limit. Please try again tomorrow.")
	}

	// The treasury must cover this order on top of everything already owed.
	bal, err := d.treasury.GetBalance()
	if err != nil {
		d.logf("[desk] treasury balance check failed: %v", err)
		return nil, qerr(503, "The desk can't reach the Dilithium network right now. Please try again shortly.")
	}
	owed, _ := d.store.SumDLT(owedStatuses...)
	nOwed, _ := d.store.CountByStatus(owedStatuses...)
	if bal-owed-(nOwed+1)*d.cfg.DLTFee < amount {
		return nil, qerr(409, "The desk doesn't have enough DLT on hand for that order right now.")
	}

	rate, err := d.rates.Rate(ctx, cur)
	if err != nil {
		d.logf("[desk] rate for %s: %v", cur, err)
		return nil, qerr(503, "Couldn't get a %s price right now. Try another currency or try again shortly.", cur)
	}

	pid := make([]byte, 12)
	if _, err := rand.Read(pid); err != nil {
		return nil, err
	}
	now := d.now()
	o := &DeskOrder{
		PublicID:          hex.EncodeToString(pid),
		Status:            StAwaiting,
		DLTAddress:        addr,
		DLTAmount:         amount,
		USDMicro:          cost,
		PayCurrency:       cur,
		PayAmount:         cryptoAmountFor(cur, cost, rate),
		RateMicro:         rate,
		ReceivedSeen:      new(big.Int),
		ReceivedConfirmed: new(big.Int),
		ClientIP:          req.ClientIP,
		CreatedAt:         now.Unix(),
		ExpiresAt:         now.Add(d.cfg.QuoteTTL).Unix(),
	}
	err = d.store.InsertOrder(o, func(id int64) (string, error) { return d.deriver.Address(cur, id) })
	if err != nil {
		return nil, fmt.Errorf("save order: %w", err)
	}
	d.logf("[desk] quote #%d: %s DLT for $%s in %s → %s", o.ID, formatDLTShort(amount), formatUSD(cost), cur, o.PayAddress)
	return o, nil
}

// ---------------------------------------------------------------------------
// Background processing
// ---------------------------------------------------------------------------

// Tick runs one pass: check payments, deliver paid orders, track deliveries.
func (d *Desk) Tick(ctx context.Context) {
	d.recoverInterrupted()

	active, err := d.store.ListByStatus(StAwaiting, StConfirming)
	if err != nil {
		d.logf("[desk] list active: %v", err)
	}
	for _, o := range active {
		d.checkPayment(ctx, o)
	}

	if d.now().Sub(d.lastLateCheck) >= 5*time.Minute {
		d.lastLateCheck = d.now()
		d.checkLatePayments(ctx)
	}

	paid, _ := d.store.ListByStatus(StPaid)
	for _, o := range paid {
		d.deliver(o)
	}

	d.trackDeliveries()
}

func (d *Desk) Run(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	d.Tick(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			d.Tick(ctx)
		}
	}
}

// threshold is the minimum accepted payment: required minus the tolerance.
func (d *Desk) threshold(o *DeskOrder) *big.Int {
	t := new(big.Int).Mul(o.PayAmount, big.NewInt(10_000-d.cfg.UnderpayToleranceBPS))
	return t.Quo(t, big.NewInt(10_000))
}

func (d *Desk) checkPayment(ctx context.Context, o *DeskOrder) {
	checker := d.checkers[o.PayCurrency]
	if checker == nil {
		return
	}
	cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	st, err := checker.Check(cctx, o.PayAddress)
	cancel()
	if err != nil {
		d.logf("[desk] check payment #%d (%s): %v", o.ID, o.PayCurrency, err)
		return
	}
	now := d.now().Unix()
	o.ReceivedSeen, o.ReceivedConfirmed = st.Seen, st.Confirmed
	if len(st.TxIDs) > 0 {
		o.PayTxIDs = strings.Join(st.TxIDs, ",")
	}
	need := d.threshold(o)
	graceEnd := o.ExpiresAt + int64(d.cfg.ExpiryGrace.Seconds())

	if st.Seen.Sign() > 0 && o.PaymentSeenAt == 0 {
		if now > graceEnd {
			// Nothing was seen during the quote window; the money showed up afterwards.
			o.PaymentSeenAt = now
			o.Status = StLatePayment
			o.NeedsReview = true
			o.Note = appendNote(o.Note, "payment arrived after the quote expired")
			d.save(o)
			return
		}
		o.PaymentSeenAt = now
		o.Status = StConfirming
	}

	switch {
	case st.Confirmed.Cmp(need) >= 0:
		o.Status = StPaid
		o.PaidAt = now
		over := new(big.Int).Sub(st.Confirmed, o.PayAmount)
		if over.Sign() > 0 {
			o.Note = appendNote(o.Note, fmt.Sprintf("overpaid by %s %s", formatUnits(over, currencyDecimals[o.PayCurrency], 0), o.PayCurrency))
			// Flag only meaningful overpayments (>5%) for a possible refund.
			if new(big.Int).Mul(over, big.NewInt(20)).Cmp(o.PayAmount) > 0 {
				o.NeedsReview = true
			}
		}
	case o.Status == StAwaiting && now > graceEnd:
		o.Status = StExpired
	case o.Status == StConfirming && st.Seen.Cmp(need) < 0 && now > o.ExpiresAt+int64(d.cfg.UnderpaidAfter.Seconds()):
		o.Status = StUnderpaid
		o.NeedsReview = true
		o.Note = appendNote(o.Note, fmt.Sprintf("received %s of %s %s",
			formatUnits(st.Seen, currencyDecimals[o.PayCurrency], 0), formatUnits(o.PayAmount, currencyDecimals[o.PayCurrency], 0), o.PayCurrency))
	case o.Status == StConfirming && !o.NeedsReview && now > o.PaymentSeenAt+24*3600:
		o.NeedsReview = true
		o.Note = appendNote(o.Note, "payment still not confirmed after 24h")
	}
	d.save(o)
}

func (d *Desk) checkLatePayments(ctx context.Context) {
	expired, err := d.store.ExpiredSince(d.now().Add(-d.cfg.LateWatch).Unix())
	if err != nil {
		return
	}
	for _, o := range expired {
		checker := d.checkers[o.PayCurrency]
		if checker == nil {
			continue
		}
		cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		st, err := checker.Check(cctx, o.PayAddress)
		cancel()
		if err != nil || st.Seen.Sign() == 0 {
			continue
		}
		o.ReceivedSeen, o.ReceivedConfirmed = st.Seen, st.Confirmed
		if len(st.TxIDs) > 0 {
			o.PayTxIDs = strings.Join(st.TxIDs, ",")
		}
		o.PaymentSeenAt = d.now().Unix()
		o.Status = StLatePayment
		o.NeedsReview = true
		o.Note = appendNote(o.Note, "payment arrived after the quote expired")
		d.save(o)
		d.logf("[desk] late payment on expired quote #%d — needs review", o.ID)
	}
}

// deliver sends DLT for a paid order. The tx ID is saved before broadcasting,
// so an interrupted send can be checked against the node instead of guessed.
func (d *Desk) deliver(o *DeskOrder) {
	d.deliverMu.Lock()
	defer d.deliverMu.Unlock()

	cur, err := d.store.GetByID(o.ID)
	if err != nil || cur == nil || cur.Status != StPaid {
		return // someone else got to it
	}
	o = cur

	tx, err := d.treasury.SignDLT(o.DLTAddress, o.DLTAmount, d.cfg.DLTFee)
	if err != nil {
		o.Status, o.NeedsReview = StDeliveryFailed, true
		o.Note = appendNote(o.Note, "could not sign DLT tx: "+err.Error())
		d.save(o)
		return
	}
	o.Status, o.DLTTxID = StDelivering, tx.ID
	if err := d.store.SaveOrder(o); err != nil {
		d.logf("[desk] #%d: could not record tx before sending, not sending: %v", o.ID, err)
		return
	}

	if err := d.treasury.SubmitDLT(tx); err != nil {
		if state, _ := d.treasury.TxState(tx.ID); state != DLTTxUnknown {
			d.markDelivered(o, state)
			return
		}
		o.Status, o.NeedsReview = StDeliveryFailed, true
		o.Note = appendNote(o.Note, "DLT send failed: "+err.Error())
		d.save(o)
		d.logf("[desk] #%d delivery failed: %v", o.ID, err)
		return
	}
	d.markDelivered(o, DLTTxInMempool)
}

func (d *Desk) markDelivered(o *DeskOrder, state DLTTxState) {
	now := d.now().Unix()
	o.Status, o.DeliveredAt = StDelivered, now
	if state == DLTTxMined {
		o.Status, o.CompletedAt = StCompleted, now
	}
	d.save(o)
	d.logf("[desk] #%d delivered %s DLT to %s (tx %s…)", o.ID, formatDLTShort(o.DLTAmount), o.DLTAddress, short(o.DLTTxID, 16))
}

// recoverInterrupted handles orders left in "delivering" by a crash or restart.
// It never re-sends: if the recorded tx isn't on the node, a human decides.
func (d *Desk) recoverInterrupted() {
	stuck, _ := d.store.ListByStatus(StDelivering)
	for _, o := range stuck {
		state, err := d.treasury.TxState(o.DLTTxID)
		if err != nil {
			continue // node unreachable; try next tick
		}
		if state != DLTTxUnknown {
			d.markDelivered(o, state)
			continue
		}
		o.Status, o.NeedsReview = StDeliveryFailed, true
		o.Note = appendNote(o.Note, "send was interrupted and the tx isn't on the node")
		d.save(o)
	}
}

func (d *Desk) trackDeliveries() {
	sent, _ := d.store.ListByStatus(StDelivered)
	now := d.now().Unix()
	for _, o := range sent {
		state, err := d.treasury.TxState(o.DLTTxID)
		if err != nil {
			continue
		}
		switch {
		case state == DLTTxMined:
			o.Status, o.CompletedAt = StCompleted, now
			d.save(o)
		case state == DLTTxUnknown && now-o.DeliveredAt > 600:
			o.Status, o.NeedsReview = StDeliveryFailed, true
			o.Note = appendNote(o.Note, "DLT tx disappeared from the node before being mined")
			d.save(o)
		case state == DLTTxInMempool && !o.NeedsReview && now-o.DeliveredAt > int64(d.cfg.StuckAfter.Seconds()):
			o.NeedsReview = true
			o.Note = appendNote(o.Note, "DLT tx not mined yet after "+d.cfg.StuckAfter.String())
			d.save(o)
		}
	}
}

func (d *Desk) save(o *DeskOrder) {
	if err := d.store.SaveOrder(o); err != nil {
		d.logf("[desk] save order #%d: %v", o.ID, err)
	}
}

// ---------------------------------------------------------------------------
// Admin actions
// ---------------------------------------------------------------------------

var ErrBadState = errors.New("order is not in a state that allows this")

// Retry re-sends a failed delivery, after making sure the previous tx never landed.
func (d *Desk) Retry(id int64) (*DeskOrder, error) {
	o, err := d.store.GetByID(id)
	if err != nil || o == nil {
		return nil, fmt.Errorf("order not found")
	}
	if o.Status != StDeliveryFailed {
		return nil, ErrBadState
	}
	if o.DLTTxID != "" {
		state, err := d.treasury.TxState(o.DLTTxID)
		if err != nil {
			return nil, fmt.Errorf("can't reach the node to check the previous tx: %w", err)
		}
		if state != DLTTxUnknown {
			d.markDelivered(o, state)
			return d.store.GetByID(id)
		}
	}
	o.Status, o.NeedsReview = StPaid, false
	o.Note = appendNote(o.Note, "admin retried delivery")
	if err := d.store.SaveOrder(o); err != nil {
		return nil, err
	}
	d.deliver(o)
	return d.store.GetByID(id)
}

// Approve delivers DLT for an underpaid / late / stuck-confirming order.
// dltAmount <= 0 means "pro-rata": the quoted DLT scaled by what was actually paid.
func (d *Desk) Approve(id, dltAmount int64) (*DeskOrder, error) {
	o, err := d.store.GetByID(id)
	if err != nil || o == nil {
		return nil, fmt.Errorf("order not found")
	}
	if o.Status != StUnderpaid && o.Status != StLatePayment && o.Status != StConfirming {
		return nil, ErrBadState
	}
	if o.ReceivedConfirmed.Sign() == 0 {
		return nil, fmt.Errorf("no confirmed payment on this order yet")
	}
	if dltAmount <= 0 {
		dltAmount = proRata(o.DLTAmount, o.ReceivedConfirmed, o.PayAmount)
	}
	if dltAmount <= 0 {
		return nil, fmt.Errorf("computed DLT amount is zero")
	}
	o.Note = appendNote(o.Note, fmt.Sprintf("admin approved delivery of %s DLT (quoted %s)", formatDLTShort(dltAmount), formatDLTShort(o.DLTAmount)))
	o.DLTAmount = dltAmount
	o.Status, o.NeedsReview, o.PaidAt = StPaid, false, d.now().Unix()
	if err := d.store.SaveOrder(o); err != nil {
		return nil, err
	}
	d.deliver(o)
	return d.store.GetByID(id)
}

// proRata scales quoted DLT by paid/required, capped at the quoted amount.
func proRata(quoted int64, paid, required *big.Int) int64 {
	if required.Sign() == 0 {
		return 0
	}
	v := new(big.Int).Mul(big.NewInt(quoted), paid)
	v.Quo(v, required)
	if v.Cmp(big.NewInt(quoted)) > 0 {
		return quoted
	}
	return v.Int64()
}

// Resolve closes an order out by hand (refunded, cancelled, written off).
func (d *Desk) Resolve(id int64, note string) (*DeskOrder, error) {
	o, err := d.store.GetByID(id)
	if err != nil || o == nil {
		return nil, fmt.Errorf("order not found")
	}
	switch o.Status {
	case StPaid, StDelivering, StDelivered, StCompleted, StResolved:
		return nil, ErrBadState
	}
	if o.Status == StDeliveryFailed && o.DLTTxID != "" {
		if state, err := d.treasury.TxState(o.DLTTxID); err != nil || state != DLTTxUnknown {
			return nil, fmt.Errorf("the previous DLT tx may still land — check it before resolving")
		}
	}
	o.Status, o.NeedsReview = StResolved, false
	o.Note = appendNote(o.Note, "resolved: "+strings.TrimSpace(note))
	return o, d.store.SaveOrder(o)
}

// Acknowledge clears the review flag without changing status.
func (d *Desk) Acknowledge(id int64) (*DeskOrder, error) {
	o, err := d.store.GetByID(id)
	if err != nil || o == nil {
		return nil, fmt.Errorf("order not found")
	}
	o.NeedsReview = false
	return o, d.store.SaveOrder(o)
}

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------

func appendNote(existing, add string) string {
	stamp := time.Now().UTC().Format("2006-01-02 15:04")
	line := stamp + " " + add
	if existing == "" {
		return line
	}
	return existing + "\n" + line
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func short(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

func max64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
