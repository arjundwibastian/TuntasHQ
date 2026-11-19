package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"

	"golang.org/x/crypto/scrypt"
)

func HashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	saltText := hex.EncodeToString(salt)
	// Node's existing encoding derives with the hex salt STRING, not the decoded random bytes.
	key, err := scrypt.Key([]byte(password), []byte(saltText), 32768, 8, 1, 64)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("scrypt$32768$8$1$%s$%s", saltText, hex.EncodeToString(key)), nil
}
func VerifyPassword(password, encoded string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "scrypt" || parts[1] != "32768" || parts[2] != "8" || parts[3] != "1" || !regexp.MustCompile(`^[a-f0-9]{32}$`).MatchString(parts[4]) || !regexp.MustCompile(`^[a-f0-9]{128}$`).MatchString(parts[5]) {
		return false, nil
	}
	key, err := scrypt.Key([]byte(password), []byte(parts[4]), 32768, 8, 1, 64)
	if err != nil {
		return false, err
	}
	stored, err := hex.DecodeString(parts[5])
	if err != nil {
		return false, nil
	}
	return subtle.ConstantTimeCompare(key, stored) == 1, nil
}
func NewToken() (string, error) {
	b := make([]byte, 32)
	_, err := rand.Read(b)
	return hex.EncodeToString(b), err
}
func TokenDigest(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
func ValidToken(token string) bool { return regexp.MustCompile(`^[a-f0-9]{64}$`).MatchString(token) }
