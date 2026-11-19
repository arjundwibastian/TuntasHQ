package auth

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestOriginalNodeScryptVectors(t *testing.T) {
	body, err := os.ReadFile("../../tests/fixtures/password-vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Vectors []struct {
			Password string `json:"password"`
			Hash     string `json:"hash"`
		} `json:"vectors"`
	}
	if err = json.Unmarshal(body, &fixture); err != nil {
		t.Fatal(err)
	}
	if len(fixture.Vectors) != 3 {
		t.Fatal("expected original Node fixtures")
	}
	for _, vector := range fixture.Vectors {
		valid, err := VerifyPassword(vector.Password, vector.Hash)
		if err != nil || !valid {
			t.Fatalf("original Node hash rejected: %v", err)
		}
		valid, err = VerifyPassword(vector.Password+"wrong", vector.Hash)
		if err != nil || valid {
			t.Fatal("incorrect password accepted")
		}
	}
}
func TestScryptParametersAndRandomSalt(t *testing.T) {
	first, err := HashPassword("Synthetic-migration-password")
	if err != nil {
		t.Fatal(err)
	}
	second, err := HashPassword("Synthetic-migration-password")
	if err != nil {
		t.Fatal(err)
	}
	if first == second || !strings.HasPrefix(first, "scrypt$32768$8$1$") {
		t.Fatal("incorrect hash format or non-random salt")
	}
	for _, hash := range []string{"", first + "$extra", strings.Replace(first, "32768", "65536", 1), "scrypt$32768$8$1$bad$bad"} {
		valid, err := VerifyPassword("Synthetic-migration-password", hash)
		if err != nil || valid {
			t.Fatal("malformed or incompatible hash accepted")
		}
	}
}
func TestOpaqueTokenDigest(t *testing.T) {
	a, err := NewToken()
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewToken()
	if err != nil {
		t.Fatal(err)
	}
	if a == b || !ValidToken(a) || len(TokenDigest(a)) != 64 || a == TokenDigest(a) {
		t.Fatal("invalid opaque token contract")
	}
	if ValidToken(strings.ToUpper(a)) || ValidToken(a+"0") {
		t.Fatal("invalid token accepted")
	}
}
