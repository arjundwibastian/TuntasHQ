package middleware

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"tuntashq/internal/domain"
)

const CookieName = "tuntashq_reporter"

type authReader interface {
	Actor(context.Context, bool, string) (domain.Actor, error)
}
type WriteError func(http.ResponseWriter, *http.Request, error)
type contextKey uint8

const (
	actorKey contextKey = iota
	requestKey
)

func Actor(r *http.Request) domain.Actor {
	a, _ := r.Context().Value(actorKey).(domain.Actor)
	return a
}
func RequestID(r *http.Request) string {
	id, _ := r.Context().Value(requestKey).(string)
	return id
}
func ReporterToken(r *http.Request) string {
	c, err := r.Cookie(CookieName)
	if err != nil {
		return ""
	}
	return c.Value
}
func AdminToken(r *http.Request) string {
	scheme, value, ok := strings.Cut(r.Header.Get("Authorization"), " ")
	if ok && strings.EqualFold(scheme, "Bearer") {
		return value
	}
	return ""
}
func ClearCookie(w http.ResponseWriter, secure bool) {
	http.SetCookie(w, &http.Cookie{Name: CookieName, Path: "/api/portal", HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: secure, MaxAge: -1, Expires: time.Unix(1, 0).UTC()})
}
func Auth(auth authReader, write WriteError, reporter, secure bool) func(http.HandlerFunc) http.HandlerFunc {
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			var token string
			if reporter {
				token = ReporterToken(r)
			} else {
				token = AdminToken(r)
			}
			actor, err := auth.Actor(r.Context(), reporter, token)
			if err != nil {
				if reporter && errors.Is(err, domain.Unauthorized) {
					ClearCookie(w, secure)
				}
				write(w, r, err)
				return
			}
			next(w, r.WithContext(context.WithValue(r.Context(), actorKey, actor)))
		}
	}
}
func Origin(origin string, write WriteError, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") != origin || r.Header.Get("X-TuntasHQ-Request") != "1" {
			write(w, r, domain.Forbidden)
			return
		}
		next(w, r)
	}
}

type window struct {
	end   time.Time
	count int
}
type Limiter struct {
	mu          sync.Mutex
	entries     map[string]window
	nextCleanup time.Time
	trusted     net.IP
}

func NewLimiter(trustedProxy string) *Limiter {
	return &Limiter{entries: make(map[string]window), trusted: net.ParseIP(trustedProxy)}
}
func (l *Limiter) Allow(remote, forwarded string, now time.Time) bool {
	ip, _, err := net.SplitHostPort(remote)
	if err != nil {
		ip = remote
	}
	if peer := net.ParseIP(ip); l.trusted != nil && l.trusted.Equal(peer) {
		if forwarded := net.ParseIP(forwarded); forwarded != nil {
			ip = forwarded.String()
		}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if !now.Before(l.nextCleanup) {
		for key, v := range l.entries {
			if !now.Before(v.end) {
				delete(l.entries, key)
			}
		}
		l.nextCleanup = now.Add(time.Minute)
	}
	value := l.entries[ip]
	if !now.Before(value.end) {
		if len(l.entries) >= 10000 {
			return false
		}
		value = window{end: now.Add(time.Minute)}
	}
	if value.count >= 5 {
		return false
	}
	value.count++
	l.entries[ip] = value
	return true
}
func LoginLimit(l *Limiter, write WriteError, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !l.Allow(r.RemoteAddr, r.Header.Get("X-Real-IP"), time.Now()) {
			w.Header().Set("Retry-After", "60")
			write(w, r, domain.Limited)
			return
		}
		next(w, r)
	}
}
func Base(logger *slog.Logger, write WriteError, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bytes := make([]byte, 8)
		rand.Read(bytes)
		id := hex.EncodeToString(bytes)
		w.Header().Set("X-Request-ID", id)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		ctx, cancel := context.WithTimeout(context.WithValue(r.Context(), requestKey, id), 12*time.Second)
		defer cancel()
		r = r.WithContext(ctx)
		defer func() {
			if recover() != nil {
				logger.Error("request panicked", "request_id", id)
				write(w, r, domain.Unavailable)
			}
		}()
		next.ServeHTTP(w, r)
	})
}
