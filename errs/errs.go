// Package errs gives errors a kind (invalid, not found, conflict and so on),
// so transports turn them into the right status code without knowing the
// domain, and callers can decide what to do without matching strings.
//
//	if amount <= 0 {
//		return errs.Invalid("amount must be positive, got %d", amount).WithCode("amount_not_positive")
//	}
//
// An Error's Message is safe to show to callers; the wrapped cause is not.
// Adapters in github.com/gokoda/plug translate driver errors into kinds, and the
// HTTP and gRPC servers turn kinds into status codes.
package errs

import (
	"errors"
	"fmt"
	"maps"
	"net/http"
)

// Kind classifies an error by what the caller should do about it.
type Kind uint8

const (
	KindUnknown         Kind = iota // a bug or an unexpected failure
	KindInvalid                     // the input is malformed; fix the request
	KindNotFound                    // the thing asked for does not exist
	KindConflict                    // it already exists, or changed since it was read
	KindPrecondition                // valid input, but the current state forbids it (a business rule)
	KindUnauthenticated             // the caller is not signed in
	KindForbidden                   // the caller may not do this
	KindExhausted                   // a rate limit or quota ran out; retry later
	KindUnavailable                 // a dependency is down; retrying may help
)

var kindNames = [...]string{
	"unknown", "invalid", "not_found", "conflict", "precondition",
	"unauthenticated", "forbidden", "exhausted", "unavailable",
}

// String returns the kind's snake_case name, such as "not_found".
func (k Kind) String() string {
	if int(k) < len(kindNames) {
		return kindNames[k]
	}
	return kindNames[KindUnknown]
}

// Error is an error with a kind, an optional machine-readable code, a
// message that is safe to show callers, optional details, and an optional
// cause that is never shown.
type Error struct {
	Kind    Kind
	Code    string            // stable identifier for clients, e.g. "insufficient_funds"
	Message string            // safe to show to the caller
	Details map[string]string // extra safe context, e.g. {"field": "amount"}
	Err     error             // the underlying cause; logged, never shown
}

// Error returns the message followed by the cause, for logs.
func (e *Error) Error() string {
	msg := e.Message
	if msg == "" {
		msg = e.Kind.String()
	}
	if e.Err != nil {
		return msg + ": " + e.Err.Error()
	}
	return msg
}

// Unwrap returns the cause.
func (e *Error) Unwrap() error { return e.Err }

// WithCode returns a copy of e with a machine-readable code.
func (e *Error) WithCode(code string) *Error {
	c := e.clone()
	c.Code = code
	return c
}

// WithDetail returns a copy of e with one more detail.
func (e *Error) WithDetail(key, value string) *Error {
	c := e.clone()
	c.Details = maps.Clone(e.Details)
	if c.Details == nil {
		c.Details = make(map[string]string, 1)
	}
	c.Details[key] = value
	return c
}

func (e *Error) clone() *Error {
	c := *e
	return &c
}

// New returns an Error of the given kind. The message is formatted with
// fmt.Sprintf when args are given and used as is otherwise.
func New(kind Kind, format string, args ...any) *Error {
	return &Error{Kind: kind, Message: sprintf(format, args)}
}

// Wrap returns an Error of the given kind around err, or nil if err is nil.
// The message is what callers see; err is kept for logs.
func Wrap(err error, kind Kind, format string, args ...any) error {
	if err == nil {
		return nil
	}
	return &Error{Kind: kind, Message: sprintf(format, args), Err: err}
}

// Invalid returns an Error of KindInvalid.
func Invalid(format string, args ...any) *Error { return New(KindInvalid, format, args...) }

// NotFound returns an Error of KindNotFound.
func NotFound(format string, args ...any) *Error { return New(KindNotFound, format, args...) }

// Conflict returns an Error of KindConflict.
func Conflict(format string, args ...any) *Error { return New(KindConflict, format, args...) }

// Precondition returns an Error of KindPrecondition.
func Precondition(format string, args ...any) *Error { return New(KindPrecondition, format, args...) }

// Unauthenticated returns an Error of KindUnauthenticated.
func Unauthenticated(format string, args ...any) *Error {
	return New(KindUnauthenticated, format, args...)
}

// Forbidden returns an Error of KindForbidden.
func Forbidden(format string, args ...any) *Error { return New(KindForbidden, format, args...) }

// Exhausted returns an Error of KindExhausted.
func Exhausted(format string, args ...any) *Error { return New(KindExhausted, format, args...) }

// Unavailable returns an Error of KindUnavailable.
func Unavailable(format string, args ...any) *Error { return New(KindUnavailable, format, args...) }

// As returns the first *Error in err's chain.
func As(err error) (*Error, bool) {
	var e *Error
	ok := errors.As(err, &e)
	return e, ok
}

// KindOf returns the kind of the first *Error in err's chain, or KindUnknown.
func KindOf(err error) Kind {
	if e, ok := As(err); ok {
		return e.Kind
	}
	return KindUnknown
}

// Is reports whether err is non-nil and its kind is kind.
func Is(err error, kind Kind) bool { return err != nil && KindOf(err) == kind }

// Message returns what may be shown to a caller: the Error's message, or a
// generic text for errors without one.
func Message(err error) string {
	if e, ok := As(err); ok && e.Message != "" {
		return e.Message
	}
	if e, ok := As(err); ok && e.Kind != KindUnknown {
		return e.Kind.String()
	}
	return "internal error"
}

// Code returns the machine-readable code of err, or its kind's name when it
// has none.
func Code(err error) string {
	if e, ok := As(err); ok && e.Code != "" {
		return e.Code
	}
	return KindOf(err).String()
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
	case KindPrecondition:
		return http.StatusUnprocessableEntity
	case KindUnauthenticated:
		return http.StatusUnauthorized
	case KindForbidden:
		return http.StatusForbidden
	case KindExhausted:
		return http.StatusTooManyRequests
	case KindUnavailable:
		return http.StatusServiceUnavailable
	default:
		return http.StatusInternalServerError
	}
}

func sprintf(format string, args []any) string {
	if len(args) == 0 {
		return format
	}
	return fmt.Sprintf(format, args...)
}
