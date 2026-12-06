package errs

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"testing"
)

func TestConstructorsSetKind(t *testing.T) {
	tests := []struct {
		err  *Error
		kind Kind
		http int
	}{
		{Invalid("x"), KindInvalid, http.StatusBadRequest},
		{NotFound("x"), KindNotFound, http.StatusNotFound},
		{Conflict("x"), KindConflict, http.StatusConflict},
		{Precondition("x"), KindPrecondition, http.StatusUnprocessableEntity},
		{Unauthenticated("x"), KindUnauthenticated, http.StatusUnauthorized},
		{Forbidden("x"), KindForbidden, http.StatusForbidden},
		{Exhausted("x"), KindExhausted, http.StatusTooManyRequests},
		{Unavailable("x"), KindUnavailable, http.StatusServiceUnavailable},
	}
	for _, tt := range tests {
		if tt.err.Kind != tt.kind {
			t.Errorf("%v: kind %v, want %v", tt.err, tt.err.Kind, tt.kind)
		}
		if got := HTTPStatus(tt.err); got != tt.http {
			t.Errorf("HTTPStatus(%v) = %d, want %d", tt.kind, got, tt.http)
		}
	}
	if got := HTTPStatus(io.EOF); got != http.StatusInternalServerError {
		t.Errorf("HTTPStatus(plain) = %d", got)
	}
}

func TestMessageFormatting(t *testing.T) {
	if got := Invalid("amount %d too low", 5).Message; got != "amount 5 too low" {
		t.Errorf("formatted message = %q", got)
	}
	if got := Invalid("100% literal").Message; got != "100% literal" {
		t.Errorf("message without args = %q", got)
	}
}

func TestWrap(t *testing.T) {
	if Wrap(nil, KindUnavailable, "db down") != nil {
		t.Fatal("Wrap(nil) should be nil")
	}
	cause := io.ErrUnexpectedEOF
	err := Wrap(cause, KindUnavailable, "payments are unavailable")
	if !errors.Is(err, cause) {
		t.Error("Wrap does not unwrap to the cause")
	}
	if !Is(err, KindUnavailable) {
		t.Error("Is(Wrap(...), KindUnavailable) = false")
	}
	if got := err.Error(); got != "payments are unavailable: unexpected EOF" {
		t.Errorf("Error() = %q", got)
	}
	if got := Message(err); got != "payments are unavailable" {
		t.Errorf("Message() = %q, must not leak the cause", got)
	}
}

func TestKindThroughFmtWrapping(t *testing.T) {
	err := fmt.Errorf("approve payrun: %w", NotFound("payrun not found"))
	if KindOf(err) != KindNotFound || !Is(err, KindNotFound) {
		t.Errorf("KindOf = %v", KindOf(err))
	}
	if Is(nil, KindUnknown) {
		t.Error("Is(nil, ...) should be false")
	}
}

func TestCodeAndDetails(t *testing.T) {
	base := Precondition("balance too low")
	err := base.WithCode("insufficient_funds").WithDetail("needed", "500").WithDetail("have", "200")
	if base.Code != "" || base.Details != nil {
		t.Error("WithCode/WithDetail modified the receiver")
	}
	if Code(err) != "insufficient_funds" {
		t.Errorf("Code = %q", Code(err))
	}
	if err.Details["needed"] != "500" || err.Details["have"] != "200" {
		t.Errorf("Details = %v", err.Details)
	}
	branch := err.WithDetail("x", "y")
	if _, ok := err.Details["x"]; ok {
		t.Error("WithDetail shares the details map with its source")
	}
	_ = branch
	if Code(NotFound("x")) != "not_found" {
		t.Errorf("Code without explicit code = %q", Code(NotFound("x")))
	}
	if Code(io.EOF) != "unknown" {
		t.Errorf("Code(plain) = %q", Code(io.EOF))
	}
}

func TestMessage(t *testing.T) {
	if got := Message(io.EOF); got != "internal error" {
		t.Errorf("Message(plain) = %q", got)
	}
	if got := Message(&Error{Kind: KindForbidden}); got != "forbidden" {
		t.Errorf("Message(no message) = %q", got)
	}
	if got := (&Error{Kind: KindConflict}).Error(); got != "conflict" {
		t.Errorf("Error() without message = %q", got)
	}
}

func TestKindString(t *testing.T) {
	if KindNotFound.String() != "not_found" || Kind(200).String() != "unknown" {
		t.Error("Kind.String mismatch")
	}
}
