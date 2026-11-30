package main

import (
	"context"
	"crypto/subtle"
	"embed"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math/big"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed desk_web
var deskWebFS embed.FS

type DeskServer struct {
	desk       *Desk
	adminToken string
	trustProxy bool
	usdcToken  string
	evmChainID int64
	limiter    *ipLimiter
}

func NewDeskServer(desk *Desk, adminToken string, trustProxy bool, usdcToken string, evmChainID int64) *DeskServer {
	return &DeskServer{
		desk: desk, adminToken: adminToken, trustProxy: trustProxy,
		usdcToken: usdcToken, evmChainID: evmChainID,
		limiter: &ipLimiter{max: 20, window: time.Hour},
	}
}

func (s *DeskServer) Handler() http.Handler {
	mux := http.NewServeMux()

	web, _ := fs.Sub(deskWebFS, "desk_web")
	static := http.FileServer(http.FS(web))
	// Pages are served as bytes: http.FileServer would redirect /index.html → /.
	serveFile := func(name string) http.HandlerFunc {
		page, err := fs.ReadFile(web, name)
		if err != nil {
			panic("desk_web missing " + name)
		}
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write(page)
		}
	}
	mux.HandleFunc("GET /{$}", serveFile("index.html"))
	mux.HandleFunc("GET /order/{id}", serveFile("index.html"))
	mux.HandleFunc("GET /admin", serveFile("admin.html"))
	mux.Handle("GET /assets/", static)

	mux.HandleFunc("GET /api/desk/info", s.handleInfo)
	mux.HandleFunc("POST /api/desk/quote", s.handleQuote)
	mux.HandleFunc("GET /api/desk/order/{id}", s.handleOrder)

	mux.HandleFunc("GET /api/admin/summary", s.admin(s.handleAdminSummary))
	mux.HandleFunc("GET /api/admin/orders", s.admin(s.handleAdminOrders))
	mux.HandleFunc("POST /api/admin/orders/{id}/{action}", s.admin(s.handleAdminAction))
	mux.HandleFunc("POST /api/admin/pause", s.admin(s.handleAdminPause))
	mux.HandleFunc("GET /api/admin/sales.csv", s.admin(s.handleSalesCSV))

	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		deskJSON(w, 200, map[string]string{"status": "ok"})
	})
	return securityHeaders(mux)
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			h.Set("Cache-Control", "no-store")
		}
		r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
		next.ServeHTTP(w, r)
	})
}

func deskJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func deskErr(w http.ResponseWriter, status int, msg string) {
	deskJSON(w, status, map[string]string{"error": msg})
}

func (s *DeskServer) clientIP(r *http.Request) string {
	if s.trustProxy {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			return strings.TrimSpace(strings.Split(xff, ",")[0])
		}
		if xr := r.Header.Get("X-Real-IP"); xr != "" {
			return strings.TrimSpace(xr)
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// ---------------------------------------------------------------------------
// Public
// ---------------------------------------------------------------------------

func (s *DeskServer) handleInfo(w http.ResponseWriter, r *http.Request) {
	d := s.desk
	pos, err := d.Position()
	if err != nil {
		deskErr(w, 500, "internal error")
		return
	}
	type trancheOut struct {
		DLT      string `json:"dlt"`
		PriceUSD string `json:"price_usd"`
		Sold     string `json:"sold"`
		SoldPct  int    `json:"sold_pct"`
		Current  bool   `json:"current"`
	}
	var tranches []trancheOut
	var start int64
	_, curIdx, available := d.cfg.Ladder.PriceAt(pos)
	for i, tr := range d.cfg.Ladder {
		sold := min64(max64(pos-start, 0), tr.Amount)
		tranches = append(tranches, trancheOut{
			DLT: formatDLTShort(tr.Amount), PriceUSD: formatUSD(tr.PriceMicro),
			Sold: formatDLTShort(sold), SoldPct: int(sold * 100 / tr.Amount), Current: i == curIdx,
		})
		start += tr.Amount
	}

	type curOut struct {
		Code          string `json:"code"`
		USDPrice      string `json:"usd_price,omitempty"`
		Confirmations int64  `json:"confirmations"`
		Network       string `json:"network"`
	}
	var curs []curOut
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	for _, c := range d.cfg.Currencies {
		if !d.currencyEnabled(c) {
			continue
		}
		co := curOut{Code: c, Confirmations: d.cfg.Confirmations[c], Network: networkName(c, s.evmChainID)}
		if rate, err := d.rates.Rate(ctx, c); err == nil {
			co.USDPrice = formatUSD(rate)
		}
		curs = append(curs, co)
	}

	out := map[string]interface{}{
		"paused":            d.Paused(),
		"sold_out":          !available,
		"total_dlt":         formatDLTShort(d.cfg.Ladder.Total()),
		"sold_dlt":          formatDLTShort(pos),
		"remaining_dlt":     formatDLTShort(d.cfg.Ladder.Total() - pos),
		"tranches":          tranches,
		"currencies":        curs,
		"min_order_usd":     formatUSD(d.cfg.MinOrderUSD),
		"max_order_usd":     formatUSD(d.cfg.MaxOrderUSD),
		"max_address_daily": formatUSD(d.cfg.MaxAddressDailyUSD),
		"quote_minutes":     int(d.cfg.QuoteTTL.Minutes()),
	}
	if available {
		price, _, _ := d.cfg.Ladder.PriceAt(pos)
		out["price_usd"] = formatUSD(price)
		out["max_order_dlt"] = formatDLTShort(d.cfg.Ladder.AmountForUSD(pos, d.cfg.MaxOrderUSD, dltStepFromUSD))
	}
	deskJSON(w, 200, out)
}

func networkName(c string, chainID int64) string {
	switch c {
	case CurBTC:
		return "Bitcoin"
	case CurETH, CurUSDC:
		switch chainID {
		case 1:
			return "Ethereum mainnet"
		case 8453:
			return "Base"
		case 42161:
			return "Arbitrum One"
		case 10:
			return "OP Mainnet"
		}
		return fmt.Sprintf("EVM chain %d", chainID)
	}
	return ""
}

func (s *DeskServer) handleQuote(w http.ResponseWriter, r *http.Request) {
	ip := s.clientIP(r)
	if !s.limiter.allow(ip) {
		deskErr(w, 429, "Too many requests. Please wait a bit and try again.")
		return
	}
	var req struct {
		DLTAddress string `json:"dlt_address"`
		DLTAmount  string `json:"dlt_amount"`
		USDAmount  string `json:"usd_amount"`
		Currency   string `json:"currency"`
		Attest     bool   `json:"attest"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		deskErr(w, 400, "Invalid request.")
		return
	}
	o, err := s.desk.CreateQuote(r.Context(), QuoteRequest{
		DLTAddress: req.DLTAddress, DLTAmount: req.DLTAmount, USDAmount: req.USDAmount,
		Currency: req.Currency, Attest: req.Attest, ClientIP: ip,
	})
	if err != nil {
		var qe *QuoteError
		if errors.As(err, &qe) {
			deskErr(w, qe.Status, qe.Msg)
			return
		}
		s.desk.logf("[desk] quote error: %v", err)
		deskErr(w, 500, "Something went wrong creating your quote. Please try again.")
		return
	}
	deskJSON(w, 200, s.publicOrder(o))
}

func (s *DeskServer) handleOrder(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if len(id) != 24 {
		deskErr(w, 404, "Order not found.")
		return
	}
	o, err := s.desk.store.GetByPublicID(id)
	if err != nil {
		deskErr(w, 500, "internal error")
		return
	}
	if o == nil {
		deskErr(w, 404, "Order not found.")
		return
	}
	deskJSON(w, 200, s.publicOrder(o))
}

// publicOrder is what the buyer sees. No internal IDs, IPs or admin notes.
func (s *DeskServer) publicOrder(o *DeskOrder) map[string]interface{} {
	dec := currencyDecimals[o.PayCurrency]
	payAmt := formatUnits(o.PayAmount, dec, 0)
	out := map[string]interface{}{
		"id":                 o.PublicID,
		"status":             publicStatus(o.Status),
		"dlt_address":        ChecksummedDLTAddress(o.DLTAddress),
		"dlt_amount":         formatDLTShort(o.DLTAmount),
		"usd_total":          formatUSD(o.USDMicro),
		"pay_currency":       o.PayCurrency,
		"pay_network":        networkName(o.PayCurrency, s.evmChainID),
		"pay_address":        o.PayAddress,
		"pay_amount":         payAmt,
		"pay_uri":            s.paymentURI(o),
		"rate_usd":           formatUSD(o.RateMicro),
		"received":           formatUnits(o.ReceivedSeen, dec, 0),
		"received_confirmed": formatUnits(o.ReceivedConfirmed, dec, 0),
		"confirmations":      s.desk.cfg.Confirmations[o.PayCurrency],
		"created_at":         o.CreatedAt,
		"expires_at":         o.ExpiresAt,
		"server_time":        s.desk.now().Unix(),
	}
	if o.DLTTxID != "" && (o.Status == StDelivered || o.Status == StCompleted) {
		out["dlt_txid"] = o.DLTTxID
	}
	if o.PayCurrency == CurUSDC {
		out["token_contract"] = s.usdcToken
	}
	return out
}

// publicStatus collapses internal states into what a buyer needs to know.
func publicStatus(st string) string {
	switch st {
	case StAwaiting:
		return "awaiting_payment"
	case StConfirming:
		return "confirming"
	case StPaid, StDelivering:
		return "sending"
	case StDelivered:
		return "sent"
	case StCompleted:
		return "completed"
	case StExpired:
		return "expired"
	case StResolved:
		return "closed"
	default: // underpaid, late_payment, delivery_failed
		return "under_review"
	}
}

func (s *DeskServer) paymentURI(o *DeskOrder) string {
	switch o.PayCurrency {
	case CurBTC:
		return "bitcoin:" + o.PayAddress + "?amount=" + formatUnits(o.PayAmount, 8, 0)
	case CurETH:
		return fmt.Sprintf("ethereum:%s@%d?value=%s", o.PayAddress, s.evmChainID, o.PayAmount.String())
	case CurUSDC:
		return fmt.Sprintf("ethereum:%s@%d/transfer?address=%s&uint256=%s", s.usdcToken, s.evmChainID, o.PayAddress, o.PayAmount.String())
	}
	return ""
}

// ---------------------------------------------------------------------------
// Admin
// ---------------------------------------------------------------------------

func (s *DeskServer) admin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if tok == "" || subtle.ConstantTimeCompare([]byte(tok), []byte(s.adminToken)) != 1 {
			deskErr(w, 401, "unauthorized")
			return
		}
		next(w, r)
	}
}

func (s *DeskServer) adminOrder(o *DeskOrder) map[string]interface{} {
	p := s.publicOrder(o)
	p["order_no"] = o.ID
	p["internal_status"] = o.Status
	p["dlt_txid"] = o.DLTTxID
	p["pay_txids"] = o.PayTxIDs
	p["needs_review"] = o.NeedsReview
	p["note"] = o.Note
	p["client_ip"] = o.ClientIP
	p["paid_at"] = o.PaidAt
	p["delivered_at"] = o.DeliveredAt
	p["completed_at"] = o.CompletedAt
	if o.ReceivedConfirmed.Sign() > 0 && o.ReceivedConfirmed.Cmp(o.PayAmount) < 0 {
		p["pro_rata_dlt"] = formatDLTShort(proRata(o.DLTAmount, o.ReceivedConfirmed, o.PayAmount))
	}
	return p
}

func (s *DeskServer) handleAdminSummary(w http.ResponseWriter, r *http.Request) {
	d := s.desk
	bal, balErr := d.treasury.GetBalance()
	pos, _ := d.Position()
	owed, _ := d.store.SumDLT(owedStatuses...)
	sold, _ := d.store.SumDLT(StDelivered, StCompleted)
	review, _ := d.store.ListAdmin("", true, 1000)

	sales, _ := d.store.SalesLog()
	var usd int64
	received := map[string]*big.Int{}
	for _, o := range sales {
		usd += o.USDMicro
		if received[o.PayCurrency] == nil {
			received[o.PayCurrency] = new(big.Int)
		}
		received[o.PayCurrency].Add(received[o.PayCurrency], o.ReceivedConfirmed)
	}
	recvOut := map[string]string{}
	for c, v := range received {
		recvOut[c] = formatUnits(v, currencyDecimals[c], 0)
	}
	out := map[string]interface{}{
		"paused":           d.Paused(),
		"treasury_address": ChecksummedDLTAddress(d.treasury.Address()),
		"ladder_position":  formatDLTShort(pos),
		"ladder_total":     formatDLTShort(d.cfg.Ladder.Total()),
		"dlt_owed":         formatDLTShort(owed),
		"dlt_delivered":    formatDLTShort(sold),
		"orders_delivered": len(sales),
		"revenue_usd":      formatUSD(usd),
		"received":         recvOut,
		"needs_review":     len(review),
	}
	if balErr == nil {
		out["treasury_balance"] = formatDLTShort(bal)
	} else {
		out["treasury_error"] = balErr.Error()
	}
	deskJSON(w, 200, out)
}

func (s *DeskServer) handleAdminOrders(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	orders, err := s.desk.store.ListAdmin(q.Get("status"), q.Get("review") == "1", limit)
	if err != nil {
		deskErr(w, 500, err.Error())
		return
	}
	out := make([]map[string]interface{}, 0, len(orders))
	for _, o := range orders {
		out = append(out, s.adminOrder(o))
	}
	deskJSON(w, 200, out)
}

func (s *DeskServer) handleAdminAction(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		deskErr(w, 400, "bad order number")
		return
	}
	var body struct {
		DLTAmount string `json:"dlt_amount"`
		Note      string `json:"note"`
	}
	json.NewDecoder(r.Body).Decode(&body)

	var o *DeskOrder
	switch r.PathValue("action") {
	case "retry":
		o, err = s.desk.Retry(id)
	case "approve":
		var amt int64
		if strings.TrimSpace(body.DLTAmount) != "" {
			if amt, err = parseDLT(body.DLTAmount); err != nil {
				deskErr(w, 400, "bad dlt_amount")
				return
			}
		}
		o, err = s.desk.Approve(id, amt)
	case "resolve":
		if strings.TrimSpace(body.Note) == "" {
			deskErr(w, 400, "add a note saying what you did (e.g. 'refunded 0.001 BTC, tx …')")
			return
		}
		o, err = s.desk.Resolve(id, body.Note)
	case "acknowledge":
		o, err = s.desk.Acknowledge(id)
	default:
		deskErr(w, 404, "unknown action")
		return
	}
	if err != nil {
		deskErr(w, 400, err.Error())
		return
	}
	deskJSON(w, 200, s.adminOrder(o))
}

func (s *DeskServer) handleAdminPause(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Paused bool `json:"paused"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		deskErr(w, 400, "bad body")
		return
	}
	if err := s.desk.SetPaused(body.Paused); err != nil {
		deskErr(w, 500, err.Error())
		return
	}
	deskJSON(w, 200, map[string]bool{"paused": body.Paused})
}

// handleSalesCSV exports completed sales for bookkeeping / taxes.
func (s *DeskServer) handleSalesCSV(w http.ResponseWriter, r *http.Request) {
	sales, err := s.desk.store.SalesLog()
	if err != nil {
		deskErr(w, 500, err.Error())
		return
	}
	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Disposition", `attachment; filename="dlt-desk-sales.csv"`)
	cw := csv.NewWriter(w)
	cw.Write([]string{"order_no", "paid_at_utc", "delivered_at_utc", "dlt_amount", "usd_total",
		"pay_currency", "quoted_amount", "received_amount", "usd_rate_at_quote", "pay_address", "pay_txids",
		"buyer_dlt_address", "dlt_txid", "status"})
	ts := func(t int64) string {
		if t == 0 {
			return ""
		}
		return time.Unix(t, 0).UTC().Format(time.RFC3339)
	}
	for _, o := range sales {
		dec := currencyDecimals[o.PayCurrency]
		cw.Write([]string{
			itoa(o.ID), ts(o.PaidAt), ts(o.DeliveredAt), formatDLTShort(o.DLTAmount), formatUSD(o.USDMicro),
			o.PayCurrency, formatUnits(o.PayAmount, dec, 0), formatUnits(o.ReceivedConfirmed, dec, 0),
			formatUSD(o.RateMicro), o.PayAddress, o.PayTxIDs, ChecksummedDLTAddress(o.DLTAddress), o.DLTTxID, o.Status,
		})
	}
	cw.Flush()
}

// ---------------------------------------------------------------------------
// Per-IP request limiter for quote creation (in-memory, fixed window).
// ---------------------------------------------------------------------------

type ipLimiter struct {
	mu     sync.Mutex
	max    int
	window time.Duration
	hits   map[string][]time.Time
}

func (l *ipLimiter) allow(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.hits == nil {
		l.hits = map[string][]time.Time{}
	}
	cutoff := time.Now().Add(-l.window)
	kept := l.hits[ip][:0]
	for _, t := range l.hits[ip] {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) >= l.max {
		l.hits[ip] = kept
		return false
	}
	l.hits[ip] = append(kept, time.Now())
	if len(l.hits) > 10000 { // crude memory bound
		for k, v := range l.hits {
			if len(v) == 0 || v[len(v)-1].Before(cutoff) {
				delete(l.hits, k)
			}
		}
	}
	return true
}
