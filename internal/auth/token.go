package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
)

// tokenPrefix makes leaked tokens easy to spot in logs and secret scanners.
const tokenPrefix = "bcs_"

// NewSessionToken returns a token for the client and the hash to store.
func NewSessionToken() (token string, hash []byte) {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // never fails, see crypto/rand docs
	token = tokenPrefix + base64.RawURLEncoding.EncodeToString(b)
	return token, HashToken(token)
}

// HashToken is how a session token is looked up. A fast hash is enough here:
// the token has 256 bits of entropy, so it cannot be brute-forced.
func HashToken(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}
