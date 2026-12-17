package usecase

import (
	"fmt"
	"regexp"
	"strings"
	"tuntashq/internal/domain"
	"unicode/utf8"
)

const PageLimit = 100
const reportFieldLimit = 2000

type Page struct{ Number, Limit int }

func (p Page) Valid() bool {
	return p.Number >= 1 && p.Number <= 2147483647 && p.Limit >= 1 && p.Limit <= PageLimit
}
func (p Page) Offset() int64 { return int64(p.Number-1) * int64(p.Limit) }

var usernamePattern = regexp.MustCompile("^[a-z0-9][a-z0-9._-]{2,63}$")
var phonePattern = regexp.MustCompile("^[+][1-9][0-9]{7,14}$")
var uuidPattern = regexp.MustCompile("^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$")

func ValidID(id string) bool   { return uuidPattern.MatchString(id) }
func Username(s string) string { return strings.ToLower(strings.TrimSpace(s)) }
func ValidPassword(s string) bool {
	n := 0
	for _, r := range s {
		n++
		if r > 0xffff {
			n++
		}
	}
	return n >= 12 && n <= 1024 && utf8.ValidString(s) && !strings.ContainsRune(s, 0)
}
func NormalizePhone(s string) (string, error) {
	s = strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\t', '(', ')', '-':
			return -1
		}
		return r
	}, strings.TrimSpace(s))
	if !strings.HasPrefix(s, "+") {
		s = "+" + s
	}
	if !phonePattern.MatchString(s) {
		return "", fmt.Errorf("%w: invalid international phone number", domain.Invalid)
	}
	return s, nil
}
func clean(s string, maxSize int) (string, bool) {
	s = strings.TrimSpace(s)
	return s, s != "" && utf8.ValidString(s) && !strings.ContainsRune(s, 0) && utf8.RuneCountInString(s) <= maxSize
}
func ValidStatus(s domain.Status) bool {
	return s == "" || s == domain.Open || s == domain.InProgress || s == domain.Resolved
}
func requireRole(actor domain.Actor, role domain.Role) error {
	if !ValidID(actor.ID) || actor.Role == "" {
		return domain.Unauthorized
	}
	if actor.Role != role {
		return domain.Forbidden
	}
	return nil
}
func requireResource(actor domain.Actor, role domain.Role, id string) error {
	if err := requireRole(actor, role); err != nil {
		return err
	}
	if !ValidID(id) {
		return domain.Invalid
	}
	return nil
}
