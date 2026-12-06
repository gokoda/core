package app

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestFuncNilFunctions(t *testing.T) {
	c := Func("noop", nil, nil)
	if c.Name() != "noop" || c.Start(context.Background()) != nil || c.Stop(context.Background()) != nil {
		t.Error("Func with nil functions should do nothing")
	}
}

func TestWorkerRunsUntilStopped(t *testing.T) {
	var ticks atomic.Int32
	var exited atomic.Bool
	w := Worker("ticker", func(ctx context.Context) error {
		defer exited.Store(true)
		for {
			select {
			case <-ctx.Done():
				return ctx.Err() // ignored: we're stopping
			case <-time.After(time.Millisecond):
				ticks.Add(1)
			}
		}
	})
	a, _ := quietApp()
	a.Add(w)
	ctx, cancel := context.WithCancel(context.Background())
	done := runAsync(a, ctx)
	waitRunning(t, a)
	for ticks.Load() < 3 {
		time.Sleep(time.Millisecond)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if !exited.Load() {
		t.Error("Stop returned before the worker exited")
	}
}

func TestWorkerErrorFailsApp(t *testing.T) {
	boom := errors.New("broker gone")
	a, _ := quietApp()
	a.Add(Worker("consumer", func(ctx context.Context) error { return boom }))
	err := a.Run(context.Background())
	if !errors.Is(err, boom) || !strings.Contains(err.Error(), "worker consumer") {
		t.Fatalf("err = %v", err)
	}
}

func TestWorkerPanicFailsApp(t *testing.T) {
	a, _ := quietApp()
	a.Add(Worker("bad", func(ctx context.Context) error { panic("nil map") }))
	err := a.Run(context.Background())
	if err == nil || !strings.Contains(err.Error(), "worker bad panicked: nil map") {
		t.Fatalf("err = %v", err)
	}
}

func TestWorkerReturningNilJustEnds(t *testing.T) {
	a, _ := quietApp()
	a.Add(Worker("once", func(ctx context.Context) error { return nil }))
	ctx, cancel := context.WithCancel(context.Background())
	done := runAsync(a, ctx)
	waitRunning(t, a)
	time.Sleep(10 * time.Millisecond)
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("err = %v", err)
	}
}

func TestWorkerStopTimeout(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	w := Worker("stubborn", func(ctx context.Context) error { <-release; return nil })
	if err := w.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := w.Start(context.Background()); err == nil {
		t.Error("second Start should fail")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := w.Stop(ctx); err == nil || !strings.Contains(err.Error(), "did not stop in time") {
		t.Errorf("Stop err = %v", err)
	}
}

func TestWorkerStopBeforeStart(t *testing.T) {
	if err := Worker("x", nil).Stop(context.Background()); err != nil {
		t.Error(err)
	}
}
