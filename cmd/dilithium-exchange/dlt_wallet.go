package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/cloudflare/circl/sign/dilithium/mode3"
)

const (
	DLTUnit    int64 = 100_000_000
	DefaultFee int64 = 10_000 // 0.0001 DLT
)

// DLTWallet holds the exchange's Dilithium hot wallet.
type DLTWallet struct {
	address    string
	privateKey *mode3.PrivateKey
	publicKey  *mode3.PublicKey
	nodeURL    string
	httpClient *http.Client

	// Dilithium signing here is deterministic and the node dedupes by signature,
	// so two identical sends in the same second would collapse into one tx.
	// Timestamps are therefore forced to be strictly increasing.
	tsMu   sync.Mutex
	lastTS int64
}

// NewDLTWallet loads the exchange's DLT wallet from walletDir.
func NewDLTWallet(walletDir, nodeURL string) (*DLTWallet, error) {
	// Load address
	addrData, err := os.ReadFile(filepath.Join(walletDir, "address"))
	if err != nil {
		return nil, fmt.Errorf("read address: %w", err)
	}
	address := strings.TrimSpace(string(addrData))

	// Load private key (unencrypted only for exchange hot wallet)
	keyData, err := os.ReadFile(filepath.Join(walletDir, "private.pem"))
	if err != nil {
		return nil, fmt.Errorf("read private key: %w", err)
	}
	block, _ := pem.Decode(keyData)
	if block == nil {
		return nil, fmt.Errorf("invalid PEM in private key file")
	}
	if block.Type == "DILITHIUM ENCRYPTED PRIVATE KEY" {
		return nil, fmt.Errorf("exchange wallet must be unencrypted (remove passphrase first)")
	}

	var sk mode3.PrivateKey
	if err := sk.UnmarshalBinary(block.Bytes); err != nil {
		return nil, fmt.Errorf("parse private key: %w", err)
	}

	pk := sk.Public().(*mode3.PublicKey)
	return &DLTWallet{
		address:    address,
		privateKey: &sk,
		publicKey:  pk,
		nodeURL:    strings.TrimRight(nodeURL, "/"),
		httpClient: &http.Client{Timeout: 20 * time.Second},
	}, nil
}

func (w *DLTWallet) Address() string { return w.address }

// GetBalance returns the exchange DLT wallet balance in base units.
func (w *DLTWallet) GetBalance() (int64, error) {
	info, err := w.GetAddressInfo(w.address)
	if err != nil {
		return 0, err
	}
	return info.Balance, nil
}

type dltAddrInfo struct {
	Balance          int64       `json:"balance"`
	TotalReceived    int64       `json:"total_received"`
	TotalSent        int64       `json:"total_sent"`
	TransactionCount int         `json:"transaction_count"`
	Transactions     []DLTTxInfo `json:"transactions"`
}

// DLTTxInfo is a transaction from the node's /explorer/address response.
type DLTTxInfo struct {
	Signature  string `json:"signature"`
	From       string `json:"from"`
	To         string `json:"to"`
	Amount     int64  `json:"amount"`
	Fee        int64  `json:"fee"`
	Timestamp  int64  `json:"timestamp"`
	BlockIndex int64  `json:"block_index"`
}

type nodeResponse struct {
	Success bool            `json:"success"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

// GetAddressInfo fetches address info from the Dilithium node.
func (w *DLTWallet) GetAddressInfo(addr string) (*dltAddrInfo, error) {
	resp, err := w.httpClient.Get(w.nodeURL + "/explorer/address?addr=" + addr)
	if err != nil {
		return nil, fmt.Errorf("node request: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	var nr nodeResponse
	if err := json.Unmarshal(body, &nr); err != nil {
		return nil, fmt.Errorf("parse response: %w", err)
	}
	if !nr.Success {
		return nil, fmt.Errorf("node error: %s", nr.Message)
	}

	var info dltAddrInfo
	if err := json.Unmarshal(nr.Data, &info); err != nil {
		return nil, fmt.Errorf("parse address data: %w", err)
	}
	return &info, nil
}

// SignedDLTTx is a signed transaction ready to submit. ID is its signature,
// which the node uses as the transaction ID.
type SignedDLTTx struct {
	ID      string
	payload []byte
}

// nextTimestamp returns a unix timestamp strictly greater than the last one used.
func (w *DLTWallet) nextTimestamp() int64 {
	w.tsMu.Lock()
	defer w.tsMu.Unlock()
	ts := time.Now().Unix()
	if ts <= w.lastTS {
		ts = w.lastTS + 1
	}
	w.lastTS = ts
	return ts
}

// SignDLT builds and signs a transfer without submitting it, so callers can
// record the transaction ID before broadcasting.
func (w *DLTWallet) SignDLT(toAddr string, amount, fee int64) (*SignedDLTTx, error) {
	to, err := NormalizeDLTAddress(toAddr)
	if err != nil {
		return nil, err
	}
	if amount <= 0 {
		return nil, fmt.Errorf("amount must be positive")
	}
	if fee <= 0 {
		fee = DefaultFee
	}
	timestamp := w.nextTimestamp()

	// Signing data matches Transaction.Sign in the node (no data field).
	txData := fmt.Sprintf("dilithium-mainnet:%s%s%d%d%d", w.address, to, amount, fee, timestamp)

	sig := make([]byte, mode3.SignatureSize)
	mode3.SignTo(w.privateKey, []byte(txData), sig)
	sigHex := hex.EncodeToString(sig)

	pubBytes, _ := w.publicKey.MarshalBinary()
	payload, _ := json.Marshal(map[string]interface{}{
		"from":       w.address,
		"to":         to,
		"amount":     amount,
		"fee":        fee,
		"timestamp":  timestamp,
		"signature":  sigHex,
		"public_key": hex.EncodeToString(pubBytes),
	})
	return &SignedDLTTx{ID: sigHex, payload: payload}, nil
}

// SubmitDLT posts a signed transaction to the node.
func (w *DLTWallet) SubmitDLT(tx *SignedDLTTx) error {
	resp, err := w.httpClient.Post(w.nodeURL+"/transaction", "application/json", bytes.NewReader(tx.payload))
	if err != nil {
		return fmt.Errorf("submit transaction: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	var nr nodeResponse
	if err := json.Unmarshal(body, &nr); err != nil {
		return fmt.Errorf("unreadable node response (HTTP %d)", resp.StatusCode)
	}
	if !nr.Success {
		return fmt.Errorf("node rejected tx: %s", nr.Message)
	}
	return nil
}

// SendDLT signs and submits a DLT transaction to the node.
// Returns the hex-encoded signature (used as tx ID).
func (w *DLTWallet) SendDLT(toAddr string, amount, fee int64) (string, error) {
	tx, err := w.SignDLT(toAddr, amount, fee)
	if err != nil {
		return "", err
	}
	if err := w.SubmitDLT(tx); err != nil {
		return "", err
	}
	return tx.ID, nil
}

// DLTTxState is where a transaction is according to the node.
type DLTTxState int

const (
	DLTTxUnknown   DLTTxState = iota // node has never heard of it (or dropped it)
	DLTTxInMempool                   // accepted, not yet mined
	DLTTxMined                       // included in a block
)

// TxState asks the node whether a transaction (by signature) is pending or mined.
func (w *DLTWallet) TxState(txID string) (DLTTxState, error) {
	resp, err := w.httpClient.Get(w.nodeURL + "/explorer/tx?hash=" + txID)
	if err != nil {
		return DLTTxUnknown, fmt.Errorf("node request: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return DLTTxUnknown, nil
	}
	body, _ := io.ReadAll(resp.Body)
	var nr nodeResponse
	if err := json.Unmarshal(body, &nr); err != nil {
		return DLTTxUnknown, fmt.Errorf("unreadable node response (HTTP %d)", resp.StatusCode)
	}
	if !nr.Success {
		if resp.StatusCode >= 500 {
			return DLTTxUnknown, fmt.Errorf("node error: %s", nr.Message)
		}
		return DLTTxUnknown, nil
	}
	var data struct {
		Confirmed bool `json:"confirmed"`
	}
	json.Unmarshal(nr.Data, &data)
	if data.Confirmed {
		return DLTTxMined, nil
	}
	return DLTTxInMempool, nil
}

// NormalizeDLTAddress accepts a raw 40-char hex address or the dlt1-prefixed
// 48-char checksummed form, and returns the raw lowercase hex address.
func NormalizeDLTAddress(addr string) (string, error) {
	addr = strings.TrimSpace(addr)
	lower := strings.ToLower(addr)
	if len(lower) == 48 && strings.HasPrefix(lower, "dlt1") {
		raw, sum := lower[4:44], lower[44:48]
		if !IsValidDLTAddress(raw) {
			return "", fmt.Errorf("invalid DLT address")
		}
		h := sha256.Sum256([]byte("dlt1" + raw))
		if hex.EncodeToString(h[:])[:4] != sum {
			return "", fmt.Errorf("DLT address checksum doesn't match — check for a typo")
		}
		return raw, nil
	}
	if IsValidDLTAddress(lower) {
		return lower, nil
	}
	return "", fmt.Errorf("invalid DLT address (expected dlt1… or 40 hex characters)")
}

// ChecksummedDLTAddress renders a raw address in dlt1 form.
func ChecksummedDLTAddress(raw string) string {
	h := sha256.Sum256([]byte("dlt1" + raw))
	return "dlt1" + raw + hex.EncodeToString(h[:])[:4]
}

// FormatDLT converts base units to human-readable string.
func FormatDLT(amount int64) string {
	whole := amount / DLTUnit
	frac := amount % DLTUnit
	if frac < 0 {
		frac = -frac
	}
	return fmt.Sprintf("%d.%08d", whole, frac)
}

// VerifyDLTOwnership checks that a Dilithium signature over a challenge was made
// by the private key corresponding to dltAddr. This proves ownership.
//
// challenge format: "link-dlt:{dltAddr}:{ethAddr}:{nonce}"
// The user signs this with: dilithium-cli tx sign --to exchange-addr --amount 0
// (or we provide a dedicated signing UI in the wallet app)
func VerifyDLTOwnership(dltAddr, challenge, sigHex, pubKeyHex string) (bool, error) {
	sigBytes, err := hex.DecodeString(sigHex)
	if err != nil {
		return false, fmt.Errorf("decode signature: %w", err)
	}
	pubKeyBytes, err := hex.DecodeString(pubKeyHex)
	if err != nil {
		return false, fmt.Errorf("decode public key: %w", err)
	}

	var pk mode3.PublicKey
	if err := pk.UnmarshalBinary(pubKeyBytes); err != nil {
		return false, fmt.Errorf("parse public key: %w", err)
	}

	// Verify the public key matches the claimed DLT address
	hash := sha256.Sum256(pubKeyBytes)
	derivedAddr := hex.EncodeToString(hash[:])[:40]
	if !strings.EqualFold(derivedAddr, dltAddr) {
		return false, fmt.Errorf("public key does not match DLT address")
	}

	// Verify the signature
	valid := mode3.Verify(&pk, []byte(challenge), sigBytes)
	return valid, nil
}
