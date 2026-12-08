package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
)

// rewardAddress returns the raw 40-hex form of a reward address.
//
// The wallet shows addresses as "dlt1" + 40 hex + 4-hex checksum. Coinbase
// outputs are not normalized by consensus, so a reward paid to the dlt1 form
// is credited to that literal string and can never be spent. Always mine to
// the raw form.
func rewardAddress(addr string) (string, error) {
	a := strings.TrimSpace(addr)
	if len(a) == 48 && strings.HasPrefix(a, "dlt1") {
		raw := strings.ToLower(a[4:44])
		sum := sha256.Sum256([]byte("dlt1" + raw))
		if !strings.EqualFold(a[44:], hex.EncodeToString(sum[:])[:4]) {
			return "", fmt.Errorf("address %s has a bad checksum (typo?)", a)
		}
		a = raw
	}
	if len(a) != 40 {
		return "", fmt.Errorf("address %q is not a Dilithium address (expected dlt1... or 40 hex characters)", addr)
	}
	if _, err := hex.DecodeString(a); err != nil {
		return "", fmt.Errorf("address %q is not a Dilithium address (expected dlt1... or 40 hex characters)", addr)
	}
	return strings.ToLower(a), nil
}
