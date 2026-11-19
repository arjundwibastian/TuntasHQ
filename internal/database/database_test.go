package database

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

func TestTimestampMatchesNodeAndPGXScanner(t *testing.T) {
	original := time.Date(2026, 11, 19, 20, 13, 14, 123456000, time.FixedZone("WIB", 7*3600))
	m := pgtype.NewMap()
	bytes, err := m.Encode(pgtype.TimestamptzOID, pgtype.BinaryFormatCode, original, nil)
	if err != nil {
		t.Fatal(err)
	}
	var value Timestamp
	if err = m.Scan(pgtype.TimestamptzOID, pgtype.BinaryFormatCode, bytes, &value); err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(value)
	if err != nil || string(encoded) != `"2026-11-19T13:13:14.123Z"` {
		t.Fatalf("timestamp contract: %s %v", encoded, err)
	}
	var optional *Timestamp
	if err = m.Scan(pgtype.TimestamptzOID, pgtype.BinaryFormatCode, bytes, &optional); err != nil || optional == nil {
		t.Fatalf("nullable scanner: %v", err)
	}
	if err = m.Scan(pgtype.TimestamptzOID, pgtype.BinaryFormatCode, nil, &optional); err != nil || optional != nil {
		t.Fatal("SQL NULL must stay JSON null")
	}
}
func TestOriginalMigrationBytes(t *testing.T) {
	expected := map[string]string{"001_initial.sql": "acb10ad08887bc27709d698048c524536abb9edd1fa6d97ea947b668a764459a", "002_reporter_portal.sql": "37a4ca05f817d6cda508160d1058a2e23e925e7b07b0af3d5335a391220f3248"}
	for name, checksum := range expected {
		body, err := os.ReadFile("../../src/db/migrations/" + name)
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(body)
		actual := hex.EncodeToString(sum[:])
		if checksum != actual {
			t.Fatalf("migration %s changed: %s", name, actual)
		}
	}
}
