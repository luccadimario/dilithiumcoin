package main

import "testing"

// Regression: decryptKey used to corrupt the nonce while deriving the key,
// so a password-protected wallet could never be unlocked.
func TestEncryptDecryptKeyRoundTrip(t *testing.T) {
	enc, err := encryptKey([]byte("secret key bytes"), "hunter2")
	if err != nil {
		t.Fatal(err)
	}
	got, err := decryptKey(enc, "hunter2")
	if err != nil || string(got) != "secret key bytes" {
		t.Fatalf("round trip failed: %v", err)
	}
	if _, err := decryptKey(enc, "wrong"); err == nil {
		t.Fatal("wrong passphrase accepted")
	}
}
