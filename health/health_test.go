package health

import (
	"context"
	"errors"
	"testing"
	"time"
)

func ok(context.Context) error { return nil }

func TestEmptyRegistryIsUp(t *testing.T) {
	var r Registry
	rep := r.Check(context.Background())
	if !rep.OK() || len(rep.Checks) != 0 || rep.Failed() != nil {
		t.Fatalf("report = %+v", rep)
	}
}

func TestReportCombinesChecks(t *testing.T) {
	var r Registry
	r.Add("db", ok)
	r.Add("cache", func(context.Context) error { return errors.New("connection refused") })
	r.Add("broker", func(context.Context) error { return errors.New("x") })

	rep := r.Check(context.Background())
	if rep.OK() || rep.Status != StatusDown {
		t.Fatal("report should be down")
	}
	if rep.Checks["db"].Status != StatusUp || rep.Checks["cache"].Error != "connection refused" {
		t.Errorf("checks = %+v", rep.Checks)
	}
	if f := rep.Failed(); len(f) != 2 || f[0] != "broker" || f[1] != "cache" {
		t.Errorf("Failed = %v", f)
	}
}

func TestAddReplacesAndRemove(t *testing.T) {
	var r Registry
	r.Add("db", func(context.Context) error { return errors.New("down") })
	r.Add("db", ok)
	if !r.Check(context.Background()).OK() {
		t.Error("Add did not replace the check")
	}
	r.Add("x", func(context.Context) error { return errors.New("down") })
	r.Remove("x")
	if !r.Check(context.Background()).OK() {
		t.Error("Remove did not remove the check")
	}
}

func TestChecksRunConcurrently(t *testing.T) {
	var r Registry
	for _, n := range []string{"a", "b", "c", "d"} {
		r.Add(n, func(context.Context) error { time.Sleep(100 * time.Millisecond); return nil })
	}
	start := time.Now()
	r.Check(context.Background())
	if d := time.Since(start); d > 300*time.Millisecond {
		t.Errorf("checks took %v; they should run in parallel", d)
	}
}

func TestTimeoutEvenIfCheckIgnoresContext(t *testing.T) {
	r := Registry{Timeout: 50 * time.Millisecond}
	block := make(chan struct{})
	defer close(block)
	r.Add("stuck", func(context.Context) error { <-block; return nil })
	r.Add("polite", func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() })

	start := time.Now()
	rep := r.Check(context.Background())
	if time.Since(start) > time.Second {
		t.Fatal("Check waited for a stuck check")
	}
	if rep.Checks["stuck"].Status != StatusDown || rep.Checks["polite"].Status != StatusDown {
		t.Errorf("checks = %+v", rep.Checks)
	}
}

func TestPanickingCheckIsDown(t *testing.T) {
	var r Registry
	r.Add("boom", func(context.Context) error { panic("oops") })
	rep := r.Check(context.Background())
	if rep.Checks["boom"].Status != StatusDown || rep.Checks["boom"].Error != "check panicked" {
		t.Errorf("result = %+v", rep.Checks["boom"])
	}
}

type pinger struct{ err error }

func (p pinger) Check(context.Context) error { return p.err }

func TestCheckerFitsCheck(t *testing.T) {
	var r Registry
	var c Checker = pinger{}
	r.Add("pinger", c.Check)
	if !r.Check(context.Background()).OK() {
		t.Error("Checker method value should work as a Check")
	}
}
