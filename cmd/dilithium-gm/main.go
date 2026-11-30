package main

import (
	"bytes"
	cryptorand "crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/cloudflare/circl/sign/dilithium/mode3"
)

// GMWallet holds the GM's keypair and can send DLT rewards.
type GMWallet struct {
	sk      *mode3.PrivateKey
	pk      mode3.PublicKey
	address string
	nodeURL string
}

func (w *GMWallet) Address() string { return w.address }

func (w *GMWallet) SendDLT(to string, amount int64) error {
	timestamp := time.Now().Unix()
	txData := fmt.Sprintf("dilithium-mainnet:%s%s%d%d%d", w.address, to, amount, RewardFee, timestamp)

	sig := make([]byte, mode3.SignatureSize)
	mode3.SignTo(w.sk, []byte(txData), sig)

	pubKeyBytes, _ := w.pk.MarshalBinary()
	payload := map[string]interface{}{
		"from":       w.address,
		"to":         to,
		"amount":     amount,
		"fee":        RewardFee,
		"timestamp":  timestamp,
		"signature":  hex.EncodeToString(sig),
		"public_key": hex.EncodeToString(pubKeyBytes),
	}
	body, _ := json.Marshal(payload)
	resp, err := http.Post(w.nodeURL+"/transaction", "application/json", bytes.NewBuffer(body))
	if err != nil {
		return err
	}
	resp.Body.Close()
	return nil
}

func loadOrGenerateGMKeys(dataDir, nodeURL string) *GMWallet {
	os.MkdirAll(dataDir, 0700)
	keyPath := filepath.Join(dataDir, "private.pem")
	addrPath := filepath.Join(dataDir, "address")

	if data, err := os.ReadFile(keyPath); err == nil {
		block, _ := pem.Decode(data)
		if block != nil {
			var sk mode3.PrivateKey
			if err := sk.UnmarshalBinary(block.Bytes); err == nil {
				pk := sk.Public().(*mode3.PublicKey)
				addrBytes, _ := os.ReadFile(addrPath)
				return &GMWallet{
					sk:      &sk,
					pk:      *pk,
					address: strings.TrimSpace(string(addrBytes)),
					nodeURL: nodeURL,
				}
			}
		}
	}

	fmt.Println("[GM] Generating new GM keypair...")
	pk, sk, err := mode3.GenerateKey(cryptorand.Reader)
	if err != nil {
		fmt.Printf("[GM] FATAL: %v\n", err)
		os.Exit(1)
	}

	pubKeyBytes, _ := pk.MarshalBinary()
	hash := sha256.Sum256(pubKeyBytes)
	rawHex := hex.EncodeToString(hash[:])[:40]
	checksumHash := sha256.Sum256([]byte("dlt1" + rawHex))
	address := "dlt1" + rawHex + hex.EncodeToString(checksumHash[:])[:4]

	privKeyBytes, _ := sk.MarshalBinary()
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "DILITHIUM PRIVATE KEY", Bytes: privKeyBytes})
	os.WriteFile(keyPath, keyPEM, 0600)
	os.WriteFile(addrPath, []byte(address), 0644)

	fmt.Printf("[GM] New keypair saved. Address: %s\n", address)
	return &GMWallet{sk: sk, pk: *pk, address: address, nodeURL: nodeURL}
}

func fetchTransactions(nodeURL, addr string) []Transaction {
	resp, err := http.Get(nodeURL + "/explorer/address?addr=" + addr)
	if err != nil {
		fmt.Printf("[WATCHER] Node unreachable: %v\n", err)
		return nil
	}
	defer resp.Body.Close()

	var apiResp struct {
		Success bool `json:"success"`
		Data    struct {
			Transactions []Transaction `json:"transactions"`
		} `json:"data"`
	}
	json.NewDecoder(resp.Body).Decode(&apiResp)
	return apiResp.Data.Transactions
}

func main() {
	port := flag.Int("port", 8083, "HTTP API port")
	nodeURL := flag.String("node", "http://localhost:8001", "DLT node URL")
	dbPath := flag.String("db", "", "SQLite database path (default: ~/.dilithium/gm/game.db)")
	pollInterval := flag.Duration("poll", 10*time.Second, "Transaction poll interval")
	testMode := flag.Bool("test-mode", false, "Enable test mode: accept commands via HTTP without real DLT payments")
	flag.Parse()

	home, _ := os.UserHomeDir()
	gmDataDir := filepath.Join(home, ".dilithium", "gm")

	if *dbPath == "" {
		*dbPath = filepath.Join(gmDataDir, "game.db")
	}
	os.MkdirAll(filepath.Dir(*dbPath), 0700)

	db, err := NewDatabase(*dbPath)
	if err != nil {
		fmt.Printf("[GM] FATAL: Could not open database: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("[GM] Database: %s\n", *dbPath)

	gm := loadOrGenerateGMKeys(gmDataDir, *nodeURL)
	fmt.Printf("[GM] Address : %s\n", gm.Address())
	fmt.Println("[GM] Fund this address to enable combat rewards and epoch payouts.")

	// Initialize epoch if needed.
	CheckAndRunEpoch(db, gm)

	// Start HTTP server.
	srv := NewServer(db, gm.Address(), *port, *testMode)
	go srv.Start()

	// Transaction watcher loop.
	ticker := time.NewTicker(*pollInterval)
	epochTicker := time.NewTicker(1 * time.Hour)
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)

	fmt.Printf("[GM] Watching for FRONTIER: transactions (poll every %s)...\n", *pollInterval)

	for {
		select {
		case <-ticker.C:
			txs := fetchTransactions(*nodeURL, gm.Address())
			for _, tx := range txs {
				if strings.HasPrefix(tx.Data, "FRONTIER:") {
					ProcessTransaction(tx, db, gm)
				}
			}

		case <-epochTicker.C:
			CheckAndRunEpoch(db, gm)

		case <-stop:
			fmt.Println("[GM] Shutting down...")
			ticker.Stop()
			epochTicker.Stop()
			return
		}
	}
}
