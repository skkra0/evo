package sim

import (
	"strings"
	"testing"
)

func TestMintParseRoundTrip(t *testing.T) {
	cases := []struct {
		name    string
		pid     PlayerID
		worldID int
	}{
		{"first player, first world", 1, 0},
		{"zero player id", 0, 0},
		{"large ids", 1 << 40, 63},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pid, worldID, ok := ParseToken(MintToken(tc.pid, tc.worldID))
			if !ok {
				t.Fatal("valid token rejected")
			}
			if pid != tc.pid || worldID != tc.worldID {
				t.Fatalf("got (%d, %d), want (%d, %d)", pid, worldID, tc.pid, tc.worldID)
			}
		})
	}
}

// A token is the only thing standing between a client and somebody else's
// organisms, so every way of arriving at one you weren't given must fail.
func TestParseTokenRejectsBadInput(t *testing.T) {
	valid := MintToken(42, 3)
	payload, sig, _ := strings.Cut(valid, ".")

	// Same payload, signature from a different identity — the attack the MAC
	// exists to stop.
	otherSig := strings.SplitN(MintToken(99, 3), ".", 2)[1]

	cases := []struct {
		name  string
		token string
	}{
		{"empty", ""},
		{"no separator", payload},
		{"empty signature", payload + "."},
		{"tampered payload", strings.Replace(valid, payload[:1], "Z", 1)},
		{"truncated signature", payload + "." + sig[:len(sig)-1]},
		{"signature from another token", payload + "." + otherSig},
		{"not base64", "!!!.@@@"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, ok := ParseToken(tc.token); ok {
				t.Fatalf("accepted %q", tc.token)
			}
		})
	}
}

// Tokens must not survive a key change — that is what makes an ephemeral
// per-boot key a safe default while worlds live only in memory.
func TestParseTokenRejectsForeignKey(t *testing.T) {
	token := MintToken(7, 0)

	original := sessionKey
	sessionKey = []byte("a completely different signing key")
	defer func() { sessionKey = original }()

	if _, _, ok := ParseToken(token); ok {
		t.Fatal("token signed with a different key was accepted")
	}
}
