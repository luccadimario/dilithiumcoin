package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"os"
	"path/filepath"

	"github.com/cloudflare/circl/sign/dilithium/mode3"
	"myblockchain/pkg/mnemonic"
)

type walletService struct {
	walletDir  string
	privateKey *mode3.PrivateKey
	publicKey  *mode3.PublicKey
	address    string
	encrypted  bool
}

func newWalletService(walletDir string) *walletService {
	return &walletService{walletDir: walletDir}
}

// exists checks if a wallet exists on disk
func (ws *walletService) exists() bool {
	privateKeyPath := filepath.Join(ws.walletDir, "private.pem")
	_, err := os.Stat(privateKeyPath)
	return err == nil
}

// create generates a new wallet and saves it to disk
func (ws *walletService) create(passphrase string) (string, error) {
	// Generate CRYSTALS-Dilithium Mode3 key pair
	publicKey, privateKey, err := mode3.GenerateKey(rand.Reader)
	if err != nil {
		return "", fmt.Errorf("failed to generate key: %v", err)
	}

	// Create address from public key hash
	pubKeyBytes, _ := publicKey.MarshalBinary()
	hash := sha256.Sum256(pubKeyBytes)
	address := hex.EncodeToString(hash[:])[:40]

	// Create wallet directory
	if err := os.MkdirAll(ws.walletDir, 0700); err != nil {
		return "", fmt.Errorf("failed to create directory: %v", err)
	}

	privKeyBytes, _ := privateKey.MarshalBinary()

	privateKeyPath := filepath.Join(ws.walletDir, "private.pem")
	if passphrase != "" {
		encrypted, err := encryptKey(privKeyBytes, passphrase)
		if err != nil {
			return "", fmt.Errorf("failed to encrypt key: %v", err)
		}
		privateKeyPEM := pem.EncodeToMemory(&pem.Block{
			Type:  "DILITHIUM ENCRYPTED PRIVATE KEY",
			Bytes: encrypted,
		})
		if err := os.WriteFile(privateKeyPath, privateKeyPEM, 0600); err != nil {
			return "", fmt.Errorf("failed to save private key: %v", err)
		}
		ws.encrypted = true
	} else {
		privateKeyPEM := pem.EncodeToMemory(&pem.Block{
			Type:  "DILITHIUM PRIVATE KEY",
			Bytes: privKeyBytes,
		})
		if err := os.WriteFile(privateKeyPath, privateKeyPEM, 0600); err != nil {
			return "", fmt.Errorf("failed to save private key: %v", err)
		}
	}

	// Save public key
	publicKeyPath := filepath.Join(ws.walletDir, "public.pem")
	publicKeyPEM := pem.EncodeToMemory(&pem.Block{
		Type:  "DILITHIUM PUBLIC KEY",
		Bytes: pubKeyBytes,
	})
	if err := os.WriteFile(publicKeyPath, publicKeyPEM, 0644); err != nil {
		return "", fmt.Errorf("failed to save public key: %v", err)
	}

	// Save address
	addressPath := filepath.Join(ws.walletDir, "address")
	if err := os.WriteFile(addressPath, []byte(address), 0644); err != nil {
		return "", fmt.Errorf("failed to save address: %v", err)
	}

	// Keep keys in memory
	ws.privateKey = privateKey
	ws.publicKey = publicKey
	ws.address = address

	return address, nil
}

// createFromMnemonic generates a new wallet from a BIP39 mnemonic phrase.
// Returns the mnemonic phrase and address.
func (ws *walletService) createFromMnemonic(passphrase string) (string, string, error) {
	mnemonicPhrase, err := mnemonic.Generate()
	if err != nil {
		return "", "", fmt.Errorf("failed to generate mnemonic: %v", err)
	}

	address, err := ws.saveFromMnemonic(mnemonicPhrase, passphrase)
	if err != nil {
		return "", "", err
	}
	return mnemonicPhrase, address, nil
}

// restoreFromMnemonic restores a wallet from an existing BIP39 mnemonic phrase.
func (ws *walletService) restoreFromMnemonic(mnemonicPhrase, passphrase string) (string, error) {
	if !mnemonic.Validate(mnemonicPhrase) {
		return "", fmt.Errorf("invalid recovery phrase")
	}
	return ws.saveFromMnemonic(mnemonicPhrase, passphrase)
}

// saveFromMnemonic derives a key pair from a mnemonic and saves the wallet to disk.
func (ws *walletService) saveFromMnemonic(mnemonicPhrase, passphrase string) (string, error) {
	publicKey, privateKey, err := mnemonic.GenerateKeyFromMnemonic(mnemonicPhrase)
	if err != nil {
		return "", fmt.Errorf("failed to derive key: %v", err)
	}

	pubKeyBytes, _ := publicKey.MarshalBinary()
	hash := sha256.Sum256(pubKeyBytes)
	address := hex.EncodeToString(hash[:])[:40]

	if err := os.MkdirAll(ws.walletDir, 0700); err != nil {
		return "", fmt.Errorf("failed to create directory: %v", err)
	}

	privKeyBytes, _ := privateKey.MarshalBinary()
	privateKeyPath := filepath.Join(ws.walletDir, "private.pem")

	if passphrase != "" {
		encrypted, err := encryptKey(privKeyBytes, passphrase)
		if err != nil {
			return "", fmt.Errorf("failed to encrypt key: %v", err)
		}
		privateKeyPEM := pem.EncodeToMemory(&pem.Block{
			Type:  "DILITHIUM ENCRYPTED PRIVATE KEY",
			Bytes: encrypted,
		})
		if err := os.WriteFile(privateKeyPath, privateKeyPEM, 0600); err != nil {
			return "", fmt.Errorf("failed to save private key: %v", err)
		}
		ws.encrypted = true
	} else {
		privateKeyPEM := pem.EncodeToMemory(&pem.Block{
			Type:  "DILITHIUM PRIVATE KEY",
			Bytes: privKeyBytes,
		})
		if err := os.WriteFile(privateKeyPath, privateKeyPEM, 0600); err != nil {
			return "", fmt.Errorf("failed to save private key: %v", err)
		}
	}

	// Save public key
	publicKeyPath := filepath.Join(ws.walletDir, "public.pem")
	publicKeyPEM := pem.EncodeToMemory(&pem.Block{
		Type:  "DILITHIUM PUBLIC KEY",
		Bytes: pubKeyBytes,
	})
	if err := os.WriteFile(publicKeyPath, publicKeyPEM, 0644); err != nil {
		return "", fmt.Errorf("failed to save public key: %v", err)
	}

	// Save address
	addressPath := filepath.Join(ws.walletDir, "address")
	if err := os.WriteFile(addressPath, []byte(address), 0644); err != nil {
		return "", fmt.Errorf("failed to save address: %v", err)
	}

	// Mark as mnemonic-derived
	markerPath := filepath.Join(ws.walletDir, ".mnemonic")
	os.WriteFile(markerPath, []byte("mnemonic-derived"), 0600)

	// Keep keys in memory
	ws.privateKey = privateKey
	ws.publicKey = publicKey
	ws.address = address

	return address, nil
}

// load loads an existing wallet from disk
func (ws *walletService) load(passphrase string) (string, bool, error) {
	// Load address
	address, err := ws.loadAddressFromDisk()
	if err != nil {
		return "", false, fmt.Errorf("failed to load address: %v", err)
	}

	// Load private key
	privateKeyPath := filepath.Join(ws.walletDir, "private.pem")
	keyData, err := os.ReadFile(privateKeyPath)
	if err != nil {
		return "", false, fmt.Errorf("failed to read private key: %v", err)
	}

	block, _ := pem.Decode(keyData)
	if block == nil {
		return "", false, fmt.Errorf("invalid PEM format")
	}

	encrypted := block.Type == "DILITHIUM ENCRYPTED PRIVATE KEY"
	var privKeyBytes []byte

	if encrypted {
		if passphrase == "" {
			return "", true, fmt.Errorf("wallet is encrypted, passphrase required")
		}
		decrypted, err := decryptKey(block.Bytes, passphrase)
		if err != nil {
			return "", true, fmt.Errorf("wrong passphrase")
		}
		privKeyBytes = decrypted
	} else {
		privKeyBytes = block.Bytes
	}

	var sk mode3.PrivateKey
	if err := sk.UnmarshalBinary(privKeyBytes); err != nil {
		return "", encrypted, fmt.Errorf("failed to parse private key: %v", err)
	}

	ws.privateKey = &sk
	ws.publicKey = sk.Public().(*mode3.PublicKey)
	ws.address = address
	ws.encrypted = encrypted

	return address, encrypted, nil
}

// lock clears keys from memory
func (ws *walletService) lock() {
	ws.privateKey = nil
	ws.publicKey = nil
	ws.address = ""
}

// getAddress returns the current address in checksummed format
func (ws *walletService) getAddress() string {
	if ws.address == "" {
		return ""
	}
	return addressToChecksummed(ws.address)
}

// getRawAddress returns the raw 40-char hex address
func (ws *walletService) getRawAddress() string {
	return ws.address
}

// addressToChecksummed converts a raw 40-char hex address to dlt1-prefixed format
func addressToChecksummed(rawHex string) string {
	hash := sha256.Sum256([]byte("dlt1" + rawHex))
	checksum := hex.EncodeToString(hash[:])[:4]
	return "dlt1" + rawHex + checksum
}

// normalizeAddress accepts both dlt1-prefixed (48-char) and raw hex (40-char) addresses.
// Returns the raw 40-char hex address. Validates checksum for dlt1 addresses.
func normalizeAddress(address string) (string, error) {
	if len(address) == 48 && address[:4] == "dlt1" {
		rawHex := address[4:44]
		checksum := address[44:48]
		hash := sha256.Sum256([]byte("dlt1" + rawHex))
		expected := hex.EncodeToString(hash[:])[:4]
		if checksum != expected {
			return "", fmt.Errorf("invalid address checksum: expected %s, got %s", expected, checksum)
		}
		return rawHex, nil
	}
	if len(address) == 40 {
		return address, nil
	}
	return address, nil
}

// isUnlocked returns whether keys are loaded in memory
func (ws *walletService) isUnlocked() bool {
	return ws.privateKey != nil
}

// isEncrypted returns whether the wallet file is encrypted
func (ws *walletService) isEncrypted() bool {
	if ws.encrypted {
		return true
	}
	// Check the file on disk
	privateKeyPath := filepath.Join(ws.walletDir, "private.pem")
	keyData, err := os.ReadFile(privateKeyPath)
	if err != nil {
		return false
	}
	block, _ := pem.Decode(keyData)
	if block == nil {
		return false
	}
	return block.Type == "DILITHIUM ENCRYPTED PRIVATE KEY"
}

// exportPrivateKey returns the private key PEM string
func (ws *walletService) exportPrivateKey() string {
	privateKeyPath := filepath.Join(ws.walletDir, "private.pem")
	data, err := os.ReadFile(privateKeyPath)
	if err != nil {
		return "ERROR: " + err.Error()
	}
	return string(data)
}

// loadAddressFromDisk loads the address from the wallet directory
func (ws *walletService) loadAddressFromDisk() (string, error) {
	// Try address file first
	addressPath := filepath.Join(ws.walletDir, "address")
	if data, err := os.ReadFile(addressPath); err == nil {
		return string(data), nil
	}

	// Fall back to deriving from public key
	publicKeyPath := filepath.Join(ws.walletDir, "public.pem")
	keyData, err := os.ReadFile(publicKeyPath)
	if err != nil {
		return "", fmt.Errorf("no wallet found")
	}

	block, _ := pem.Decode(keyData)
	if block == nil {
		return "", fmt.Errorf("invalid PEM format")
	}

	hash := sha256.Sum256(block.Bytes)
	return hex.EncodeToString(hash[:])[:40], nil
}

// --- Encryption functions (same as CLI for compatibility) ---

func deriveKey(passphrase string, salt []byte) []byte {
	// Copy: salt may be a subslice of the encrypted blob, and appending in
	// place would overwrite the nonce that follows it.
	buf := append(append(make([]byte, 0, len(salt)+len(passphrase)), salt...), passphrase...)
	key := sha256.Sum256(buf)
	for i := 0; i < 100_000; i++ {
		key = sha256.Sum256(key[:])
	}
	return key[:]
}

func encryptKey(plaintext []byte, passphrase string) ([]byte, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}

	key := deriveKey(passphrase, salt)

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}

	ciphertext := gcm.Seal(nil, nonce, plaintext, nil)

	result := make([]byte, 0, len(salt)+len(nonce)+len(ciphertext))
	result = append(result, salt...)
	result = append(result, nonce...)
	result = append(result, ciphertext...)
	return result, nil
}

func decryptKey(data []byte, passphrase string) ([]byte, error) {
	if len(data) < 28 {
		return nil, fmt.Errorf("encrypted data too short")
	}

	salt := data[:16]
	key := deriveKey(passphrase, salt)

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	nonceSize := gcm.NonceSize()
	if len(data) < 16+nonceSize {
		return nil, fmt.Errorf("encrypted data too short")
	}

	nonce := data[16 : 16+nonceSize]
	ciphertext := data[16+nonceSize:]

	return gcm.Open(nil, nonce, ciphertext, nil)
}
