package httpx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"tuntashq/internal/fault"
)

type Handler func(http.ResponseWriter, *http.Request) error

func Adapt(handler Handler, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := handler(w, r); err != nil {
			WriteError(w, err, logger)
		}
	}
}
func JSON(w http.ResponseWriter, status int, value any) error {
	body, err := json.Marshal(value)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, err = w.Write(append(body, '\n'))
	return err
}
func WriteError(w http.ResponseWriter, err error, logger *slog.Logger) {
	var app *fault.Error
	if !errors.As(err, &app) {
		logger.Error("request_failed", "errorCode", fault.Code(err))
		app = fault.New(500, "INTERNAL_ERROR", "Request could not be saved; retry later")
	}
	_ = JSON(w, app.Status, struct {
		Error *fault.Error `json:"error"`
	}{app})
}
func ReadBody(w http.ResponseWriter, r *http.Request, limit int64) ([]byte, error) {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	defer r.Body.Close()
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, fault.New(400, "INVALID_BODY", "Malformed or oversized request body")
	}
	return body, nil
}

type Object map[string]json.RawMessage

func IsJSON(r *http.Request) bool {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	return err == nil && strings.EqualFold(media, "application/json")
}

// Match the legacy API JSON middleware ordering: malformed/oversized bodies fail
// before authentication or Origin guards. Webhook bytes are never changed here.
func ValidateAPIBody(w http.ResponseWriter, r *http.Request) error {
	if !IsJSON(r) || r.Body == nil {
		return nil
	}
	body, err := ReadBody(w, r, 32*1024)
	if err != nil {
		return err
	}
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(body, []byte{0xef, 0xbb, 0xbf}))
	if len(trimmed) == 0 {
		trimmed = []byte("{}")
	}
	if !json.Valid(trimmed) || (trimmed[0] != '{' && trimmed[0] != '[') {
		return fault.New(400, "INVALID_BODY", "Malformed or oversized request body")
	}
	r.Body = io.NopCloser(bytes.NewReader(trimmed))
	return nil
}

func Decode(w http.ResponseWriter, r *http.Request, allowed ...string) (Object, error) {
	if !IsJSON(r) {
		return nil, fault.Invalid()
	}
	body, err := ReadBody(w, r, 32*1024)
	if err != nil {
		return nil, err
	}
	var object Object
	if !json.Valid(body) {
		return nil, fault.New(400, "INVALID_BODY", "Malformed or oversized request body")
	}
	if err = json.Unmarshal(body, &object); err != nil {
		return nil, fault.Invalid()
	}
	if object == nil {
		return nil, fault.Invalid()
	}
	for key := range object {
		found := false
		for _, a := range allowed {
			if key == a {
				found = true
				break
			}
		}
		if !found {
			return nil, fault.Invalid("")
		}
	}
	return object, nil
}
func (o Object) String(key string, required bool) (*string, error) {
	raw, exists := o[key]
	if !exists && !required {
		return nil, nil
	}
	var value string
	if !exists || string(raw) == "null" || json.Unmarshal(raw, &value) != nil {
		return nil, fault.Invalid(key)
	}
	return &value, nil
}
func (o Object) Bool(key string) (*bool, error) {
	raw, exists := o[key]
	if !exists {
		return nil, nil
	}
	var value bool
	if string(raw) == "null" || json.Unmarshal(raw, &value) != nil {
		return nil, fault.Invalid(key)
	}
	return &value, nil
}
func QueryString(values url.Values, key string) (*string, error) {
	raw, exists := values[key]
	if !exists {
		return nil, nil
	}
	if len(raw) != 1 {
		return nil, fault.Invalid(key)
	}
	return &raw[0], nil
}
func StrictQuery(values url.Values, allowed ...string) error {
	for key := range values {
		found := false
		for _, a := range allowed {
			if key == a {
				found = true
			}
		}
		if !found {
			return fault.Invalid("")
		}
	}
	return nil
}

type actorKey struct{}

func WithActor(r *http.Request, id string) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), actorKey{}, id))
}
func Actor(r *http.Request) string { id, _ := r.Context().Value(actorKey{}).(string); return id }

// The map belongs to one router; expired entries are removed on admission.
// Forwarded headers never select the rate-limit identity.
type Limiter struct {
	mu      sync.Mutex
	entries map[string]attempt
	message string
}
type attempt struct {
	count int
	until time.Time
}

func NewLimiter(message string) *Limiter {
	return &Limiter{entries: make(map[string]attempt), message: message}
}
func (l *Limiter) Allow(w http.ResponseWriter, r *http.Request) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	key := r.RemoteAddr
	// Match Express's direct-peer policy; forwarded headers are not trusted.
	if host, _, err := net.SplitHostPort(key); err == nil {
		key = host
	}
	for k, a := range l.entries {
		if !a.until.After(now) {
			delete(l.entries, k)
		}
	}
	a := l.entries[key]
	if a.until.IsZero() {
		a.until = now.Add(time.Minute)
	}
	a.count++
	l.entries[key] = a
	if a.count <= 5 {
		return true
	}
	w.Header().Set("Retry-After", "60")
	_ = JSON(w, 429, struct {
		Error *fault.Error `json:"error"`
	}{fault.New(429, "LOGIN_RATE_LIMIT", l.message)})
	return false
}
