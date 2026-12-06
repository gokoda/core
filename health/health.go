// Package health runs named health checks concurrently and reports the
// result. An app.App owns one Registry and fills it from its components;
// the HTTP and gRPC servers in github.com/gokoda/plug serve it as /readyz and the
// gRPC health service.
//
//	var checks health.Registry
//	checks.Add("postgres", db.Ping)
//	report := checks.Check(ctx)
//	if !report.OK() { … }
package health

import (
	"context"
	"maps"
	"sort"
	"sync"
	"time"
)

// DefaultTimeout bounds each check when the Registry has no Timeout.
const DefaultTimeout = 5 * time.Second

// Check reports whether a dependency is usable. Return nil when healthy.
type Check func(ctx context.Context) error

// Checker is implemented by components that can check themselves, such as
// a database pool. app.App registers them automatically.
type Checker interface {
	Check(ctx context.Context) error
}

// Status is the outcome of a check.
type Status string

const (
	StatusUp   Status = "up"
	StatusDown Status = "down"
)

// Result is the outcome of one check.
type Result struct {
	Status   Status        `json:"status"`
	Error    string        `json:"error,omitempty"`
	Duration time.Duration `json:"duration_ns"`
}

// Report is the outcome of every check. Status is down if any check is.
type Report struct {
	Status Status            `json:"status"`
	Checks map[string]Result `json:"checks"`
}

// OK reports whether every check passed.
func (r Report) OK() bool { return r.Status == StatusUp }

// Failed returns the names of the checks that failed, sorted.
func (r Report) Failed() []string {
	var out []string
	for name, res := range r.Checks {
		if res.Status != StatusUp {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// Registry holds named checks. The zero value is ready to use and safe for
// concurrent use.
type Registry struct {
	// Timeout bounds each check; zero means DefaultTimeout.
	Timeout time.Duration

	mu     sync.RWMutex
	checks map[string]Check
}

// Add registers a check under name, replacing any check with that name.
func (r *Registry) Add(name string, c Check) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.checks == nil {
		r.checks = make(map[string]Check)
	}
	r.checks[name] = c
}

// Remove unregisters the check called name.
func (r *Registry) Remove(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.checks, name)
}

// Check runs every check concurrently, each bounded by the timeout, and
// waits for all of them. A registry with no checks reports up.
func (r *Registry) Check(ctx context.Context) Report {
	r.mu.RLock()
	checks := maps.Clone(r.checks)
	timeout := r.Timeout
	r.mu.RUnlock()
	if timeout <= 0 {
		timeout = DefaultTimeout
	}

	report := Report{Status: StatusUp, Checks: make(map[string]Result, len(checks))}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for name, check := range checks {
		wg.Go(func() {
			res := run(ctx, check, timeout)
			mu.Lock()
			defer mu.Unlock()
			report.Checks[name] = res
			if res.Status != StatusUp {
				report.Status = StatusDown
			}
		})
	}
	wg.Wait()
	return report
}

// run executes one check. A check that ignores its context and runs past
// the timeout is reported down without waiting for it.
func run(ctx context.Context, check Check, timeout time.Duration) Result {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	start := time.Now()
	done := make(chan error, 1)
	go func() {
		defer func() {
			if p := recover(); p != nil {
				done <- panicError{p}
			}
		}()
		done <- check(ctx)
	}()
	var err error
	select {
	case err = <-done:
	case <-ctx.Done():
		err = ctx.Err()
	}
	res := Result{Status: StatusUp, Duration: time.Since(start)}
	if err != nil {
		res.Status, res.Error = StatusDown, err.Error()
	}
	return res
}

type panicError struct{ v any }

func (p panicError) Error() string { return "check panicked" }
