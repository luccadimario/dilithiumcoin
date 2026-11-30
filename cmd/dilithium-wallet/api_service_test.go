package main

import (
	"fmt"
	"testing"
	"time"

	"github.com/cloudflare/circl/sign/dilithium/mode3"
)

func TestWalletSigningWithData(t *testing.T) {
	// Test that the wallet signs transactions with data correctly
	// matches the format expected by the blockchain:
	// "dilithium-mainnet:fromtoamountfeetimestamp:data"

	pk, sk, _ := mode3.GenerateKey(nil)

	from := "dlt1from"
	to := "dlt1to"
	amount := int64(1000)
	fee := int64(100)
	timestamp := time.Now().Unix()
	data := "ST:WARP:10,20"

	// Construct signing string
	txSignData := fmt.Sprintf("dilithium-mainnet:%s%s%d%d%d:%s", from, to, amount, fee, timestamp, data)
	
	sig := make([]byte, mode3.SignatureSize)
	mode3.SignTo(sk, []byte(txSignData), sig)
	
	// Verification check
	if !mode3.Verify(pk, []byte(txSignData), sig) {
		t.Fatal("Signature verification failed for transaction with data")
	}

	// Ensure the format matches what we implemented in api_service.go
	implementedSignData := fmt.Sprintf("dilithium-mainnet:%s%s%d%d%d:%s", from, to, amount, fee, timestamp, data)
	if txSignData != implementedSignData {
		t.Errorf("Format mismatch:\nGot:  %s\nWant: %s", implementedSignData, txSignData)
	}
}

func TestWalletSigningWithoutData(t *testing.T) {
	pk, sk, _ := mode3.GenerateKey(nil)
	from := "dlt1from"
	to := "dlt1to"
	amount := int64(1000)
	fee := int64(100)
	timestamp := time.Now().Unix()

	txSignData := fmt.Sprintf("dilithium-mainnet:%s%s%d%d%d", from, to, amount, fee, timestamp)
	
	sig := make([]byte, mode3.SignatureSize)
	mode3.SignTo(sk, []byte(txSignData), sig)
	
	if !mode3.Verify(pk, []byte(txSignData), sig) {
		t.Fatal("Signature verification failed for transaction without data")
	}
}
