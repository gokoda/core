package schedule

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gokoda/core/app"
	"github.com/gokoda/core/log"
)

func startCtx(buf *bytes.Buffer) context.Context {
	return log.WithContext(context.Background(), log.New(log.Config{Output: buf, Level: "debug"}))
}

func runFor(t *testing.T, c app.Component, ctx context.Context, d time.Duration) {
	t.Helper()
	if err := c.Start(ctx); err != nil {
		t.Fatal(err)
	}
	time.Sleep(d)
	sctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := c.Stop(sctx); err != nil {
		t.Fatal(err)
	}
}

func TestEveryRunsRepeatedlyAndSurvivesFailures(t *testing.T) {
	var buf bytes.Buffer
	var runs atomic.Int32
	job := func(ctx context.Context) error {
		switch runs.Add(1) {
		case 2:
			return errors.New("transient")
		case 3:
			panic("bug")
		}
		return nil
	}
	runFor(t, Every("tick", 20*time.Millisecond, job), startCtx(&buf), 150*time.Millisecond)
	if n := runs.Load(); n < 4 {
		t.Errorf("runs = %d; errors and panics must not stop the schedule", n)
	}
	out := buf.String()
	if !strings.Contains(out, "scheduled job failed") || !strings.Contains(out, "scheduled job panicked") || !strings.Contains(out, `"schedule":"tick"`) {
		t.Errorf("log:\n%s", out)
	}
}

func TestImmediatelyAndNoOverlap(t *testing.T) {
	var running, maxRunning, runs atomic.Int32
	job := func(ctx context.Context) error {
		n := running.Add(1)
		if n > maxRunning.Load() {
			maxRunning.Store(n)
		}
		runs.Add(1)
		time.Sleep(30 * time.Millisecond)
		running.Add(-1)
		return nil
	}
	c := Every("slow", 5*time.Millisecond, job, Immediately())
	if err := c.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	if runs.Load() != 1 {
		t.Error("Immediately should run at start")
	}
	time.Sleep(100 * time.Millisecond)
	_ = c.Stop(context.Background())
	if maxRunning.Load() != 1 {
		t.Errorf("runs overlapped: %d at once", maxRunning.Load())
	}
}

func TestTimeout(t *testing.T) {
	var sawDeadline atomic.Bool
	job := func(ctx context.Context) error {
		<-ctx.Done()
		sawDeadline.Store(errors.Is(ctx.Err(), context.DeadlineExceeded))
		return ctx.Err()
	}
	runFor(t, Every("bounded", time.Hour, job, Immediately(), WithTimeout(20*time.Millisecond)), context.Background(), 60*time.Millisecond)
	if !sawDeadline.Load() {
		t.Error("the run should be cut off by WithTimeout")
	}
}

// fakeLock grants the lock to one holder at a time.
type fakeLock struct {
	mu   sync.Mutex
	held map[string]bool
	err  error
}

func (l *fakeLock) TryLock(_ context.Context, key string) (func(), bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.err != nil {
		return func() {}, false, l.err
	}
	if l.held[key] {
		return func() {}, false, nil
	}
	l.held[key] = true
	return func() { l.mu.Lock(); delete(l.held, key); l.mu.Unlock() }, true, nil
}

func TestSingletonAcrossReplicas(t *testing.T) {
	lock := &fakeLock{held: map[string]bool{}}
	var running, maxRunning, runs atomic.Int32
	job := func(context.Context) error {
		n := running.Add(1)
		if n > maxRunning.Load() {
			maxRunning.Store(n)
		}
		runs.Add(1)
		time.Sleep(15 * time.Millisecond)
		running.Add(-1)
		return nil
	}
	replicas := []app.Component{
		Every("close", 10*time.Millisecond, job, Singleton(lock)),
		Every("close", 10*time.Millisecond, job, Singleton(lock)),
		Every("close", 10*time.Millisecond, job, Singleton(lock)),
	}
	for _, r := range replicas {
		_ = r.Start(context.Background())
	}
	time.Sleep(120 * time.Millisecond)
	for _, r := range replicas {
		_ = r.Stop(context.Background())
	}
	if maxRunning.Load() != 1 || runs.Load() == 0 {
		t.Errorf("max concurrent runs = %d over %d runs; want exactly one replica at a time", maxRunning.Load(), runs.Load())
	}

	var buf bytes.Buffer
	broken := &fakeLock{held: map[string]bool{}, err: errors.New("db down")}
	ran := atomic.Bool{}
	runFor(t, Every("x", time.Hour, func(context.Context) error { ran.Store(true); return nil }, Immediately(), Singleton(broken)), startCtx(&buf), 20*time.Millisecond)
	if ran.Load() || !strings.Contains(buf.String(), "cannot take its lock") {
		t.Errorf("a lock error must skip the run: ran=%v log=%s", ran.Load(), buf.String())
	}
}

func TestUntilNextAndParseClock(t *testing.T) {
	freetown := time.FixedZone("GMT", 0)
	lagos := time.FixedZone("WAT", 3600)
	tests := []struct {
		now  time.Time
		h, m int
		want time.Duration
	}{
		{time.Date(2026, 12, 6, 1, 0, 0, 0, freetown), 2, 30, 90 * time.Minute},
		{time.Date(2026, 12, 6, 2, 30, 0, 0, freetown), 2, 30, 24 * time.Hour},
		{time.Date(2026, 12, 6, 23, 59, 0, 0, lagos), 0, 0, time.Minute},
	}
	for _, tt := range tests {
		if got := untilNext(tt.now, tt.h, tt.m); got != tt.want {
			t.Errorf("untilNext(%v, %02d:%02d) = %v, want %v", tt.now, tt.h, tt.m, got, tt.want)
		}
	}
	for _, ok := range []string{"00:00", "23:59", "7:05"} {
		if _, _, err := parseClock(ok); err != nil {
			t.Errorf("parseClock(%q): %v", ok, err)
		}
	}
	for _, bad := range []string{"24:00", "12:60", "noon", "12", "12:5", "-1:00"} {
		if _, _, err := parseClock(bad); err == nil {
			t.Errorf("parseClock(%q) should fail", bad)
		}
	}
}

func TestDailyAndPanics(t *testing.T) {
	c := Daily("close", "02:30", func(context.Context) error { return nil }, In(time.UTC), WithJitter(0.1))
	if c.Name() != "close" {
		t.Error("name")
	}
	runFor(t, c, context.Background(), 5*time.Millisecond)
	for name, fn := range map[string]func(){
		"bad interval": func() { Every("x", 0, nil) },
		"bad time":     func() { Daily("x", "25:00", nil) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s should panic", name)
				}
			}()
			fn()
		}()
	}
}
