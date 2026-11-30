package domain

import "errors"

var (
	Invalid            = errors.New("invalid input")
	Unauthorized       = errors.New("unauthorized")
	Forbidden          = errors.New("forbidden")
	Missing            = errors.New("not found")
	Conflict           = errors.New("conflict")
	Unavailable        = errors.New("unavailable")
	Limited            = errors.New("too many attempts")
	DraftWriteRejected = errors.New("draft write violated storage integrity")
)
