package app

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/gokoda/core/log"
)

// recorder logs lifecycle calls in order.
type recorder struct {
	mu    sync.Mutex
	calls []string
}

func (r *recorder) add(s string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, s)
}

func (r *recorder) String() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return strings.Join(r.calls, " ")
}

func comp(r *recorder, name string, startErr error) Component {
	return Func(name,
		func(context.Context) error { r.add("start:" + name); return startErr },
		func(context.Context) error { r.add("stop:" + name); return nil })
}

func quietApp(opts ...Option) (*App, *bytes.Buffer) {
	var buf bytes.Buffer
	opts = append([]Option{WithLogger(log.New(log.Config{Output: &buf})), WithSignals()}, opts...)
	return New("test", opts...), &buf
}

func runAsync(a *App, ctx context.Context) <-chan error {
	ch := make(chan error, 1)
	go func() { ch <- a.Run(ctx) }()
	return ch
}

func waitRunning(t *testing.T, a *App) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for a.state.Load() != stateRunning {
		if time.Now().After(deadline) {
			t.Fatal("app never reached running")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestStartsInOrderStopsInReverse(t *testing.T) {
	var r recorder
	a, _ := quietApp()
	a.Add(comp(&r, "db", nil), comp(&r, "bus", nil))
	a.Add(comp(&r, "http", nil))

	ctx, cancel := context.WithCancel(context.Background())
	done := runAsync(a, ctx)
	waitRunning(t, a)
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	want := "start:db start:bus start:http stop:http stop:bus stop:db"
	if r.String() != want {
		t.Errorf("calls = %s\nwant    %s", r.String(), want)
	}
}

func TestStartFailureStopsOnlyStarted(t *testing.T) {
	var r recorder
	a, _ := quietApp()
	boom := errors.New("boom")
	a.Add(comp(&r, "db", nil), comp(&r, "bus", boom), comp(&r, "http", nil))

	err := a.Run(context.Background())
	if !errors.Is(err, boom) || !strings.Contains(err.Error(), "start bus") {
		t.Fatalf("err = %v", err)
	}
	if r.String() != "start:db start:bus stop:db" {
		t.Errorf("calls = %s", r.String())
	}
}

func TestFailFromComponentShutsDown(t *testing.T) {
	var r recorder
	a, _ := quietApp()
	boom := errors.New("consumer crashed")
	a.Add(comp(&r, "db", nil), Func("consumer", func(ctx context.Context) error {
		go func() { time.Sleep(10 * time.Millisecond); Fail(ctx, boom); Fail(ctx, errors.New("second")) }()
		return nil
	}, nil))

	err := a.Run(context.Background())
	if !errors.Is(err, boom) || strings.Contains(err.Error(), "second") {
		t.Fatalf("err = %v, want only the first failure", err)
	}
	if r.String() != "start:db stop:db" {
		t.Errorf("calls = %s", r.String())
	}
}

func TestStopErrorsAreJoined(t *testing.T) {
	a, _ := quietApp()
	e1, e2 := errors.New("e1"), errors.New("e2")
	a.Add(Func("a", nil, func(context.Context) error { return e1 }),
		Func("b", nil, func(context.Context) error { return e2 }))
	ctx, cancel := context.WithCancel(context.Background())
	done := runAsync(a, ctx)
	waitRunning(t, a)
	cancel()
	err := <-done
	if !errors.Is(err, e1) || !errors.Is(err, e2) {
		t.Fatalf("err = %v", err)
	}
}

func TestStopContextHasDeadlineAndStartContextOutlivesStops(t *testing.T) {
	a, _ := quietApp(WithStopTimeout(time.Second))
	var startCtx context.Context
	var hadDeadline, startCtxAliveDuringStop bool
	a.Add(Func("db", nil, func(ctx context.Context) error {
		startCtxAliveDuringStop = startCtx.Err() == nil
		return nil
	}))
	a.Add(Func("x",
		func(ctx context.Context) error { startCtx = ctx; return nil },
		func(ctx context.Context) error { _, hadDeadline = ctx.Deadline(); return nil }))

	ctx, cancel := context.WithCancel(context.Background())
	done := runAsync(a, ctx)
	waitRunning(t, a)
	cancel()
	<-done
	if !hadDeadline {
		t.Error("Stop context has no deadline")
	}
	if !startCtxAliveDuringStop {
		t.Error("start context was cancelled before components stopped")
	}
	if startCtx.Err() == nil {
		t.Error("start context should be cancelled after Run returns")
	}
}

func TestStartContextCarriesLogger(t *testing.T) {
	a, buf := quietApp()
	a.Add(Func("x", func(ctx context.Context) error {
		log.Info(ctx, "hello from start")
		return errors.New("stop now")
	}, nil))
	_ = a.Run(context.Background())
	out := buf.String()
	if !strings.Contains(out, `"msg":"hello from start"`) || !strings.Contains(out, `"service":"test"`) {
		t.Errorf("log = %s", out)
	}
}

func TestSignalTriggersShutdown(t *testing.T) {
	a, _ := quietApp(WithSignals(syscall.SIGUSR1))
	done := runAsync(a, context.Background())
	waitRunning(t, a)
	if err := syscall.Kill(syscall.Getpid(), syscall.SIGUSR1); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("signal did not stop the app")
	}
}

func TestRunTwice(t *testing.T) {
	a, _ := quietApp()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_ = a.Run(ctx)
	if err := a.Run(ctx); err == nil {
		t.Error("second Run should fail")
	}
}

func TestFailOutsideAppLogs(t *testing.T) {
	var buf bytes.Buffer
	ctx := log.WithContext(context.Background(), log.New(log.Config{Output: &buf}))
	Fail(ctx, errors.New("lost"))
	Fail(ctx, nil)
	if !strings.Contains(buf.String(), "outside a running app") || strings.Count(buf.String(), "\n") != 1 {
		t.Errorf("log = %s", buf.String())
	}
}

type checked struct {
	Component
	err error
}

func (c checked) Check(context.Context) error { return c.err }

func TestHealthReadinessFollowsLifecycle(t *testing.T) {
	a, _ := quietApp()
	ctx := context.Background()
	if a.Health().Check(ctx).OK() {
		t.Error("ready before Run")
	}

	var r recorder
	var duringStop bool
	a.Add(checked{Component: comp(&r, "db", nil)})
	a.Add(Func("probe", nil, func(ctx context.Context) error {
		duringStop = a.Health().Check(ctx).OK()
		return nil
	}))
	runCtx, cancel := context.WithCancel(ctx)
	done := runAsync(a, runCtx)
	waitRunning(t, a)
	rep := a.Health().Check(ctx)
	if !rep.OK() || rep.Checks["db"].Status != "up" || rep.Checks["app"].Status != "up" {
		t.Errorf("running report = %+v", rep)
	}
	cancel()
	<-done
	if duringStop {
		t.Error("ready while stopping")
	}
}

func TestComponentCheckFailureShowsInHealth(t *testing.T) {
	a, _ := quietApp()
	var r recorder
	a.Add(checked{Component: comp(&r, "db", nil), err: errors.New("down")})
	if f := a.Health().Check(context.Background()).Failed(); strings.Join(f, ",") != "app,db" {
		t.Errorf("Failed = %v", f)
	}
}

func TestDefaults(t *testing.T) {
	a := New("svc")
	if a.Logger() == nil || a.version == "" || a.stopTimeout != 15*time.Second || len(a.signals) != 2 {
		t.Errorf("defaults = %+v", a)
	}
	if New("svc", WithVersion("1.2.3")).version != "1.2.3" {
		t.Error("WithVersion ignored")
	}
}

func TestShutdownRequestedDuringStartStopsStarting(t *testing.T) {
	var r recorder
	a, _ := quietApp()
	ctx, cancel := context.WithCancel(context.Background())
	a.Add(comp(&r, "db", nil), Func("slow", func(context.Context) error { cancel(); return nil }, nil), comp(&r, "http", nil))
	if err := a.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if r.String() != "start:db stop:db" {
		t.Errorf("calls = %s; http should never start", r.String())
	}
}

func TestBanner(t *testing.T) {
	var buf bytes.Buffer
	a := New("payroll", WithVersion("v1.2.3"), WithLogger(slog.New(slog.DiscardHandler)), WithBanner(&buf, false), WithSignals())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_ = a.Run(ctx)
	got := buf.String()
	for _, want := range []string{`/ ___| ___ | |`, "payroll · v1.2.3 · go", "Go + okada"} {
		if !strings.Contains(got, want) {
			t.Errorf("banner %q\nlacks %q", got, want)
		}
	}
}

func TestEnvironmentLabelsBannerAndLogs(t *testing.T) {
	var banner, logs bytes.Buffer
	a := New("payroll", WithVersion("v1.2.3"), WithEnvironment("prod"),
		WithLogger(log.New(log.Config{Output: &logs})), WithBanner(&banner, false), WithSignals())
	if a.Environment() != "prod" {
		t.Errorf("Environment() = %q", a.Environment())
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_ = a.Run(ctx)
	if !strings.Contains(banner.String(), "payroll · v1.2.3 · env prod · go") {
		t.Errorf("banner = %q", banner.String())
	}
	if !strings.Contains(logs.String(), `"environment":"prod"`) {
		t.Errorf("logs = %q", logs.String())
	}
}
