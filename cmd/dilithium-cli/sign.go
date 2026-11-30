package main

import (
	"encoding/hex"
	"encoding/pem"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/cloudflare/circl/sign/dilithium/mode3"
)

// cmdSignMessage signs an arbitrary message with the wallet's private key.
// Output is two lines: Signature: <hex> and PublicKey: <hex>
// Used for: exchange login, link-dlt, or any off-chain proof of ownership.
func cmdSignMessage(args []string) {
	fs := flag.NewFlagSet("sign-message", flag.ExitOnError)
	walletDir := fs.String("wallet", DefaultWalletDir, "Wallet directory")
	message := fs.String("message", "", "Message to sign (required)")
	fs.Parse(args)

	if *message == "" {
		fmt.Println("Error: --message is required")
		fmt.Println()
		fmt.Println("Usage:")
		fmt.Println("  dilithium-cli sign-message --message \"your message here\"")
		os.Exit(1)
	}

	// Load private key
	keyPath := filepath.Join(*walletDir, "private.pem")
	keyData, err := os.ReadFile(keyPath)
	if err != nil {
		fmt.Printf("Error reading private key: %v\n", err)
		fmt.Printf("Wallet directory: %s\n", *walletDir)
		os.Exit(1)
	}

	block, _ := pem.Decode(keyData)
	if block == nil {
		fmt.Println("Error: invalid PEM file")
		os.Exit(1)
	}

	if strings.Contains(block.Type, "ENCRYPTED") {
		fmt.Println("Error: wallet is password-protected. Remove the passphrase first with:")
		fmt.Println("  dilithium-cli wallet export")
		os.Exit(1)
	}

	var sk mode3.PrivateKey
	if err := sk.UnmarshalBinary(block.Bytes); err != nil {
		fmt.Printf("Error parsing private key: %v\n", err)
		os.Exit(1)
	}

	// Sign
	sig := make([]byte, mode3.SignatureSize)
	mode3.SignTo(&sk, []byte(*message), sig)

	// Get public key bytes
	pk := sk.Public().(*mode3.PublicKey)
	pkBytes, err := pk.MarshalBinary()
	if err != nil {
		fmt.Printf("Error marshalling public key: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Message:   %s\n", *message)
	fmt.Printf("Signature: %s\n", hex.EncodeToString(sig))
	fmt.Printf("PublicKey: %s\n", hex.EncodeToString(pkBytes))
}
