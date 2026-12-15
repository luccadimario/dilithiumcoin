package main

import (
	"strings"
	"testing"
)

// Regression: decryptKey used to corrupt the nonce while deriving the key,
// so no password-protected wallet could be unlocked.
func TestEncryptDecryptKeyRoundTrip(t *testing.T) {
	enc, err := encryptKey([]byte("secret key bytes"), "hunter2")
	if err != nil {
		t.Fatal(err)
	}
	before := string(enc)
	got, err := decryptKey(enc, "hunter2")
	if err != nil || string(got) != "secret key bytes" {
		t.Fatalf("round trip failed: %v", err)
	}
	if string(enc) != before {
		t.Fatal("decryptKey modified its input")
	}
	if _, err := decryptKey(enc, "wrong"); err == nil {
		t.Fatal("wrong passphrase accepted")
	}
}

func TestVerifySignedMessage(t *testing.T) {
	good := "Message:   hello\nSignature: zz\nPublicKey: zz\n"
	if _, err := VerifySignedMessage(good); err == nil {
		t.Fatal("malformed hex accepted")
	}
	if _, err := VerifySignedMessage("Message:   hello\n"); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Fatal("incomplete input accepted")
	}
}
