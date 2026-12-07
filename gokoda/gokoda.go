// Package gokoda assembles a service from modules, so service code is only
// domain, use cases and handlers:
//
//	func main() {
//		gokoda.New("payroll").
//			Bind(app.Bind, infrastructure.Bind).
//			Modules(
//				pg.Module(), porm.Module(porm.Repo[payrun.PayRun]()), pulsar.Module(),
//				httpserver.Module(httpserver.WithControllers(&webapi.Controller{})),
//				grpcserver.Module(grpcserver.WithServices(&grpcapi.PayrollService{})),
//			).
//			Start()
//	}
//
// Modules (every adapter in github.com/gokoda/plug has one) read their
// settings from fixed environment variables such as POSTGRES_URL and
// PULSAR_URL and register what they provide. Bind functions register the
// service's own ports and adapters. Everything else is wired by field
// injection (see github.com/gokoda/core/di): a controller's
// *services.PayRunService field is built automatically, with its own
// interface and struct-pointer fields filled in turn. Components start in
// dependency order and stop in reverse; LOG_LEVEL and LOG_FORMAT configure
// logging.
package gokoda

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"reflect"

	"github.com/gokoda/core/app"
	"github.com/gokoda/core/config"
	"github.com/gokoda/core/di"
	"github.com/gokoda/core/health"
	"github.com/gokoda/core/log"
)

// Module is a reusable piece of wiring, such as a database or a server.
type Module struct {
	Name  string
	Setup func(b *Binder) error
}

// NewModule returns a Module.
func NewModule(name string, setup func(b *Binder) error) Module {
	return Module{Name: name, Setup: setup}
}

// Option configures a Service.
type Option func(*Service)

// WithVersion sets the version logged at start.
func WithVersion(v string) Option {
	return func(s *Service) { s.appOpts = append(s.appOpts, app.WithVersion(v)) }
}

// WithAppOptions passes options to the underlying app.App.
func WithAppOptions(opts ...app.Option) Option {
	return func(s *Service) { s.appOpts = append(s.appOpts, opts...) }
}

// serviceConfig holds the settings every service reads.
type serviceConfig struct {
	// Environment names where the service runs, such as "prod". It labels
	// the banner, the logs and telemetry, and changes no behaviour.
	Environment string `env:"ENVIRONMENT"`
}

// Service is a service being assembled.
type Service struct {
	name    string
	appOpts []app.Option
	binds   []func(b *Binder)
	modules []Module
	app     *app.App
}

// New starts assembling the service called name.
func New(name string, opts ...Option) *Service {
	s := &Service{name: name}
	for _, o := range opts {
		o(s)
	}
	return s
}

// Bind adds functions that register the service's own values, such as
// binding a repository port to its adapter.
func (s *Service) Bind(fns ...func(b *Binder)) *Service {
	s.binds = append(s.binds, fns...)
	return s
}

// Modules adds modules.
func (s *Service) Modules(ms ...Module) *Service {
	s.modules = append(s.modules, ms...)
	return s
}

// Start runs the service until SIGINT or SIGTERM and exits the process with
// status 1 if it fails to start or stops with an error (already logged).
func (s *Service) Start() {
	if err := s.Run(context.Background()); err != nil {
		os.Exit(1)
	}
}

// Run assembles the service and runs it until ctx is done, a signal
// arrives or a component fails. Tests call it with a cancellable context.
func (s *Service) Run(ctx context.Context) error {
	a, err := s.Build(ctx)
	if err != nil {
		slog.Error("service failed to assemble", "service", s.name, "err", err)
		return err
	}
	return a.Run(ctx)
}

// Build assembles the service without running it: it sets up the modules
// and binds, builds every registered value and adds the components to the
// returned app. It is useful for checking the wiring in a test.
func (s *Service) Build(ctx context.Context) (*app.App, error) {
	if s.app != nil {
		return s.app, nil
	}
	b := &Binder{c: di.New(), service: s.name}
	var logCfg log.Config
	if err := config.Load("", &logCfg); err != nil {
		return nil, err
	}
	b.logCfg = logCfg
	var svcCfg serviceConfig
	if err := config.Load("", &svcCfg); err != nil {
		return nil, err
	}
	b.environment = svcCfg.Environment

	// Values every module may depend on; they exist once Build runs.
	var a *app.App
	di.Provide(b.c, func() *app.App { return a })
	di.Provide(b.c, func() *health.Registry { return a.Health() })
	di.Provide(b.c, func() *slog.Logger { return a.Logger() })
	di.Provide(b.c, func() context.Context { return log.WithContext(ctx, a.Logger()) })

	for _, m := range s.modules {
		if err := m.Setup(b); err != nil {
			return nil, fmt.Errorf("module %s: %w", m.Name, err)
		}
	}
	for _, fn := range s.binds {
		fn(b)
	}
	if b.err != nil {
		return nil, b.err
	}

	h := log.New(b.logCfg).Handler()
	for _, wrap := range b.logWraps {
		h = wrap(h)
	}
	appOpts := []app.Option{app.WithLogger(slog.New(h)), app.WithEnvironment(b.environment)}
	if b.logCfg.Pretty() {
		appOpts = append(appOpts, app.WithBanner(b.logCfg.Writer(), b.logCfg.Color()))
	}
	a = app.New(s.name, append(appOpts, s.appOpts...)...)
	if err := b.c.Build(); err != nil {
		return nil, err
	}
	a.Add(b.c.Components()...)
	s.app = a
	return a, nil
}

// Binder registers values while a service is assembled. Modules and Bind
// functions receive it.
type Binder struct {
	c           *di.Container
	service     string
	logCfg      log.Config
	environment string
	logWraps    []func(slog.Handler) slog.Handler
	err         error
}

// Service returns the service's name.
func (b *Binder) Service() string { return b.service }

// Environment returns the ENVIRONMENT the service runs in, such as "prod",
// or "" when it isn't set. Modules use it to label what they report.
func (b *Binder) Environment() string { return b.environment }

// Container returns the underlying container, for anything the helpers
// below don't cover.
func (b *Binder) Container() *di.Container { return b.c }

// Config loads settings for a module from environment variables with the
// given prefix (see github.com/gokoda/core/config).
func (b *Binder) Config(prefix string, dst any) error { return config.Load(prefix, dst) }

// Fail records a wiring error; the service then fails to start with it.
func (b *Binder) Fail(err error) {
	if b.err == nil && err != nil {
		b.err = err
	}
}

// WrapLogs wraps the service's log handler, for example to add trace IDs.
func (b *Binder) WrapLogs(wrap func(slog.Handler) slog.Handler) {
	b.logWraps = append(b.logWraps, wrap)
}

// Provide registers a constructor whose parameters are resolved from the
// container (see di.Provide).
func (b *Binder) Provide(ctor any, opts ...di.Option) { di.Provide(b.c, ctor, opts...) }

// Use registers ready values (pointers to structs) whose dependency fields
// are filled when the service is built, such as controllers. Values that
// are app.Components are started like any other.
func (b *Binder) Use(values ...any) {
	for _, v := range values {
		provideValue(b.c, v)
	}
}

// Supply registers a ready value of type T, without injecting its fields.
func Supply[T any](b *Binder, v T, opts ...di.Option) { di.Supply(b.c, v, opts...) }

// Bind registers impl (a pointer to a struct) as the implementation of the
// interface I, filling impl's dependency fields when it is built:
//
//	gokoda.Bind[payrun.Repository](b, &repositories.PayRuns{})
func Bind[I any](b *Binder, impl any, opts ...di.Option) {
	if _, ok := impl.(I); !ok {
		b.Fail(fmt.Errorf("gokoda.Bind: %T does not implement %s", impl, reflect.TypeFor[I]()))
		return
	}
	provideValue(b.c, impl, append(opts, di.As[I]())...)
}

// ProvideWith registers ctor like Provide, and makes it run only after
// deps (registered as with Use) are built with their fields injected. Use
// it for a constructor that works with those values, such as a server and
// the controllers it registers:
//
//	b.ProvideWith(controllers, func(logger *slog.Logger, h *health.Registry) (*Server, error) {
//		srv := New(cfg, WithLogger(logger), WithHealth(h))
//		for _, c := range controllers { c.Register(srv) }
//		return srv, nil
//	})
func (b *Binder) ProvideWith(deps []any, ctor any, opts ...di.Option) {
	b.Use(deps...)
	fn := reflect.ValueOf(ctor)
	ft := fn.Type()
	if ft.Kind() != reflect.Func {
		b.Fail(fmt.Errorf("gokoda: ProvideWith: %T is not a function", ctor))
		return
	}
	n := ft.NumIn()
	if ft.IsVariadic() {
		n--
	}
	in := make([]reflect.Type, 0, n+len(deps))
	for i := range n {
		in = append(in, ft.In(i))
	}
	for _, d := range deps {
		in = append(in, reflect.TypeOf(d))
	}
	out := make([]reflect.Type, ft.NumOut())
	for i := range out {
		out[i] = ft.Out(i)
	}
	wrapped := reflect.MakeFunc(reflect.FuncOf(in, out, false), func(args []reflect.Value) []reflect.Value {
		return fn.Call(args[:n])
	})
	di.Provide(b.c, wrapped.Interface(), opts...)
}

// provideValue registers a constructor returning v itself, so the
// container injects its fields and orders it among the components.
func provideValue(c *di.Container, v any, opts ...di.Option) {
	t := reflect.TypeOf(v)
	rv := reflect.ValueOf(v)
	fn := reflect.MakeFunc(reflect.FuncOf(nil, []reflect.Type{t}, false), func([]reflect.Value) []reflect.Value {
		return []reflect.Value{rv}
	})
	di.Provide(c, fn.Interface(), opts...)
}
