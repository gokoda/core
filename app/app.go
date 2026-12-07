// Package app runs a service's components. It starts them in the order they
// were added, waits for a stop signal or a failure, then stops them in
// reverse order within a time limit.
//
//	a := app.New("payrun")
//	a.Add(db, httpServer, app.Worker("relay", relay.Run))
//	if err := a.Run(context.Background()); err != nil {
//		os.Exit(1)
//	}
//
// There is no global state and no dependency injection: build components
// with plain constructors and pass them to Add. Components that implement
// health.Checker are added to the app's health registry, which the HTTP and
// gRPC servers serve as readiness. Readiness is down while the app is
// starting and stopping.
package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/gokoda/core/health"
	"github.com/gokoda/core/log"
)

// Component is anything with a lifecycle: a server, a consumer, a pool.
//
// Start must not block: run long work in a goroutine that ends when the
// context passed to Start is cancelled or Stop is called, and report a
// fatal error with Fail. Stop must return by the context's deadline.
type Component interface {
	Name() string
	Start(ctx context.Context) error
	Stop(ctx context.Context) error
}

const (
	stateIdle int32 = iota
	stateStarting
	stateRunning
	stateStopping
	stateDone
)

// App holds the components of one service.
type App struct {
	name, version string
	environment   string
	log           *slog.Logger
	banner        io.Writer
	bannerColor   bool
	stopTimeout   time.Duration
	signals       []os.Signal

	components []Component
	health     health.Registry
	state      atomic.Int32
	failOnce   sync.Once
	fail       chan error
}

// Option configures an App.
type Option func(*App)

// WithLogger sets the logger (default: log.New with its zero Config).
func WithLogger(l *slog.Logger) Option { return func(a *App) { a.log = l } }

// WithVersion sets the version logged at start (default: the main module's
// version from the build info, or "dev").
func WithVersion(v string) Option { return func(a *App) { a.version = v } }

// WithEnvironment names where the service runs, such as "prod" or
// "staging". It only labels the service: it appears in the banner and on
// every log line, and changes no behaviour.
func WithEnvironment(name string) Option { return func(a *App) { a.environment = name } }

// WithStopTimeout sets how long stopping all components may take (default 15s).
func WithStopTimeout(d time.Duration) Option { return func(a *App) { a.stopTimeout = d } }

// WithSignals sets the signals that trigger a shutdown (default SIGINT and
// SIGTERM). With no signals, the app doesn't handle any.
func WithSignals(sig ...os.Signal) Option { return func(a *App) { a.signals = sig } }

// New returns an App for the service called name.
func New(name string, opts ...Option) *App {
	a := &App{
		name:        name,
		stopTimeout: 15 * time.Second,
		signals:     []os.Signal{os.Interrupt, syscall.SIGTERM},
		fail:        make(chan error, 1),
	}
	for _, o := range opts {
		o(a)
	}
	if a.log == nil {
		var cfg log.Config
		a.log = log.New(cfg)
		if cfg.Pretty() && a.banner == nil {
			a.banner, a.bannerColor = cfg.Writer(), cfg.Color()
		}
	}
	if a.version == "" {
		a.version = buildVersion()
	}
	a.log = a.log.With("service", a.name, "version", a.version)
	if a.environment != "" {
		a.log = a.log.With("environment", a.environment)
	}
	a.health.Add("app", a.checkRunning)
	return a
}

// Add appends components. They start in this order and stop in reverse, so
// add dependencies first. Components implementing health.Checker are
// registered as health checks under their names.
func (a *App) Add(cs ...Component) {
	for _, c := range cs {
		a.components = append(a.components, c)
		if hc, ok := c.(health.Checker); ok {
			a.health.Add(c.Name(), hc.Check)
		}
	}
}

// Health returns the app's health registry, for servers to serve and for
// adding checks that aren't components.
func (a *App) Health() *health.Registry { return &a.health }

// Environment returns the name set with WithEnvironment, or "".
func (a *App) Environment() string { return a.environment }

// Logger returns the app's logger, with the service name, version and
// environment.
func (a *App) Logger() *slog.Logger { return a.log }

// Run starts every component, blocks until ctx is done, a signal arrives or
// a component calls Fail, then stops the started components in reverse
// order. It returns the start or runtime failure joined with any errors
// from stopping, and logs it. Run can be called once.
//
// The context passed to Start carries the logger (see log.FromContext) and
// the app, for Fail. It stays alive until every component has stopped, so
// shutdown follows the reverse start order rather than everything watching
// the context at once; it is cancelled when Run returns.
func (a *App) Run(ctx context.Context) error {
	if !a.state.CompareAndSwap(stateIdle, stateStarting) {
		return errors.New("app: Run called twice")
	}
	defer a.state.Store(stateDone)

	// trigger ends when the caller cancels or a signal arrives. Components
	// get a context detached from it, so they keep running until their own
	// Stop is called, in reverse order.
	trigger := ctx
	if len(a.signals) > 0 {
		var stopSignals context.CancelFunc
		trigger, stopSignals = signal.NotifyContext(ctx, a.signals...)
		defer stopSignals()
	}
	ctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	defer cancel()
	ctx = log.WithContext(ctx, a.log)
	ctx = context.WithValue(ctx, appKey{}, a)

	if a.banner != nil {
		a.printBanner()
	}
	a.log.Info("starting", "components", len(a.components))
	started := 0
	var cause error
	for _, c := range a.components {
		if trigger.Err() != nil {
			break // asked to stop while starting
		}
		t := time.Now()
		if err := c.Start(ctx); err != nil {
			cause = fmt.Errorf("start %s: %w", c.Name(), err)
			break
		}
		a.log.Info("started", "component", c.Name(), "took", time.Since(t))
		started++
	}

	if cause == nil && trigger.Err() == nil {
		a.state.Store(stateRunning)
		a.log.Info("running")
		select {
		case <-trigger.Done():
			a.log.Info("shutting down", "reason", context.Cause(trigger))
		case cause = <-a.fail:
			a.log.Error("component failed, shutting down", "err", cause)
		}
	}
	a.state.Store(stateStopping)

	stopCtx, cancelStop := context.WithTimeout(ctx, a.stopTimeout)
	defer cancelStop()

	errs := []error{cause}
	for i := started - 1; i >= 0; i-- {
		c := a.components[i]
		if err := c.Stop(stopCtx); err != nil {
			errs = append(errs, fmt.Errorf("stop %s: %w", c.Name(), err))
			a.log.Error("stop failed", "component", c.Name(), "err", err)
			continue
		}
		a.log.Info("stopped", "component", c.Name())
	}
	err := errors.Join(errs...)
	if err != nil {
		a.log.Error("stopped with error", "err", err)
	} else {
		a.log.Info("stopped")
	}
	return err
}

func (a *App) checkRunning(context.Context) error {
	switch a.state.Load() {
	case stateRunning:
		return nil
	case stateStopping, stateDone:
		return errors.New("stopping")
	default:
		return errors.New("starting")
	}
}

// failWith records the first fatal error and starts shutdown.
func (a *App) failWith(err error) {
	a.failOnce.Do(func() { a.fail <- err })
}

type appKey struct{}

// Fail reports a fatal error from a running component and makes the app
// shut down; Run then returns err. Call it with the context passed to
// Start, or one derived from it. Only the first failure is kept. Outside an
// app, Fail logs the error.
func Fail(ctx context.Context, err error) {
	if err == nil {
		return
	}
	if a, ok := ctx.Value(appKey{}).(*App); ok {
		a.failWith(err)
		return
	}
	log.Error(ctx, "app.Fail called outside a running app", "err", err)
}

func buildVersion() string {
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		return bi.Main.Version
	}
	return "dev"
}
