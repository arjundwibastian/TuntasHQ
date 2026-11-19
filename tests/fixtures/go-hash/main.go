// Synthetic compatibility fixture only; never accepts or prints operational credentials.
package main

import (
	"encoding/json"
	"os"

	"tuntashq/internal/auth"
)

func main() {
	password := "Synthetic-Go-to-Node-password 😀"
	hash, err := auth.HashPassword(password)
	if err != nil {
		os.Exit(1)
	}
	_ = json.NewEncoder(os.Stdout).Encode(struct {
		Password string `json:"password"`
		Hash     string `json:"hash"`
	}{password, hash})
}
