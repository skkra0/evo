package sim

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
)

// Resume tokens let a reconnecting client reclaim the identity — and therefore
// the organisms — it had on its previous connection. They are signed rather
// than stored: the server keeps no session table, so a token is valid exactly
// as long as the key that signed it lives.
//
// The world ID rides along with the player ID because a player's organisms
// live in one specific world; resuming into a different one would hand the
// client an identity with nothing attached to it.

const sessionKeyEnv = "EVO_SESSION_KEY"

var sessionKey = loadSessionKey()

// loadSessionKey reads the signing key from the environment, falling back to a
// fresh random key per boot.
//
// Random-per-boot is the right default while worlds are purely in-memory: a
// restart wipes every organism anyway, so there is nothing for an old token to
// resume into. It also avoids a subtler problem — nextPlayerID restarts at
// zero, so a persistent key would let a pre-restart token claim an identity
// the server is about to hand to somebody else. Setting the env var is only
// safe once world state and the ID counter are both persisted.
func loadSessionKey() []byte {
	if env := os.Getenv(sessionKeyEnv); env != "" {
		return []byte(env)
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		panic(fmt.Sprintf("session: generating key: %v", err))
	}
	log.Printf("session: %s unset, generated an ephemeral key — resume tokens will not survive a restart", sessionKeyEnv)
	return key
}

func sign(payload string) string {
	mac := hmac.New(sha256.New, sessionKey)
	mac.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// MintToken issues a resume token binding a player to the world their
// organisms live in.
func MintToken(pid PlayerID, worldID int) string {
	payload := base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf("%d:%d", pid, worldID)))
	return payload + "." + sign(payload)
}

// ParseToken verifies a token's signature and returns the identity it carries.
// It reports false for anything malformed, tampered with, or signed by a
// different key — all of which the caller treats identically: as a new player.
func ParseToken(token string) (PlayerID, int, bool) {
	payload, sig, found := strings.Cut(token, ".")
	if !found {
		return 0, 0, false
	}
	if !hmac.Equal([]byte(sig), []byte(sign(payload))) {
		return 0, 0, false
	}

	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return 0, 0, false
	}
	pidStr, worldStr, found := strings.Cut(string(raw), ":")
	if !found {
		return 0, 0, false
	}
	pid, err := strconv.ParseInt(pidStr, 10, 64)
	if err != nil {
		return 0, 0, false
	}
	worldID, err := strconv.Atoi(worldStr)
	if err != nil {
		return 0, 0, false
	}
	return PlayerID(pid), worldID, true
}
