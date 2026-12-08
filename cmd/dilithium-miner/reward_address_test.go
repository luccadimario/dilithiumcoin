package main

import "testing"

func TestRewardAddress(t *testing.T) {
	raw := "f21d6b988a1dfe7d519fddafbb1efea4bf234cb4"
	good := "dlt1609af1fa9f23f3f691eb0a2445549868c63dc32ed159" // seen on chain
	cases := []struct {
		in, want string
		ok       bool
	}{
		{raw, raw, true},
		{"  " + raw + "\n", raw, true},
		{"F21D6B988A1DFE7D519FDDAFBB1EFEA4BF234CB4", raw, true},
		{good, "609af1fa9f23f3f691eb0a2445549868c63dc32e", true},
		{good[:47] + "0", "", false}, // bad checksum
		{"dlt1xyz", "", false},
		{raw[:39], "", false},
		{"g21d6b988a1dfe7d519fddafbb1efea4bf234cb4", "", false},
	}
	for _, c := range cases {
		got, err := rewardAddress(c.in)
		if (err == nil) != c.ok || got != c.want {
			t.Errorf("rewardAddress(%q) = %q, %v; want %q ok=%v", c.in, got, err, c.want, c.ok)
		}
	}
}
