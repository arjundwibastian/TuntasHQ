package handler

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"tuntashq/internal/domain"
	"tuntashq/internal/dto"
	"tuntashq/internal/middleware"
	"tuntashq/internal/usecase"
)

func JSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
func Resource[T any](w http.ResponseWriter, status int, value T) {
	JSON(w, status, dto.Data[T]{Data: value})
}
func Failure(w http.ResponseWriter, status int, code, message string) {
	JSON(w, status, dto.Failure{Error: dto.Error{Code: code, Message: message}})
}
func Errors(logger *slog.Logger) middleware.WriteError {
	return func(w http.ResponseWriter, r *http.Request, err error) {
		switch {
		case errors.Is(err, domain.Invalid):
			Failure(w, 400, "invalid_input", safeMessage(err, domain.Invalid, "Invalid request"))
		case errors.Is(err, domain.Unauthorized):
			Failure(w, 401, "unauthorized", "Authentication required or credentials invalid")
		case errors.Is(err, domain.Forbidden):
			Failure(w, 403, "forbidden", "Request is forbidden")
		case errors.Is(err, domain.Missing):
			Failure(w, 404, "not_found", "Resource not found")
		case errors.Is(err, domain.Conflict):
			Failure(w, 409, "conflict", safeMessage(err, domain.Conflict, "The request conflicts with the current state"))
		case errors.Is(err, domain.Limited):
			Failure(w, 429, "rate_limited", "Too many attempts. Try again in a minute.")
		case errors.Is(err, domain.Unavailable):
			logger.Warn("request dependency unavailable", "request_id", middleware.RequestID(r))
			Failure(w, 503, "unavailable", "Service temporarily unavailable")
		default:
			logger.Error("request failed", "request_id", middleware.RequestID(r), "error", err.Error())
			Failure(w, 500, "internal_error", "Unexpected server error")
		}
	}
}
func safeMessage(err, base error, fallback string) string {
	if message, ok := strings.CutPrefix(err.Error(), base.Error()+": "); ok {
		return message
	}
	return fallback
}
func decode(w http.ResponseWriter, r *http.Request, target any) error {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
	if err != nil {
		return domain.Invalid
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || fields == nil {
		return domain.Invalid
	}
	for _, field := range fields {
		if bytes.Equal(bytes.TrimSpace(field), []byte("null")) {
			return domain.Invalid
		}
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(target) != nil {
		return domain.Invalid
	}
	return nil
}
func timestamp(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }
func optionalTime(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := timestamp(*t)
	return &s
}
func pagination(p usecase.Page, more bool) dto.Meta {
	return dto.Meta{Page: p.Number, Limit: p.Limit, HasMore: more}
}
