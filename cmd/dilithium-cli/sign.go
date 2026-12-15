package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/cloudflare/circl/sign/dilithium/mode3"
)

// cmdSignMessage signs an arbitrary message with the wallet's private key.
// Output: Message, Address, Signature and PublicKey lines (stdout), so it can
// be redirected to a file; any passphrase prompt goes to stderr.
// Used for: exchange login, link-dlt, holder votes, or any off-chain proof of
// ownership. verify-message checks the result.
func cmdSignMessage(args []string) {
	fs := flag.NewFlagSet("sign-message", flag.ExitOnError)
	walletDir := fs.String("wallet", DefaultWalletDir, "Wallet directory")
	message := fs.String("message", "", "Message to sign (required)")
	fs.Parse(args)

	if *message == "" {
		fmt.Fprintln(os.Stderr, "Error: --message is required")
		fmt.Fprintln(os.Stderr)
		fmt.Fprintln(os.Stderr, "Usage:")
		fmt.Fprintln(os.Stderr, "  dilithium-cli sign-message --message \"your message here\"")
		os.Exit(1)
	}
	if strings.ContainsAny(*message, "\r\n") {
		fmt.Fprintln(os.Stderr, "Error: the message must be a single line")
		os.Exit(1)
	}

	// Prompts go to stderr so `sign-message ... > vote.txt` still shows them.
	promptOut = os.Stderr
	sk, err := loadPrivateKey(*walletDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		fmt.Fprintf(os.Stderr, "Wallet directory: %s\n", *walletDir)
		os.Exit(1)
	}

	sig := make([]byte, mode3.SignatureSize)
	mode3.SignTo(sk, []byte(*message), sig)

	pk := sk.Public().(*mode3.PublicKey)
	pkBytes, err := pk.MarshalBinary()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error marshalling public key: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Message:   %s\n", *message)
	fmt.Printf("Address:   %s\n", AddressToChecksummed(addressFromPublicKey(pkBytes)))
	fmt.Printf("Signature: %s\n", hex.EncodeToString(sig))
	fmt.Printf("PublicKey: %s\n", hex.EncodeToString(pkBytes))
}

// addressFromPublicKey is the raw 40-hex address of a public key.
func addressFromPublicKey(pkBytes []byte) string {
	h := sha256.Sum256(pkBytes)
	return hex.EncodeToString(h[:])[:40]
}

// SignedMessage is a parsed sign-message output.
type SignedMessage struct {
	Message string
	Address string // raw 40-hex form, derived from the public key
}

// VerifySignedMessage parses sign-message output and checks the signature.
// The address is always derived from the public key; an Address line, if
// present, must agree with it.
func VerifySignedMessage(text string) (*SignedMessage, error) {
	var msg, claimed, sigHex, pkHex string
	var haveMsg bool
	sc := bufio.NewScanner(strings.NewReader(text))
	sc.Buffer(make([]byte, 64*1024), 64*1024)
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), "\r")
		switch {
		case strings.HasPrefix(line, "Message:   "):
			msg, haveMsg = strings.TrimPrefix(line, "Message:   "), true
		case strings.HasPrefix(line, "Address:"):
			claimed = strings.TrimSpace(strings.TrimPrefix(line, "Address:"))
		case strings.HasPrefix(line, "Signature:"):
			sigHex = strings.TrimSpace(strings.TrimPrefix(line, "Signature:"))
		case strings.HasPrefix(line, "PublicKey:"):
			pkHex = strings.TrimSpace(strings.TrimPrefix(line, "PublicKey:"))
		}
	}
	if !haveMsg || sigHex == "" || pkHex == "" {
		return nil, fmt.Errorf("missing Message, Signature or PublicKey line")
	}
	sig, err := hex.DecodeString(sigHex)
	if err != nil || len(sig) != mode3.SignatureSize {
		return nil, fmt.Errorf("malformed signature")
	}
	pkBytes, err := hex.DecodeString(pkHex)
	if err != nil || len(pkBytes) != mode3.PublicKeySize {
		return nil, fmt.Errorf("malformed public key")
	}
	var pk mode3.PublicKey
	if err := pk.UnmarshalBinary(pkBytes); err != nil {
		return nil, fmt.Errorf("malformed public key: %v", err)
	}
	if !mode3.Verify(&pk, []byte(msg), sig) {
		return nil, fmt.Errorf("signature does not match the message and public key")
	}
	addr := addressFromPublicKey(pkBytes)
	if claimed != "" {
		raw, err := normalizeAnyAddress(claimed)
		if err != nil || raw != addr {
			return nil, fmt.Errorf("Address line %s does not belong to this public key", claimed)
		}
	}
	return &SignedMessage{Message: msg, Address: addr}, nil
}

// normalizeAnyAddress accepts the raw or dlt1 form and returns the raw form.
func normalizeAnyAddress(a string) (string, error) {
	a = strings.ToLower(strings.TrimSpace(a))
	if len(a) == 40 {
		if _, err := hex.DecodeString(a); err != nil {
			return "", err
		}
		return a, nil
	}
	if len(a) == 48 && strings.HasPrefix(a, "dlt1") && AddressToChecksummed(a[4:44]) == a {
		return a[4:44], nil
	}
	return "", fmt.Errorf("not a Dilithium address")
}

// cmdVerifyMessage checks a file produced by sign-message.
func cmdVerifyMessage(args []string) {
	fs := flag.NewFlagSet("verify-message", flag.ExitOnError)
	file := fs.String("file", "", "File with sign-message output (required)")
	fs.Parse(args)
	if *file == "" {
		fmt.Println("Usage: dilithium-cli verify-message --file vote.txt")
		os.Exit(1)
	}
	data, err := os.ReadFile(*file)
	if err != nil {
		fmt.Printf("Error: %v\n", err)
		os.Exit(1)
	}
	m, err := VerifySignedMessage(string(data))
	if err != nil {
		fmt.Printf("INVALID: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("VALID signature")
	fmt.Printf("Message:   %s\n", m.Message)
	fmt.Printf("Signed by: %s\n", AddressToChecksummed(m.Address))
	fmt.Printf("Raw form:  %s\n", m.Address)
}
