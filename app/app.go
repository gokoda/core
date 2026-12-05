// Package app runs a service's components: it starts them in the order they
// were added, waits for a stop signal or a failure, then stops them in
// reverse order within a time limit.
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"
)

// Component is anything with a lifecycle: a server, a consumer, a pool.
// Start must not block; run long work in a goroutine and report a fatal
// error with App.Fail.
type Component interface {
	Name() string
	Start(ctx context.Context) error
	Stop(ctx context.Context) error
}

type funcComponent struct {
	name        string
	start, stop func(context.Context) error
}

func (f funcComponent) Name() string { return f.name }

func (f funcComponent) Start(ctx context.Context) error {
	if f.start == nil {
		return nil
	}
	return f.start(ctx)
}

func (f funcComponent) Stop(ctx context.Context) error {
	if f.stop == nil {
		return nil
	}
	return f.stop(ctx)
}

// Func builds a Component from two functions; either may be nil.
func Func(name string, start, stop func(context.Context) error) Component {
	return funcComponent{name: name, start: start, stop: stop}
}

// App holds the components of one service.
type App struct {
	log        *slog.Logger
	components []Component
	timeout    time.Duration
	signals    []os.Signal
	fail       chan error
}

// Option configures an App.
type Option func(*App)

// WithShutdownTimeout sets how long Stop may take in total (default 15s).
func WithShutdownTimeout(d time.Duration) Option { return func(a *App) { a.timeout = d } }

// WithSignals sets the signals that trigger a shutdown (default SIGINT, SIGTERM).
func WithSignals(sig ...os.Signal) Option { return func(a *App) { a.signals = sig } }

// New returns an App that logs to logger (slog.Default if nil).
func New(logger *slog.Logger, opts ...Option) *App {
	if logger == nil {
		logger = slog.Default()
	}
	a := &App{
		log:     logger,
		timeout: 15 * time.Second,
		signals: []os.Signal{os.Interrupt, syscall.SIGTERM},
		fail:    make(chan error, 1),
	}
	for _, o := range opts {
		o(a)
	}
	return a
}

// Add appends components; they start in this order and stop in reverse.
func (a *App) Add(c ...Component) { a.components = append(a.components, c...) }

// Fail reports a fatal error from a running component and begins shutdown.
// Only the first failure is kept.
func (a *App) Fail(err error) {
	select {
	case a.fail <- err:
	default:
	}
}

// Run starts every component, blocks until ctx is done, a signal arrives or
// a component fails, then stops what was started. It returns the start or
// runtime failure, joined with any errors from stopping.
func (a *App) Run(ctx context.Context) error {
	ctx, stopSignals := signal.NotifyContext(ctx, a.signals...)
	defer stopSignals()

	started := 0
	var cause error
	for _, c := range a.components {
		if err := c.Start(ctx); err != nil {
			cause = fmt.Errorf("start %s: %w", c.Name(), err)
			break
		}
		a.log.Info("started", "component", c.Name())
		started++
	}

	if cause == nil {
		select {
		case <-ctx.Done():
			a.log.Info("shutting down")
		case err := <-a.fail:
			cause = err
			a.log.Error("component failed, shutting down", "err", err)
		}
	}

	stopCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), a.timeout)
	defer cancel()

	errs := []error{cause}
	for i := started - 1; i >= 0; i-- {
		c := a.components[i]
		if err := c.Stop(stopCtx); err != nil {
			errs = append(errs, fmt.Errorf("stop %s: %w", c.Name(), err))
			continue
		}
		a.log.Info("stopped", "component", c.Name())
	}
	return errors.Join(errs...)
}
