package errs_test

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	"gokoda.dev/core/errs"
)

func TestKindSurvivesWrapping(t *testing.T) {
	base := errs.NotFound("people.Get", "employee not found")
	wrapped := fmt.Errorf("loading payrun: %w", base)

	if !errs.Is(wrapped, errs.KindNotFound) {
		t.Fatalf("KindOf = %v, want not_found", errs.KindOf(wrapped))
	}
	if got := errs.HTTPStatus(wrapped); got != http.StatusNotFound {
		t.Fatalf("HTTPStatus = %d, want 404", got)
	}
}

func TestSafeMessageHidesCauses(t *testing.T) {
	cause := errors.New("pq: connection refused at 10.0.0.5")
	err := errs.Wrap(cause, errs.KindUnavailable, "store.Save", "")

	if got := errs.SafeMessage(err); got != "internal error" {
		t.Fatalf("SafeMessage = %q, want the generic text", got)
	}
	if !errors.Is(err, cause) {
		t.Fatal("cause should stay reachable with errors.Is")
	}
}

func TestPlainErrorsAreUnknown(t *testing.T) {
	if got := errs.HTTPStatus(errors.New("boom")); got != http.StatusInternalServerError {
		t.Fatalf("HTTPStatus = %d, want 500", got)
	}
}
