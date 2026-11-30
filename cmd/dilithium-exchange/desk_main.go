package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/ethclient"
	bip39 "github.com/tyler-smith/go-bip39"
)

const deskUsage = `dilithium-exchange desk — sell DLT from a treasury wallet at a set price.

Buyers get a quote and a one-time BTC / ETH / USDC payment address. Once the
payment confirms, the desk sends DLT straight to their wallet. No accounts,
no stored customer balances.

Required:
  DESK_ADMIN_TOKEN env var (or -admin-token), at least 24 characters.
  A treasury DLT wallet directory (address + unencrypted private.pem).

Example:
  DESK_ADMIN_TOKEN=$(openssl rand -hex 24) \
  dilithium-exchange desk -dlt-wallet ~/.dilithium/desk-wallet -node http://localhost:8001

Flags:
`

func runDesk(args []string) {
	fs := flag.NewFlagSet("desk", flag.ExitOnError)
	fs.Usage = func() { fmt.Fprint(os.Stderr, deskUsage); fs.PrintDefaults() }

	var (
		dbPath      = fs.String("db", "desk.db", "SQLite database for desk orders")
		port        = fs.Int("port", 8083, "HTTP port")
		nodeURL     = fs.String("node", "http://localhost:8001", "Dilithium node API URL")
		walletDir   = fs.String("dlt-wallet", defaultDeskWalletDir(), "treasury DLT wallet directory")
		seedPath    = fs.String("seed", "desk_seed.txt", "BIP39 seed for payment addresses (created if missing — BACK IT UP)")
		ethRPC      = fs.String("eth-rpc", "https://ethereum-rpc.publicnode.com", "EVM RPC URL for ETH + USDC payments")
		usdcAddr    = fs.String("usdc-contract", "", "USDC contract on the -eth-rpc chain (defaults to mainnet USDC on chain 1)")
		btcAPI      = fs.String("btc-api", "https://mempool.space/api,https://blockstream.info/api", "Esplora API base URLs for BTC payments, comma-separated, tried in order")
		currencies  = fs.String("currencies", "BTC,ETH,USDC", "enabled payment currencies")
		ladderPath  = fs.String("ladder", "", "price ladder JSON file (default: 300k DLT, $0.05 → $0.12 in six steps)")
		minUSD      = fs.String("min-order-usd", "5", "minimum order, USD")
		maxUSD      = fs.String("max-order-usd", "100", "maximum order, USD")
		addrDayUSD  = fs.String("max-address-daily-usd", "300", "maximum per DLT address per 24h, USD")
		dayUSD      = fs.String("max-daily-usd", "2000", "maximum for the whole desk per 24h, USD")
		quoteMin    = fs.Int("quote-minutes", 30, "how long a quote's price is held")
		btcConf     = fs.Int64("btc-confirms", 2, "BTC confirmations before delivering")
		ethConf     = fs.Int64("eth-confirms", 12, "ETH/USDC confirmations before delivering")
		dltFee      = fs.Int64("dlt-fee", DefaultFee, "DLT network fee per delivery, base units")
		adminToken  = fs.String("admin-token", "", "admin API token (prefer DESK_ADMIN_TOKEN env var)")
		trustProxy  = fs.Bool("trust-proxy", false, "use X-Forwarded-For for client IPs (only behind your own reverse proxy)")
		pollSeconds = fs.Int("poll-seconds", 20, "how often to check payments")
	)
	fs.Parse(args)

	token := *adminToken
	if token == "" {
		token = os.Getenv("DESK_ADMIN_TOKEN")
	}
	if len(token) < 24 {
		fatalf("set DESK_ADMIN_TOKEN (or -admin-token) to a random string of at least 24 characters, e.g. $(openssl rand -hex 24)")
	}

	cfg := DefaultDeskConfig()
	if *ladderPath != "" {
		l, err := LoadLadder(*ladderPath)
		if err != nil {
			fatalf("ladder: %v", err)
		}
		cfg.Ladder = l
	}
	mustUSD := func(name, v string) int64 {
		m, err := parseUSD(v)
		if err != nil || m <= 0 {
			fatalf("-%s: bad USD amount %q", name, v)
		}
		return m
	}
	cfg.MinOrderUSD = mustUSD("min-order-usd", *minUSD)
	cfg.MaxOrderUSD = mustUSD("max-order-usd", *maxUSD)
	cfg.MaxAddressDailyUSD = mustUSD("max-address-daily-usd", *addrDayUSD)
	cfg.MaxDailyUSD = mustUSD("max-daily-usd", *dayUSD)
	cfg.QuoteTTL = time.Duration(*quoteMin) * time.Minute
	cfg.DLTFee = *dltFee
	cfg.Confirmations = map[string]int64{CurBTC: *btcConf, CurETH: *ethConf, CurUSDC: *ethConf}
	cfg.Currencies = nil
	for _, c := range strings.Split(*currencies, ",") {
		c = strings.ToUpper(strings.TrimSpace(c))
		if _, ok := currencyDecimals[c]; !ok {
			fatalf("-currencies: unknown currency %q (use BTC, ETH, USDC)", c)
		}
		cfg.Currencies = append(cfg.Currencies, c)
	}

	fmt.Printf("=== Dilithium Buy Desk (exchange v%s) ===\n", version)

	mnemonic, created, err := loadOrCreateDeskSeed(*seedPath)
	if err != nil {
		fatalf("seed: %v", err)
	}
	if created {
		fmt.Printf("[init] *** NEW PAYMENT SEED CREATED at %s ***\n", *seedPath)
		fmt.Printf("[init] *** Every BTC/ETH/USDC payment lands on addresses from this seed. ***\n")
		fmt.Printf("[init] *** Back it up somewhere offline NOW. Losing it loses the money. ***\n")
	}
	deriver, err := NewAddressDeriver(mnemonic)
	if err != nil {
		fatalf("seed: %v", err)
	}

	treasury, err := NewDLTWallet(*walletDir, *nodeURL)
	if err != nil {
		fatalf("treasury wallet (%s): %v", *walletDir, err)
	}

	store, err := OpenDeskStore(*dbPath)
	if err != nil {
		fatalf("database: %v", err)
	}
	defer store.Close()

	httpClient := &http.Client{Timeout: 15 * time.Second}
	checkers := map[string]PaymentChecker{}
	var chainID int64
	usdc := ""
	for _, c := range cfg.Currencies {
		switch c {
		case CurBTC:
			checkers[c] = &BTCChecker{APIBases: strings.Split(*btcAPI, ","), Confirmations: *btcConf, Client: httpClient}
		case CurETH, CurUSDC:
			if chainID == 0 {
				client, err := ethclient.Dial(*ethRPC)
				if err != nil {
					fatalf("EVM RPC: %v", err)
				}
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				id, err := client.ChainID(ctx)
				cancel()
				if err != nil {
					fatalf("EVM RPC %s: can't read chain ID: %v", *ethRPC, err)
				}
				chainID = id.Int64()
				checkers[CurETH] = &EVMChecker{Client: client, Confirmations: *ethConf}
				usdc = *usdcAddr
				if usdc == "" {
					if chainID != 1 {
						fatalf("chain %d: pass -usdc-contract for this chain's USDC address", chainID)
					}
					usdc = MainnetUSDC
				}
				if !common.IsHexAddress(usdc) {
					fatalf("-usdc-contract: not an address")
				}
				checkers[CurUSDC] = &EVMChecker{Client: client, Token: usdc, Confirmations: *ethConf}
			}
		}
	}
	// Drop checkers for currencies that weren't enabled.
	for c := range checkers {
		enabled := false
		for _, e := range cfg.Currencies {
			enabled = enabled || e == c
		}
		if !enabled {
			delete(checkers, c)
		}
	}

	desk := NewDesk(cfg, store, treasury, deriver, checkers, &CoinbaseRates{Client: httpClient})
	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", *port),
		Handler:           NewDeskServer(desk, token, *trustProxy, usdc, chainID).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
	}

	bal, balErr := treasury.GetBalance()
	pos, _ := desk.Position()
	fmt.Printf("  Treasury:     %s\n", ChecksummedDLTAddress(treasury.Address()))
	if balErr != nil {
		fmt.Printf("  Balance:      unknown (%v)\n", balErr)
	} else {
		fmt.Printf("  Balance:      %s DLT\n", formatDLTShort(bal))
	}
	price, _, _ := cfg.Ladder.PriceAt(pos)
	fmt.Printf("  On sale:      %s of %s DLT sold, current price $%s\n", formatDLTShort(pos), formatDLTShort(cfg.Ladder.Total()), formatUSD(price))
	fmt.Printf("  Limits:       $%s–$%s per order, $%s per address/day, $%s desk/day\n",
		formatUSD(cfg.MinOrderUSD), formatUSD(cfg.MaxOrderUSD), formatUSD(cfg.MaxAddressDailyUSD), formatUSD(cfg.MaxDailyUSD))
	fmt.Printf("  Pay with:     %s", strings.Join(cfg.Currencies, ", "))
	if chainID != 0 {
		fmt.Printf("  (EVM: %s)", networkName(CurETH, chainID))
	}
	fmt.Println()
	fmt.Printf("  Buy page:     http://localhost:%d/\n", *port)
	fmt.Printf("  Admin:        http://localhost:%d/admin\n", *port)
	if desk.Paused() {
		fmt.Printf("  NOTE: desk is PAUSED (unpause from the admin page)\n")
	}
	if balErr == nil && bal < cfg.Ladder.Total()-pos {
		fmt.Printf("  NOTE: treasury holds less DLT than the ladder offers; quotes stop when it runs low.\n")
	}
	fmt.Println()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go desk.Run(ctx, time.Duration(*pollSeconds)*time.Second)
	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			fatalf("http: %v", err)
		}
	}()
	<-ctx.Done()
	fmt.Println("\n[shutdown] stopping desk...")
	sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	srv.Shutdown(sctx)
	desk.deliverMu.Lock() // wait for any in-flight DLT send to finish recording
	desk.deliverMu.Unlock()
}

// loadOrCreateDeskSeed never prints the words; the operator backs up the file.
func loadOrCreateDeskSeed(path string) (mnemonic string, created bool, err error) {
	data, err := os.ReadFile(path)
	if err == nil {
		m := strings.Join(strings.Fields(string(data)), " ")
		if !bip39.IsMnemonicValid(m) {
			return "", false, fmt.Errorf("%s does not contain a valid BIP39 seed phrase", path)
		}
		return m, false, nil
	}
	if !os.IsNotExist(err) {
		return "", false, err
	}
	entropy, err := bip39.NewEntropy(256)
	if err != nil {
		return "", false, err
	}
	m, err := bip39.NewMnemonic(entropy)
	if err != nil {
		return "", false, err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return "", false, err
	}
	defer f.Close()
	if _, err := f.WriteString(m + "\n"); err != nil {
		return "", false, err
	}
	return m, true, f.Sync()
}

func defaultDeskWalletDir() string {
	home, _ := os.UserHomeDir()
	return home + "/.dilithium/desk-wallet"
}
