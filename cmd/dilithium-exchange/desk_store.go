package main

import (
	"database/sql"
	"fmt"
	"math/big"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// Order statuses.
const (
	StAwaiting       = "awaiting_payment" // quote issued, waiting for buyer to pay
	StConfirming     = "confirming"       // payment seen, waiting for confirmations
	StPaid           = "paid"             // fully paid, queued for DLT delivery
	StDelivering     = "delivering"       // DLT tx signed + recorded, being submitted
	StDelivered      = "delivered"        // DLT tx accepted by node, not yet mined
	StCompleted      = "completed"        // DLT tx mined
	StDeliveryFailed = "delivery_failed"  // node rejected the DLT tx; admin decides
	StExpired        = "expired"          // quote ran out, nothing was paid
	StUnderpaid      = "underpaid"        // paid less than quoted; admin decides
	StLatePayment    = "late_payment"     // payment arrived after the quote expired; admin decides
	StResolved       = "resolved"         // admin closed it out (e.g. refunded by hand)
)

// reservingStatuses hold their DLT against the ladder and the treasury.
var reservingStatuses = []string{StAwaiting, StConfirming, StPaid, StDelivering, StDelivered, StCompleted, StDeliveryFailed}

// owedStatuses are DLT the treasury still has to send.
var owedStatuses = []string{StAwaiting, StConfirming, StPaid, StDelivering, StDeliveryFailed}

type DeskOrder struct {
	ID                int64
	PublicID          string
	Status            string
	DLTAddress        string // raw 40-hex
	DLTAmount         int64  // base units
	USDMicro          int64
	PayCurrency       string
	PayAddress        string
	PayAmount         *big.Int // smallest unit
	RateMicro         int64    // µUSD per coin at quote time
	ReceivedSeen      *big.Int
	ReceivedConfirmed *big.Int
	PayTxIDs          string // comma-separated
	DLTTxID           string
	ClientIP          string
	CreatedAt         int64
	ExpiresAt         int64
	PaymentSeenAt     int64
	PaidAt            int64
	DeliveredAt       int64
	CompletedAt       int64
	NeedsReview       bool
	Note              string
}

type DeskStore struct {
	db *sql.DB
}

func OpenDeskStore(path string) (*DeskStore, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`
PRAGMA journal_mode=WAL;
PRAGMA busy_timeout=5000;
CREATE TABLE IF NOT EXISTS desk_orders (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	public_id TEXT UNIQUE NOT NULL,
	status TEXT NOT NULL,
	dlt_address TEXT NOT NULL,
	dlt_amount INTEGER NOT NULL CHECK (dlt_amount > 0),
	usd_micro INTEGER NOT NULL CHECK (usd_micro > 0),
	pay_currency TEXT NOT NULL,
	pay_address TEXT UNIQUE NOT NULL,
	pay_amount TEXT NOT NULL,
	rate_micro INTEGER NOT NULL,
	received_seen TEXT NOT NULL DEFAULT '0',
	received_confirmed TEXT NOT NULL DEFAULT '0',
	pay_txids TEXT NOT NULL DEFAULT '',
	dlt_txid TEXT NOT NULL DEFAULT '',
	client_ip TEXT NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL,
	expires_at INTEGER NOT NULL,
	payment_seen_at INTEGER NOT NULL DEFAULT 0,
	paid_at INTEGER NOT NULL DEFAULT 0,
	delivered_at INTEGER NOT NULL DEFAULT 0,
	completed_at INTEGER NOT NULL DEFAULT 0,
	needs_review INTEGER NOT NULL DEFAULT 0,
	note TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_desk_status ON desk_orders(status);
CREATE INDEX IF NOT EXISTS idx_desk_addr ON desk_orders(dlt_address, created_at);
CREATE TABLE IF NOT EXISTS desk_meta (key TEXT PRIMARY KEY, value TEXT NOT NULL);
`)
	if err != nil {
		return nil, fmt.Errorf("init desk schema: %w", err)
	}
	return &DeskStore{db: db}, nil
}

func (s *DeskStore) Close() error { return s.db.Close() }

const orderCols = `id, public_id, status, dlt_address, dlt_amount, usd_micro, pay_currency, pay_address,
	pay_amount, rate_micro, received_seen, received_confirmed, pay_txids, dlt_txid, client_ip,
	created_at, expires_at, payment_seen_at, paid_at, delivered_at, completed_at, needs_review, note`

type scanner interface{ Scan(...interface{}) error }

func scanOrder(r scanner) (*DeskOrder, error) {
	o := &DeskOrder{}
	var payAmt, seen, conf string
	var review int
	err := r.Scan(&o.ID, &o.PublicID, &o.Status, &o.DLTAddress, &o.DLTAmount, &o.USDMicro, &o.PayCurrency,
		&o.PayAddress, &payAmt, &o.RateMicro, &seen, &conf, &o.PayTxIDs, &o.DLTTxID, &o.ClientIP,
		&o.CreatedAt, &o.ExpiresAt, &o.PaymentSeenAt, &o.PaidAt, &o.DeliveredAt, &o.CompletedAt, &review, &o.Note)
	if err != nil {
		return nil, err
	}
	o.PayAmount, _ = new(big.Int).SetString(payAmt, 10)
	o.ReceivedSeen, _ = new(big.Int).SetString(seen, 10)
	o.ReceivedConfirmed, _ = new(big.Int).SetString(conf, 10)
	for _, p := range []**big.Int{&o.PayAmount, &o.ReceivedSeen, &o.ReceivedConfirmed} {
		if *p == nil {
			*p = new(big.Int)
		}
	}
	o.NeedsReview = review != 0
	return o, nil
}

// InsertOrder inserts an order and assigns its payment address from its row ID
// (the HD index), atomically. addrFor is called inside the transaction.
func (s *DeskStore) InsertOrder(o *DeskOrder, addrFor func(id int64) (string, error)) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`INSERT INTO desk_orders (public_id, status, dlt_address, dlt_amount, usd_micro,
		pay_currency, pay_address, pay_amount, rate_micro, client_ip, created_at, expires_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		o.PublicID, o.Status, o.DLTAddress, o.DLTAmount, o.USDMicro, o.PayCurrency,
		"pending:"+o.PublicID, o.PayAmount.String(), o.RateMicro, o.ClientIP, o.CreatedAt, o.ExpiresAt)
	if err != nil {
		return err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	addr, err := addrFor(id)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE desk_orders SET pay_address = ? WHERE id = ?`, addr, id); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	o.ID, o.PayAddress = id, addr
	return nil
}

// SaveOrder writes back all mutable fields.
func (s *DeskStore) SaveOrder(o *DeskOrder) error {
	review := 0
	if o.NeedsReview {
		review = 1
	}
	_, err := s.db.Exec(`UPDATE desk_orders SET status=?, dlt_amount=?, received_seen=?, received_confirmed=?,
		pay_txids=?, dlt_txid=?, payment_seen_at=?, paid_at=?, delivered_at=?, completed_at=?, needs_review=?, note=?
		WHERE id=?`,
		o.Status, o.DLTAmount, o.ReceivedSeen.String(), o.ReceivedConfirmed.String(), o.PayTxIDs, o.DLTTxID,
		o.PaymentSeenAt, o.PaidAt, o.DeliveredAt, o.CompletedAt, review, o.Note, o.ID)
	return err
}

func (s *DeskStore) GetByPublicID(pid string) (*DeskOrder, error) {
	o, err := scanOrder(s.db.QueryRow(`SELECT `+orderCols+` FROM desk_orders WHERE public_id = ?`, pid))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return o, err
}

func (s *DeskStore) GetByID(id int64) (*DeskOrder, error) {
	o, err := scanOrder(s.db.QueryRow(`SELECT `+orderCols+` FROM desk_orders WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return o, err
}

func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

func strArgs(ss []string) []interface{} {
	out := make([]interface{}, len(ss))
	for i, v := range ss {
		out[i] = v
	}
	return out
}

// ListByStatus returns orders in any of the statuses, oldest first.
func (s *DeskStore) ListByStatus(statuses ...string) ([]*DeskOrder, error) {
	return s.query(`SELECT `+orderCols+` FROM desk_orders WHERE status IN (`+placeholders(len(statuses))+`) ORDER BY id`,
		strArgs(statuses)...)
}

// ListAdmin returns recent orders, optionally filtered.
func (s *DeskStore) ListAdmin(status string, reviewOnly bool, limit int) ([]*DeskOrder, error) {
	q := `SELECT ` + orderCols + ` FROM desk_orders WHERE 1=1`
	var args []interface{}
	if status != "" {
		q += ` AND status = ?`
		args = append(args, status)
	}
	if reviewOnly {
		q += ` AND needs_review = 1`
	}
	q += ` ORDER BY id DESC LIMIT ?`
	args = append(args, limit)
	return s.query(q, args...)
}

// ExpiredSince returns expired orders whose quote ran out after `since` (for late-payment checks).
func (s *DeskStore) ExpiredSince(since int64) ([]*DeskOrder, error) {
	return s.query(`SELECT `+orderCols+` FROM desk_orders WHERE status = ? AND expires_at >= ? ORDER BY id`, StExpired, since)
}

// SalesLog returns delivered/completed orders, oldest first.
func (s *DeskStore) SalesLog() ([]*DeskOrder, error) {
	return s.ListByStatus(StDelivered, StCompleted)
}

func (s *DeskStore) query(q string, args ...interface{}) ([]*DeskOrder, error) {
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*DeskOrder
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// SumDLT totals dlt_amount over statuses.
func (s *DeskStore) SumDLT(statuses ...string) (int64, error) {
	var v int64
	err := s.db.QueryRow(`SELECT COALESCE(SUM(dlt_amount),0) FROM desk_orders WHERE status IN (`+placeholders(len(statuses))+`)`,
		strArgs(statuses)...).Scan(&v)
	return v, err
}

// CountOpen returns the number of orders in owed statuses (each costs a tx fee to fulfil).
func (s *DeskStore) CountByStatus(statuses ...string) (int64, error) {
	var v int64
	err := s.db.QueryRow(`SELECT COUNT(*) FROM desk_orders WHERE status IN (`+placeholders(len(statuses))+`)`,
		strArgs(statuses)...).Scan(&v)
	return v, err
}

// SumUSDSince totals usd_micro of reserving orders created since `since`,
// optionally for one DLT address.
func (s *DeskStore) SumUSDSince(since int64, dltAddress string) (int64, error) {
	q := `SELECT COALESCE(SUM(usd_micro),0) FROM desk_orders WHERE created_at >= ? AND status IN (` +
		placeholders(len(reservingStatuses)) + `)`
	args := append([]interface{}{since}, strArgs(reservingStatuses)...)
	if dltAddress != "" {
		q += ` AND dlt_address = ?`
		args = append(args, dltAddress)
	}
	var v int64
	err := s.db.QueryRow(q, args...).Scan(&v)
	return v, err
}

// CountAwaitingByIP counts unpaid quotes from one client IP.
func (s *DeskStore) CountAwaitingByIP(ip string) (int64, error) {
	var v int64
	err := s.db.QueryRow(`SELECT COUNT(*) FROM desk_orders WHERE status = ? AND client_ip = ?`, StAwaiting, ip).Scan(&v)
	return v, err
}

// CountAwaitingByAddress counts unpaid quotes for one DLT address.
func (s *DeskStore) CountAwaitingByAddress(addr string) (int64, error) {
	var v int64
	err := s.db.QueryRow(`SELECT COUNT(*) FROM desk_orders WHERE status = ? AND dlt_address = ?`, StAwaiting, addr).Scan(&v)
	return v, err
}

func (s *DeskStore) GetMeta(key string) string {
	var v string
	s.db.QueryRow(`SELECT value FROM desk_meta WHERE key = ?`, key).Scan(&v)
	return v
}

func (s *DeskStore) SetMeta(key, value string) error {
	_, err := s.db.Exec(`INSERT OR REPLACE INTO desk_meta (key, value) VALUES (?, ?)`, key, value)
	return err
}

func nowUnix() int64 { return time.Now().Unix() }
