package validate

import (
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/text/cases"
	"golang.org/x/text/language"

	"tuntashq/internal/fault"
)

func Trim(s string) string {
	return strings.Trim(s, "\t\n\v\f\r \u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000\ufeff")
}
func Length(s string) int { return len(utf16.Encode([]rune(s))) }
func Text(s string, max int) (string, error) {
	s = Trim(s)
	if !utf8.ValidString(s) || s == "" || strings.ContainsRune(s, 0) || utf8.RuneCountInString(s) > max {
		return "", fault.Invalid()
	}
	return s, nil
}
func Username(s string) (string, error) {
	s = cases.Lower(language.Und).String(Trim(s))
	if !regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{2,63}$`).MatchString(s) {
		return "", fault.Invalid("username")
	}
	return s, nil
}
func Password(s string) error {
	if Length(s) < 12 || Length(s) > 1024 || strings.ContainsRune(s, 0) {
		return fault.Invalid("password")
	}
	return nil
}
func ID(s string) error {
	if !regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`).MatchString(s) {
		return fault.Invalid()
	}
	return nil
}
func Status(s string) bool { return s == "open" || s == "in_progress" || s == "resolved" }

type Page struct {
	Page  int `json:"page"`
	Limit int `json:"limit"`
}

func Pagination(values url.Values) (Page, error) {
	page, err := number(values, "page", 1, 1_000_000)
	if err != nil {
		return Page{}, err
	}
	limit, err := number(values, "limit", 20, 100)
	return Page{page, limit}, err
}
func number(values url.Values, key string, fallback, max int) (int, error) {
	value, exists := values[key]
	if !exists {
		return fallback, nil
	}
	if len(value) != 1 {
		return 0, fault.Invalid(key)
	}
	n, err := Integer(value[0], 1, max)
	if err != nil {
		return 0, fault.Invalid(key)
	}
	return n, nil
}

// Integer follows the existing JS Number coercion before its integer/range checks.
func Integer(value string, min, max int) (int, error) {
	text := Trim(value)
	if text == "" {
		text = "0"
	}
	var n float64
	var err error
	base := 0
	if strings.HasPrefix(strings.ToLower(text), "0x") {
		base = 16
	} else if strings.HasPrefix(strings.ToLower(text), "0b") {
		base = 2
	} else if strings.HasPrefix(strings.ToLower(text), "0o") {
		base = 8
	}
	if base != 0 {
		i, e := strconv.ParseUint(text[2:], base, 64)
		n = float64(i)
		err = e
	} else {
		// ParseFloat also accepts Go-only underscores and hexadecimal floats.
		// Reject those before parsing to preserve JavaScript Number semantics.
		if !regexp.MustCompile(`^[+-]?(?:\d+(?:\.\d*)?|\.\d+)(?:[eE][+-]?\d+)?$`).MatchString(text) {
			return 0, fault.Invalid()
		}
		n, err = strconv.ParseFloat(text, 64)
	}
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) || n != math.Trunc(n) || n < float64(min) || n > float64(max) {
		return 0, fault.Invalid()
	}
	return int(n), nil
}
