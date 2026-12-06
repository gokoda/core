// Package retry calls a function again, with exponential backoff and
// jitter, until it succeeds, fails permanently, runs out of attempts or its
// context ends.
//
//	err := retry.Do(ctx, func(ctx context.Context) error {
//		return client.Send(ctx, msg)
//	})
//
// By default it makes 3 attempts and retries only errors worth retrying:
// those of errs kind unknown, unavailable or exhausted. Errors such as
// invalid, not found or forbidden fail at once, as does anything wrapped
// with Permanent.
package retry

import (
	"context"
	"errors"
	"math/rand/v2"
	"time"

	"github.com/gokoda/core/errs"
)

// Backoff computes the wait before each retry: Initial, then multiplied by
// Multiplier after each failure, capped at Max, then spread by ±Jitter
// (a fraction, 0.2 = ±20%) so callers don't retry in lockstep. Zero fields
// take the values of DefaultBackoff.
type Backoff struct {
	Initial    time.Duration
	Max        time.Duration
	Multiplier float64
	Jitter     float64
}

// DefaultBackoff waits about 100ms, 200ms, 400ms … up to 30s.
var DefaultBackoff = Backoff{Initial: 100 * time.Millisecond, Max: 30 * time.Second, Multiplier: 2, Jitter: 0.2}

// Delay returns the wait after the given number of failures (1 for the
// first retry).
func (b Backoff) Delay(failures int) time.Duration {
	b = b.withDefaults()
	if failures < 1 {
		failures = 1
	}
	d := float64(b.Initial)
	for i := 1; i < failures && d < float64(b.Max); i++ {
		d *= b.Multiplier
	}
	d = min(d, float64(b.Max))
	if b.Jitter > 0 {
		d *= 1 + b.Jitter*(2*rand.Float64()-1)
	}
	return time.Duration(max(d, 0))
}

func (b Backoff) withDefaults() Backoff {
	if b.Initial <= 0 {
		b.Initial = DefaultBackoff.Initial
	}
	if b.Max <= 0 {
		b.Max = DefaultBackoff.Max
	}
	if b.Multiplier < 1 {
		b.Multiplier = DefaultBackoff.Multiplier
	}
	if b.Jitter < 0 {
		b.Jitter = 0
	}
	return b
}

type settings struct {
	attempts  int
	backoff   Backoff
	retryable func(error) bool
}

// Option configures Do.
type Option func(*settings)

// Attempts sets the total number of calls, including the first (default 3).
// Zero or less means no limit: retry until success, a permanent error, or
// the context ends.
func Attempts(n int) Option { return func(s *settings) { s.attempts = n } }

// WithBackoff sets the backoff (default DefaultBackoff).
func WithBackoff(b Backoff) Option { return func(s *settings) { s.backoff = b } }

// If sets which errors are retried (default Retryable). Permanent errors
// and context errors are never retried.
func If(retryable func(error) bool) Option { return func(s *settings) { s.retryable = retryable } }

// Do calls fn until it returns nil or a non-retryable error, the attempts
// run out, or ctx ends. It returns nil on success, otherwise the last error
// from fn (unwrapped from Permanent), joined with ctx's error if ctx ended
// while waiting.
func Do(ctx context.Context, fn func(ctx context.Context) error, opts ...Option) error {
	s := settings{attempts: 3, backoff: DefaultBackoff, retryable: Retryable}
	for _, o := range opts {
		o(&s)
	}
	for attempt := 1; ; attempt++ {
		err := fn(ctx)
		if err == nil {
			return nil
		}
		var p permanent
		if errors.As(err, &p) {
			return p.err
		}
		if ctx.Err() != nil || isContextErr(err) || !s.retryable(err) {
			return err
		}
		if s.attempts > 0 && attempt >= s.attempts {
			return err
		}
		t := time.NewTimer(s.backoff.Delay(attempt))
		select {
		case <-ctx.Done():
			t.Stop()
			return errors.Join(err, ctx.Err())
		case <-t.C:
		}
	}
}

// Retryable is the default retry rule: errors of errs kind unknown,
// unavailable or exhausted are retried; every other kind is not.
func Retryable(err error) bool {
	switch errs.KindOf(err) {
	case errs.KindUnknown, errs.KindUnavailable, errs.KindExhausted:
		return true
	default:
		return false
	}
}

// Permanent wraps err so Do returns it at once without retrying. It
// returns nil for a nil err.
func Permanent(err error) error {
	if err == nil {
		return nil
	}
	return permanent{err}
}

type permanent struct{ err error }

func (p permanent) Error() string { return p.err.Error() }
func (p permanent) Unwrap() error { return p.err }

func isContextErr(err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}
