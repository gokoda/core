// Package schedule runs recurring jobs as app components:
//
//	a.Add(
//		schedule.Every("expire-holds", time.Minute, expireHolds),
//		schedule.Daily("payroll-close", "02:30", closePayroll,
//			schedule.In(freetown), schedule.Singleton(db)), // one replica runs it
//	)
//
// Runs of one job never overlap: a run that takes longer than the interval
// delays the next one. A job's error or panic is logged and the schedule
// carries on; it never stops the app. With Singleton, each run first takes
// a lock (for example *pg.DB's advisory lock), so only one replica does the
// work.
package schedule

import (
	"context"
	"fmt"
	"math/rand/v2"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/gokoda/core/app"
	"github.com/gokoda/core/log"
)

// Job is the work a schedule runs.
type Job func(ctx context.Context) error

// Locker takes a named lock without waiting. *pg.DB implements it.
type Locker interface {
	TryLock(ctx context.Context, key string) (release func(), ok bool, err error)
}

// Option configures a schedule.
type Option func(*options)

type options struct {
	immediately bool
	jitter      float64
	timeout     time.Duration
	locker      Locker
	loc         *time.Location
}

// Immediately runs the job once at start, before the first interval.
func Immediately() Option { return func(o *options) { o.immediately = true } }

// WithJitter spreads each wait by up to ±fraction (0.1 = ±10%), so replicas
// don't all fire together.
func WithJitter(fraction float64) Option { return func(o *options) { o.jitter = fraction } }

// WithTimeout bounds each run.
func WithTimeout(d time.Duration) Option { return func(o *options) { o.timeout = d } }

// Singleton makes each run take the lock "schedule:<name>" first and skip
// the run if another replica holds it.
func Singleton(l Locker) Option { return func(o *options) { o.locker = l } }

// In sets the time zone Daily times are in (default UTC).
func In(loc *time.Location) Option { return func(o *options) { o.loc = loc } }

// Every runs job every interval, starting one interval after the app starts
// (or at start with Immediately).
func Every(name string, interval time.Duration, job Job, opts ...Option) app.Component {
	if interval <= 0 {
		panic(fmt.Sprintf("schedule.Every(%q): interval must be positive", name))
	}
	o := collect(opts)
	return app.Worker(name, func(ctx context.Context) error {
		return loop(ctx, name, job, o, func(time.Time) time.Duration { return interval })
	})
}

// Daily runs job every day at hh:mm (24-hour clock) in the zone set with In.
// It panics if at is not a valid "15:04" time.
func Daily(name, at string, job Job, opts ...Option) app.Component {
	h, m, err := parseClock(at)
	if err != nil {
		panic(fmt.Sprintf("schedule.Daily(%q): %v", name, err))
	}
	o := collect(opts)
	if o.loc == nil {
		o.loc = time.UTC
	}
	return app.Worker(name, func(ctx context.Context) error {
		return loop(ctx, name, job, o, func(now time.Time) time.Duration { return untilNext(now.In(o.loc), h, m) })
	})
}

func collect(opts []Option) options {
	var o options
	for _, fn := range opts {
		fn(&o)
	}
	return o
}

// loop waits, runs, and repeats until ctx ends.
func loop(ctx context.Context, name string, job Job, o options, wait func(now time.Time) time.Duration) error {
	ctx = log.With(ctx, "schedule", name)
	if o.immediately {
		run(ctx, name, job, o)
	}
	for {
		d := wait(time.Now())
		if o.jitter > 0 {
			d = time.Duration(float64(d) * (1 + o.jitter*(2*rand.Float64()-1)))
		}
		t := time.NewTimer(max(d, 0))
		select {
		case <-ctx.Done():
			t.Stop()
			return nil
		case <-t.C:
		}
		run(ctx, name, job, o)
	}
}

// run runs the job once, with the lock and timeout, logging failures.
func run(ctx context.Context, name string, job Job, o options) {
	if o.locker != nil {
		release, ok, err := o.locker.TryLock(ctx, "schedule:"+name)
		if err != nil {
			log.Warn(ctx, "scheduled job skipped: cannot take its lock", "err", err)
			return
		}
		if !ok {
			log.Debug(ctx, "scheduled job skipped: another replica is running it")
			return
		}
		defer release()
	}
	if o.timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, o.timeout)
		defer cancel()
	}
	start := time.Now()
	defer func() {
		if p := recover(); p != nil {
			log.Error(ctx, "scheduled job panicked", "panic", fmt.Sprint(p), "stack", string(debug.Stack()))
		}
	}()
	if err := job(ctx); err != nil {
		log.Error(ctx, "scheduled job failed", "err", err, "took", time.Since(start))
		return
	}
	log.Debug(ctx, "scheduled job done", "took", time.Since(start))
}

func parseClock(s string) (h, m int, err error) {
	hs, ms, ok := strings.Cut(s, ":")
	if ok {
		h, err = strconv.Atoi(hs)
		if err == nil {
			m, err = strconv.Atoi(ms)
		}
	}
	if !ok || err != nil || h < 0 || h > 23 || m < 0 || m > 59 || len(ms) != 2 {
		return 0, 0, fmt.Errorf("%q is not a 24-hour hh:mm time", s)
	}
	return h, m, nil
}

// untilNext returns the wait from now to the next hh:mm in now's zone.
func untilNext(now time.Time, h, m int) time.Duration {
	next := time.Date(now.Year(), now.Month(), now.Day(), h, m, 0, 0, now.Location())
	if !next.After(now) {
		next = next.AddDate(0, 0, 1)
	}
	return next.Sub(now)
}
