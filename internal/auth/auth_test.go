package auth

import (
	"bytes"
	"strings"
	"testing"
)

func TestPasswordRoundTrip(t *testing.T) {
	h := HashPassword("correct horse battery staple")
	if !strings.HasPrefix(h, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("unexpected encoding %q", h)
	}
	if !VerifyPassword("correct horse battery staple", h) {
		t.Fatal("correct password rejected")
	}
	if VerifyPassword("correct horse battery stapl", h) {
		t.Fatal("wrong password accepted")
	}
}

func TestHashesAreSalted(t *testing.T) {
	if HashPassword("same") == HashPassword("same") {
		t.Fatal("two hashes of the same password are identical")
	}
}

func TestMalformedHashNeverMatches(t *testing.T) {
	for _, h := range []string{
		"",
		"plaintext",
		"$argon2i$v=19$m=19456,t=2,p=1$c2FsdA$a2V5",
		"$argon2id$v=18$m=19456,t=2,p=1$c2FsdA$a2V5",
		"$argon2id$v=19$m=x,t=2,p=1$c2FsdA$a2V5",
		"$argon2id$v=19$m=19456,t=2,p=1$!!!$a2V5",
		"$argon2id$v=19$m=19456,t=2,p=1$c2FsdA$",
	} {
		if VerifyPassword("", h) {
			t.Errorf("malformed hash %q matched", h)
		}
	}
}

func TestSessionToken(t *testing.T) {
	tok1, hash1 := NewSessionToken()
	tok2, _ := NewSessionToken()
	if !strings.HasPrefix(tok1, "bcs_") || len(tok1) != 4+43 {
		t.Fatalf("unexpected token %q", tok1)
	}
	if tok1 == tok2 {
		t.Fatal("tokens repeat")
	}
	if !bytes.Equal(hash1, HashToken(tok1)) {
		t.Fatal("stored hash does not match HashToken")
	}
}
