package retry

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/gokoda/core/errs"
)

var fast = WithBackoff(Backoff{Initial: time.Microsecond, Max: time.Microsecond})

func counting(errsToReturn ...error) (func(context.Context) error, *int) {
	n := 0
	return func(context.Context) error {
		n++
		if n <= len(errsToReturn) {
			return errsToReturn[n-1]
		}
		return nil
	}, &n
}

func TestSucceedsAfterRetries(t *testing.T) {
	fn, n := counting(io.ErrUnexpectedEOF, errs.Unavailable("down"))
	if err := Do(context.Background(), fn, fast); err != nil {
		t.Fatal(err)
	}
	if *n != 3 {
		t.Errorf("calls = %d, want 3", *n)
	}
}

func TestStopsAfterAttempts(t *testing.T) {
	last := errors.New("third")
	fn, n := counting(errors.New("1"), errors.New("2"), last, errors.New("4"))
	err := Do(context.Background(), fn, fast)
	if err != last || *n != 3 {
		t.Fatalf("err = %v, calls = %d", err, *n)
	}
	fn, n = counting(errors.New("1"), errors.New("2"), errors.New("3"), errors.New("4"))
	if err := Do(context.Background(), fn, fast, Attempts(0)); err != nil || *n != 5 {
		t.Fatalf("unlimited: err = %v, calls = %d", err, *n)
	}
}

func TestDoesNotRetryNonRetryableKinds(t *testing.T) {
	for _, e := range []error{errs.Invalid("x"), errs.NotFound("x"), errs.Conflict("x"), errs.Forbidden("x"), context.Canceled} {
		fn, n := counting(e, e)
		if err := Do(context.Background(), fn, fast); err != e || *n != 1 {
			t.Errorf("%v: err = %v, calls = %d", e, err, *n)
		}
	}
}

func TestPermanent(t *testing.T) {
	cause := errs.Unavailable("would normally retry")
	fn, n := counting(Permanent(cause))
	err := Do(context.Background(), fn, fast)
	if err != cause || *n != 1 {
		t.Fatalf("err = %v (%T), calls = %d", err, err, *n)
	}
	if Permanent(nil) != nil {
		t.Error("Permanent(nil) should be nil")
	}
	if Permanent(io.EOF).Error() != "EOF" || !errors.Is(Permanent(io.EOF), io.EOF) {
		t.Error("Permanent should keep the message and unwrap")
	}
}

func TestCustomPredicate(t *testing.T) {
	fn, n := counting(errs.Conflict("version changed"))
	if err := Do(context.Background(), fn, fast, If(func(err error) bool { return errs.Is(err, errs.KindConflict) })); err != nil || *n != 2 {
		t.Fatalf("err = %v, calls = %d", err, *n)
	}
}

func TestContextEndsWhileWaiting(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	boom := errs.Unavailable("down")
	start := time.Now()
	err := Do(ctx, func(context.Context) error { return boom }, WithBackoff(Backoff{Initial: time.Hour}))
	if time.Since(start) > time.Second {
		t.Fatal("Do kept waiting after the context ended")
	}
	if !errors.Is(err, boom) || !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v", err)
	}
	if !errs.Is(err, errs.KindUnavailable) {
		t.Error("kind should survive the join")
	}
}

func TestBackoffDelay(t *testing.T) {
	b := Backoff{Initial: 100 * time.Millisecond, Max: time.Second, Multiplier: 2}
	want := []time.Duration{100, 200, 400, 800, 1000, 1000}
	for i, w := range want {
		if got := b.Delay(i + 1); got != w*time.Millisecond {
			t.Errorf("Delay(%d) = %v, want %v", i+1, got, w*time.Millisecond)
		}
	}
	if b.Delay(0) != 100*time.Millisecond {
		t.Error("Delay(0) should act as the first retry")
	}
	if b.Delay(1_000_000) != time.Second {
		t.Error("huge failure counts should stay capped")
	}
}

func TestBackoffJitterAndDefaults(t *testing.T) {
	b := Backoff{Initial: 100 * time.Millisecond, Max: time.Second, Jitter: 0.5}
	for range 200 {
		d := b.Delay(1)
		if d < 50*time.Millisecond || d > 150*time.Millisecond {
			t.Fatalf("jittered delay %v outside ±50%%", d)
		}
	}
	if d := (Backoff{}).Delay(1); d < 80*time.Millisecond || d > 120*time.Millisecond {
		t.Errorf("zero Backoff delay = %v, want ~100ms", d)
	}
	if d := (Backoff{Jitter: -1, Initial: time.Millisecond}).Delay(1); d != time.Millisecond {
		t.Errorf("negative jitter should be ignored, got %v", d)
	}
}
