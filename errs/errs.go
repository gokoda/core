// Package errs gives errors a kind (not found, invalid, conflict and so on),
// so transports can turn them into the right status code without knowing the
// domain.
package errs

import (
	"errors"
	"fmt"
	"net/http"
)

// Kind classifies an error by what the caller should do about it.
type Kind uint8

const (
	KindUnknown         Kind = iota // a bug or an unexpected failure
	KindInvalid                     // the request is malformed or breaks a rule
	KindNotFound                    // the thing asked for does not exist
	KindConflict                    // the state changed, or the thing already exists
	KindUnauthenticated             // the caller is not signed in
	KindForbidden                   // the caller may not do this
	KindUnavailable                 // a dependency is down; retrying may help
)

var kindNames = [...]string{"unknown", "invalid", "not_found", "conflict", "unauthenticated", "forbidden", "unavailable"}

func (k Kind) String() string {
	if int(k) < len(kindNames) {
		return kindNames[k]
	}
	return "unknown"
}

// Error is an error with a kind, an operation name and a safe message.
type Error struct {
	Kind    Kind
	Op      string // where it happened, e.g. "payrun.Approve"
	Message string // safe to show to the caller
	Err     error  // the underlying cause, if any; never shown to callers
}

func (e *Error) Error() string {
	msg := e.Message
	if msg == "" {
		msg = e.Kind.String()
	}
	switch {
	case e.Op != "" && e.Err != nil:
		return fmt.Sprintf("%s: %s: %v", e.Op, msg, e.Err)
	case e.Op != "":
		return fmt.Sprintf("%s: %s", e.Op, msg)
	case e.Err != nil:
		return fmt.Sprintf("%s: %v", msg, e.Err)
	default:
		return msg
	}
}

func (e *Error) Unwrap() error { return e.Err }

// E builds an Error.
func E(kind Kind, op, message string) *Error {
	return &Error{Kind: kind, Op: op, Message: message}
}

// Wrap builds an Error around a cause.
func Wrap(err error, kind Kind, op, message string) *Error {
	return &Error{Kind: kind, Op: op, Message: message, Err: err}
}

// Invalid, NotFound, Conflict and Forbidden are shorthands for E.
func Invalid(op, message string) *Error   { return E(KindInvalid, op, message) }
func NotFound(op, message string) *Error  { return E(KindNotFound, op, message) }
func Conflict(op, message string) *Error  { return E(KindConflict, op, message) }
func Forbidden(op, message string) *Error { return E(KindForbidden, op, message) }

// KindOf returns the kind of the first *Error in err's chain, or KindUnknown.
func KindOf(err error) Kind {
	var e *Error
	if errors.As(err, &e) {
		return e.Kind
	}
	return KindUnknown
}

// Is reports whether err's chain holds an *Error of the given kind.
func Is(err error, kind Kind) bool { return err != nil && KindOf(err) == kind }

// SafeMessage returns the message that may be shown to a caller: the
// Error's Message, or a generic text for unknown errors.
func SafeMessage(err error) string {
	var e *Error
	if errors.As(err, &e) && e.Message != "" {
		return e.Message
	}
	return "internal error"
}

// HTTPStatus maps an error to an HTTP status code.
func HTTPStatus(err error) int {
	switch KindOf(err) {
	case KindInvalid:
		return http.StatusBadRequest
	case KindNotFound:
		return http.StatusNotFound
	case KindConflict:
		return http.StatusConflict
	case KindUnauthenticated:
		return http.StatusUnauthorized
	case KindForbidden:
		return http.StatusForbidden
	case KindUnavailable:
		return http.StatusServiceUnavailable
	default:
		return http.StatusInternalServerError
	}
}
