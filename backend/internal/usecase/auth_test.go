package usecase

import (
	"strings"
	"testing"
)

func TestScryptFormat(t *testing.T) {
	password := "  sensitive 🧪 test  "
	hash, err := HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	if !VerifyPassword(password, hash) || VerifyPassword(strings.TrimSpace(password), hash) || VerifyPassword(password, strings.Replace(hash, "32768", "65536", 1)) {
		t.Fatal("password or parameters validated incorrectly")
	}
	if !ValidPassword(strings.Repeat("🙂", 512)) || ValidPassword(strings.Repeat("🙂", 513)) || ValidPassword("valid length\x00") {
		t.Fatal("incorrect UTF-16 length or NUL validation")
	}
}

func TestNodeScryptKnownAnswer(t *testing.T) {
	const fixture = "scrypt$32768$8$1$0123456789abcdeffedcba9876543210$c01c0c069c3bcca8662d0e2a3156e29ad7680b24e438994494f3dc306970d906c0d0d8afc428cc475236f4849e25c5412a25a7d7846c1ed0086436b9e685ce40"
	if !VerifyPassword("fixture-password", fixture) {
		t.Fatal("the known scrypt key produced by Node did not authenticate")
	}
}
