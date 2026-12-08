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

// ValidationError carries only public, field-specific guidance. It never includes
// raw database errors, credentials or values the caller is not allowed to read.
type ValidationError struct {
	Fields map[string]string
	Cause  error
}

func (e *ValidationError) Error() string { return e.Cause.Error() }
func (e *ValidationError) Unwrap() error { return e.Cause }
func InvalidFields(fields map[string]string) error {
	return &ValidationError{Fields: fields, Cause: ErrInvalid}
}
func ConflictFields(fields map[string]string) error {
	return &ValidationError{Fields: fields, Cause: ErrConflict}
}
func ProtectedFields(fields map[string]string) error {
	return &ValidationError{Fields: fields, Cause: ErrProtected}
}
