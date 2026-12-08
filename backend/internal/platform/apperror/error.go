package apperror

import "errors"

var (
	ErrNotFound     = errors.New("not found")
	ErrProtected    = errors.New("referenced or protected object")
	ErrTooLarge     = errors.New("request body too large")
	ErrUnauthorized = errors.New("unauthorized")
	ErrForbidden    = errors.New("forbidden")
	ErrInvalid      = errors.New("invalid input")
	ErrConflict     = errors.New("conflict")
	ErrRateLimited  = errors.New("rate limited")
)
