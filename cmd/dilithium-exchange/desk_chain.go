package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/btcsuite/btcd/btcec/v2"
	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/chaincfg"
	ethereum "github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
	bip32 "github.com/tyler-smith/go-bip32"
	bip39 "github.com/tyler-smith/go-bip39"
)

// Pay-with currencies and their smallest-unit decimals.
const (
	CurBTC  = "BTC"
	CurETH  = "ETH"
	CurUSDC = "USDC"
)

var currencyDecimals = map[string]int{CurBTC: 8, CurETH: 18, CurUSDC: 6}

// MainnetUSDC is Circle's USDC contract on Ethereum mainnet.
const MainnetUSDC = "0xA0b86991c6218b36c1d19D4a2e9Eb0cE3606eB48"

// ---------------------------------------------------------------------------
// Payment addresses: one fresh address per order, from the desk's own seed.
// BTC: BIP84 native segwit m/84'/0'/0'/0/i (bc1q…), ETH/USDC: m/44'/60'/0'/0/i.
// Both are standard paths, so the seed can be restored in Sparrow / MetaMask.
// ---------------------------------------------------------------------------

type AddressDeriver struct {
	master *bip32.Key
}

func NewAddressDeriver(mnemonic string) (*AddressDeriver, error) {
	if !bip39.IsMnemonicValid(mnemonic) {
		return nil, fmt.Errorf("invalid seed phrase")
	}
	m, err := bip32.NewMasterKey(bip39.NewSeed(mnemonic, ""))
	if err != nil {
		return nil, err
	}
	return &AddressDeriver{master: m}, nil
}

func (d *AddressDeriver) derive(purpose, coin, index uint32) (*bip32.Key, error) {
	const h = bip32.FirstHardenedChild
	k := d.master
	for _, c := range []uint32{h + purpose, h + coin, h + 0, 0, index} {
		var err error
		if k, err = k.NewChildKey(c); err != nil {
			return nil, err
		}
	}
	return k, nil
}

// Address returns the payment address for currency at HD index.
func (d *AddressDeriver) Address(currency string, index int64) (string, error) {
	if index < 0 || index >= int64(bip32.FirstHardenedChild) {
		return "", fmt.Errorf("index out of range")
	}
	switch currency {
	case CurBTC:
		k, err := d.derive(84, 0, uint32(index))
		if err != nil {
			return "", err
		}
		pub, err := btcec.ParsePubKey(k.PublicKey().Key)
		if err != nil {
			return "", err
		}
		a, err := btcutil.NewAddressWitnessPubKeyHash(btcutil.Hash160(pub.SerializeCompressed()), &chaincfg.MainNetParams)
		if err != nil {
			return "", err
		}
		return a.EncodeAddress(), nil
	case CurETH, CurUSDC:
		k, err := d.derive(44, 60, uint32(index))
		if err != nil {
			return "", err
		}
		priv, err := crypto.ToECDSA(k.Key)
		if err != nil {
			return "", err
		}
		return crypto.PubkeyToAddress(priv.PublicKey).Hex(), nil // EIP-55 checksummed
	}
	return "", fmt.Errorf("unsupported currency %s", currency)
}

// ---------------------------------------------------------------------------
// Payment checking
// ---------------------------------------------------------------------------

// PaymentStatus is what a payment address has received, in smallest units.
type PaymentStatus struct {
	Seen      *big.Int // everything received, including unconfirmed
	Confirmed *big.Int // received with enough confirmations
	TxIDs     []string // known payment transaction IDs (BTC only)
}

// PaymentChecker reports what an address has received.
type PaymentChecker interface {
	Check(ctx context.Context, address string) (*PaymentStatus, error)
}

// BTCChecker uses Esplora APIs (mempool.space, then blockstream.info by
// default). Each check uses one provider; on failure it falls back to the next.
type BTCChecker struct {
	APIBases      []string
	Confirmations int64
	Client        *http.Client
}

func (c *BTCChecker) Check(ctx context.Context, address string) (*PaymentStatus, error) {
	var lastErr error
	for _, base := range c.APIBases {
		st, err := c.checkWith(ctx, strings.TrimRight(base, "/"), address)
		if err == nil {
			return st, nil
		}
		lastErr = err
		if ctx.Err() != nil {
			break
		}
	}
	return nil, lastErr
}

func (c *BTCChecker) get(ctx context.Context, base, path string, out interface{}) error {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", base+path, nil)
	resp, err := c.Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode != 200 {
		return fmt.Errorf("esplora %s: HTTP %d", path, resp.StatusCode)
	}
	if s, ok := out.(*string); ok {
		*s = strings.TrimSpace(string(body))
		return nil
	}
	return json.Unmarshal(body, out)
}

func (c *BTCChecker) checkWith(ctx context.Context, base, address string) (*PaymentStatus, error) {
	var tipStr string
	if err := c.get(ctx, base, "/blocks/tip/height", &tipStr); err != nil {
		return nil, err
	}
	var tip int64
	if _, err := fmt.Sscanf(tipStr, "%d", &tip); err != nil {
		return nil, fmt.Errorf("bad tip height %q", tipStr)
	}
	var txs []struct {
		TxID string `json:"txid"`
		Vout []struct {
			Address string `json:"scriptpubkey_address"`
			Value   int64  `json:"value"`
		} `json:"vout"`
		Status struct {
			Confirmed   bool  `json:"confirmed"`
			BlockHeight int64 `json:"block_height"`
		} `json:"status"`
	}
	if err := c.get(ctx, base, "/address/"+address+"/txs", &txs); err != nil {
		return nil, err
	}
	st := &PaymentStatus{Seen: new(big.Int), Confirmed: new(big.Int)}
	for _, tx := range txs {
		var paid int64
		for _, o := range tx.Vout {
			if o.Address == address {
				paid += o.Value
			}
		}
		if paid == 0 {
			continue
		}
		st.TxIDs = append(st.TxIDs, tx.TxID)
		st.Seen.Add(st.Seen, big.NewInt(paid))
		if tx.Status.Confirmed && tip-tx.Status.BlockHeight+1 >= c.Confirmations {
			st.Confirmed.Add(st.Confirmed, big.NewInt(paid))
		}
	}
	return st, nil
}

// EVMChecker reads ETH or ERC-20 (USDC) balances. "Confirmed" is the balance
// as of Confirmations-1 blocks behind the tip. Each order has a fresh address
// the desk never spends from, so balance == amount received.
type EVMChecker struct {
	Client        *ethclient.Client
	Token         string // empty for native ETH, else ERC-20 contract address
	Confirmations int64
}

func (c *EVMChecker) balance(ctx context.Context, addr common.Address, block *big.Int) (*big.Int, error) {
	if c.Token == "" {
		return c.Client.BalanceAt(ctx, addr, block)
	}
	// balanceOf(address) selector 0x70a08231
	data := append(common.FromHex("0x70a08231"), common.LeftPadBytes(addr.Bytes(), 32)...)
	token := common.HexToAddress(c.Token)
	out, err := c.Client.CallContract(ctx, ethereum.CallMsg{To: &token, Data: data}, block)
	if err != nil {
		return nil, err
	}
	if len(out) < 32 {
		return nil, fmt.Errorf("bad balanceOf response")
	}
	return new(big.Int).SetBytes(out[:32]), nil
}

func (c *EVMChecker) Check(ctx context.Context, address string) (*PaymentStatus, error) {
	if !common.IsHexAddress(address) {
		return nil, fmt.Errorf("bad address %s", address)
	}
	addr := common.HexToAddress(address)
	tip, err := c.Client.BlockNumber(ctx)
	if err != nil {
		return nil, err
	}
	seen, err := c.balance(ctx, addr, new(big.Int).SetUint64(tip))
	if err != nil {
		return nil, err
	}
	confBlock := int64(tip) - (c.Confirmations - 1)
	if confBlock < 0 {
		confBlock = 0
	}
	confirmed, err := c.balance(ctx, addr, big.NewInt(confBlock))
	if err != nil {
		return nil, err
	}
	return &PaymentStatus{Seen: seen, Confirmed: confirmed}, nil
}

// ---------------------------------------------------------------------------
// USD prices
// ---------------------------------------------------------------------------

// RateSource returns µUSD per whole coin.
type RateSource interface {
	Rate(ctx context.Context, currency string) (int64, error)
}

// CoinbaseRates reads public spot prices, cached for a minute.
type CoinbaseRates struct {
	Client *http.Client
	mu     sync.Mutex
	cache  map[string]cachedRate
}

type cachedRate struct {
	micro int64
	at    time.Time
}

func (r *CoinbaseRates) Rate(ctx context.Context, currency string) (int64, error) {
	if currency == CurUSDC {
		return microUSD, nil // treated as exactly $1
	}
	r.mu.Lock()
	if c, ok := r.cache[currency]; ok && time.Since(c.at) < time.Minute {
		r.mu.Unlock()
		return c.micro, nil
	}
	r.mu.Unlock()

	req, _ := http.NewRequestWithContext(ctx, "GET", "https://api.coinbase.com/v2/prices/"+currency+"-USD/spot", nil)
	resp, err := r.Client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("price feed: %w", err)
	}
	defer resp.Body.Close()
	var body struct {
		Data struct {
			Amount string `json:"amount"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil || resp.StatusCode != 200 {
		return 0, fmt.Errorf("price feed: HTTP %d", resp.StatusCode)
	}
	micro, err := parseUSD(body.Data.Amount)
	if err != nil {
		// Coinbase may return more than 6 decimals; truncate.
		whole, frac, _ := strings.Cut(body.Data.Amount, ".")
		if len(frac) > 6 {
			frac = frac[:6]
		}
		micro, err = parseUSD(whole + "." + frac)
		if err != nil {
			return 0, fmt.Errorf("price feed: bad amount %q", body.Data.Amount)
		}
	}
	if micro <= 0 {
		return 0, fmt.Errorf("price feed: non-positive price")
	}
	r.mu.Lock()
	if r.cache == nil {
		r.cache = map[string]cachedRate{}
	}
	r.cache[currency] = cachedRate{micro: micro, at: time.Now()}
	r.mu.Unlock()
	return micro, nil
}

// cryptoAmountFor converts a µUSD total into the smallest unit of currency at
// rate µUSD/coin, rounded up (ETH rounded up to 6 decimals for readability).
func cryptoAmountFor(currency string, usdMicro, rateMicro int64) *big.Int {
	dec := currencyDecimals[currency]
	unit := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(dec)), nil)
	num := new(big.Int).Mul(big.NewInt(usdMicro), unit)
	r := new(big.Int).Add(num, big.NewInt(rateMicro-1))
	r.Quo(r, big.NewInt(rateMicro))
	if currency == CurETH {
		step := big.NewInt(1_000_000_000_000) // 1e12 wei = 0.000001 ETH
		rem := new(big.Int).Mod(r, step)
		if rem.Sign() > 0 {
			r.Add(r, new(big.Int).Sub(step, rem))
		}
	}
	return r
}

// ---------------------------------------------------------------------------
// DLT treasury (implemented by *DLTWallet)
// ---------------------------------------------------------------------------

type Treasury interface {
	Address() string
	GetBalance() (int64, error)
	SignDLT(to string, amount, fee int64) (*SignedDLTTx, error)
	SubmitDLT(tx *SignedDLTTx) error
	TxState(txID string) (DLTTxState, error)
}
