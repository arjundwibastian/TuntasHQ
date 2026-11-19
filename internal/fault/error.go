package fault

import (
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

type Error struct {
	Status  int      `json:"-"`
	Code    string   `json:"code"`
	Message string   `json:"message"`
	Fields  []string `json:"fields,omitempty"`
}

func (e *Error) Error() string { return e.Code }
func New(status int, code, message string) *Error {
	return &Error{Status: status, Code: code, Message: message}
}
func Invalid(fields ...string) *Error {
	if len(fields) == 0 {
		fields = []string{""}
	}
	return &Error{Status: 400, Code: "INVALID_INPUT", Message: "Invalid request input", Fields: fields}
}
func Code(err error) string {
	var app *Error
	if errors.As(err, &app) {
		return app.Code
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		return pg.Code
	}
	return "INTERNAL_ERROR"
}
