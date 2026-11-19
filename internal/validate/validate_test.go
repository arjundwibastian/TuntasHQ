package validate

import (
	"net/url"
	"testing"
)

func TestPaginationPreservesExistingNumberCoercion(t *testing.T) {
	for _, value := range []string{"12", "12.0", "1.2e1", "0xc", "0b1100", "0o14", "\ufeff12\u00a0"} {
		page, err := Pagination(url.Values{"limit": {value}})
		if err != nil || page.Limit != 12 || page.Page != 1 {
			t.Fatalf("valid limit %q rejected", value)
		}
	}
	for _, value := range []string{"", "0", "101", "1_2", "0x1p2", "1.2", "NaN", "Infinity", "-1"} {
		if _, err := Pagination(url.Values{"limit": {value}}); err == nil {
			t.Fatalf("invalid limit %q accepted", value)
		}
	}
	if _, err := Pagination(url.Values{"limit": {"12", "12"}}); err == nil {
		t.Fatal("ambiguous repeated parameter accepted")
	}
}

func TestCredentialNormalizationAndLength(t *testing.T) {
	username, err := Username("\ufeffAkademik.User\u00a0")
	if err != nil || username != "akademik.user" {
		t.Fatal("existing trim/lowercase contract changed")
	}
	if _, err = Username("\u0130ab"); err == nil {
		t.Fatal("Unicode lowercase must still satisfy ASCII username policy")
	}
	if Length("😀") != 2 {
		t.Fatal("password/query lengths must use UTF-16 units")
	}
	if Password("12345678901\x00") == nil || Password("short") == nil {
		t.Fatal("invalid password accepted")
	}
}
