package di

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/gokoda/core/app"
)

// A small service graph: config → db → repo → service, plus a mailer.

type dbConfig struct{ URL string }

type db struct {
	url     string
	started bool
}

func (d *db) Name() string                { return "db" }
func (d *db) Start(context.Context) error { d.started = true; return nil }
func (d *db) Stop(context.Context) error  { return nil }
func openDB(ctx context.Context, cfg dbConfig, _ ...string) (*db, error) {
	if ctx == nil {
		return nil, errors.New("no context")
	}
	if cfg.URL == "" {
		return nil, errors.New("URL is required")
	}
	return &db{url: cfg.URL}, nil
}

type repo struct{ db *db }

func newRepo(d *db) *repo { return &repo{db: d} }

type mailer interface{ Send(to string) error }

type smtp struct{ host string }

func (s *smtp) Send(string) error { return nil }

type service struct {
	repo   *repo
	mailer mailer
}

func newService(r *repo, m mailer) *service { return &service{repo: r, mailer: m} }

func graph() *Container {
	c := New()
	Supply(c, dbConfig{URL: "postgres://x"})
	Provide(c, openDB)
	Provide(c, newRepo)
	Provide(c, func() *smtp { return &smtp{host: "mail"} })
	Provide(c, newService)
	return c
}

func TestResolveGraph(t *testing.T) {
	c := graph()
	svc, err := Resolve[*service](c)
	if err != nil {
		t.Fatal(err)
	}
	if svc.repo.db.url != "postgres://x" || svc.mailer.(*smtp).host != "mail" {
		t.Errorf("service = %+v", svc)
	}
	again := MustResolve[*service](c)
	if again != svc || MustResolve[*db](c) != svc.repo.db {
		t.Error("values must be singletons")
	}
}

func TestComponentsInDependencyOrder(t *testing.T) {
	c := graph()
	type server struct{ app.Component }
	Provide(c, func(s *service) *server { return &server{Component: app.Func("http", nil, nil)} })
	a := app.New("test")
	if err := c.AddTo(a); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, comp := range c.Components() {
		names = append(names, comp.Name())
	}
	if strings.Join(names, ",") != "db,http" {
		t.Errorf("components = %v; the db must come before the server that uses it", names)
	}
}

// outsideMainModule makes the test's own types count as library types, so
// a missing provider is an error instead of being built automatically.
func outsideMainModule(t *testing.T) {
	t.Helper()
	prev := mainModule
	mainModule = func() string { return "example.com/someapp" }
	t.Cleanup(func() { mainModule = prev })
}

func TestMissingDependencyShowsPath(t *testing.T) {
	outsideMainModule(t)
	c := New()
	Provide(c, openDB)
	Provide(c, newRepo)
	_, err := Resolve[*repo](c)
	if err == nil || !strings.Contains(err.Error(), "no provider for di.dbConfig (needed by *di.repo → *di.db → di.dbConfig)") {
		t.Errorf("err = %v", err)
	}
	if _, err := Resolve[*service](New()); err == nil || !strings.Contains(err.Error(), "needed by the caller") {
		t.Errorf("top-level miss: %v", err)
	}
}

type a struct{ b *b }
type b struct{ a *a }

func TestCycle(t *testing.T) {
	c := New()
	Provide(c, func(x *b) *a { return &a{x} })
	Provide(c, func(x *a) *b { return &b{x} })
	_, err := Resolve[*a](c)
	if err == nil || !strings.Contains(err.Error(), "dependency cycle: *di.a → *di.b → *di.a") {
		t.Errorf("err = %v", err)
	}
}

func TestConstructorErrorIsWrapped(t *testing.T) {
	c := New()
	Supply(c, dbConfig{})
	Provide(c, openDB)
	_, err := Resolve[*db](c)
	if err == nil || !strings.Contains(err.Error(), "openDB: URL is required") {
		t.Errorf("err = %v", err)
	}
}

type twilio struct{}

func (*twilio) Send(string) error { return nil }

func TestInterfaceAmbiguityAndAs(t *testing.T) {
	c := New()
	Provide(c, func() *smtp { return &smtp{} })
	Provide(c, func() *twilio { return &twilio{} })
	_, err := Resolve[mailer](c)
	if err == nil || !strings.Contains(err.Error(), "ambiguous: implemented by *di.smtp, *di.twilio") {
		t.Errorf("err = %v", err)
	}

	c = New()
	Provide(c, func() *smtp { return &smtp{host: "a"} }, As[mailer]())
	Provide(c, func() *twilio { return &twilio{} })
	m, err := Resolve[mailer](c)
	if err != nil || m.(*smtp).host != "a" {
		t.Errorf("As should pick smtp: %v, %v", m, err)
	}
	if MustResolve[*smtp](c) != m {
		t.Error("the As alias must share the instance")
	}
}

func TestNamedValues(t *testing.T) {
	c := New()
	Supply(c, &db{url: "primary"})
	Supply(c, &db{url: "replica"}, Named("replica"))
	if MustResolve[*db](c).url != "primary" || MustResolve[*db](c, Named("replica")).url != "replica" {
		t.Error("named lookups")
	}
	if _, err := Resolve[*db](c, Named("nope")); err == nil {
		t.Error("unknown name should fail")
	}
}

type handler struct {
	Service  *service `inject:""`
	Replica  *db      `inject:"replica"`
	Optional *twilio  `inject:",optional"`
	Preset   *smtp    `inject:""`
	plain    int
}

func TestFieldInjection(t *testing.T) {
	outsideMainModule(t)
	c := graph()
	Supply(c, &db{url: "replica"}, Named("replica"))

	var h handler
	h.Preset = &smtp{host: "preset"}
	if err := Inject(c, &h); err != nil {
		t.Fatal(err)
	}
	if h.Service == nil || h.Replica.url != "replica" || h.Optional != nil || h.Preset.host != "preset" {
		t.Errorf("injected = %+v", h)
	}

	ProvideStruct[handler](c)
	ph := MustResolve[*handler](c)
	if ph.Service != h.Service || ph.Preset.host != "mail" {
		t.Errorf("ProvideStruct = %+v", ph)
	}

	type withConstructor struct {
		Repo *repo `inject:""`
		name string
	}
	Provide(c, func() *withConstructor { return &withConstructor{name: "built"} })
	if wc := MustResolve[*withConstructor](c); wc.Repo == nil || wc.name != "built" {
		t.Error("values from constructors get their inject fields filled too")
	}

	if err := Inject(c, h); err == nil {
		t.Error("Inject needs a pointer")
	}
	type bad struct {
		hidden *db `inject:""`
	}
	if err := Inject(c, &bad{}); err == nil || !strings.Contains(err.Error(), "not exported") {
		t.Errorf("unexported field: %v", err)
	}
	type missing struct {
		M *twilio `inject:""`
	}
	if err := Inject(c, &missing{}); err == nil || !strings.Contains(err.Error(), "field di.missing.M") {
		t.Errorf("missing required field: %v", err)
	}
}

// Untagged dependencies, auto-binding and opting out, as services and
// controllers use them.
type payRunService struct {
	Repo      *repo  // provided
	Mailer    mailer // the one provider implementing it
	Audit     *auditLog
	Limit     int   // plain value: not injected
	Skipped   *repo `inject:"-"`
	hidden    *repo // unexported: not injected
	embedded        // embedded value: not injected
	*Embedded       // embedded pointer: injected
}

type auditLog struct {
	Repo *repo
}

type embedded struct{}

type Embedded struct{ Repo *repo }

type controller struct {
	PayRuns *payRunService
}

func TestUntaggedInjectionAndAutoBind(t *testing.T) {
	c := graph()
	ctrl := &controller{}
	if err := Inject(c, ctrl); err != nil {
		t.Fatal(err)
	}
	s := ctrl.PayRuns
	if s == nil || s.Repo == nil || s.Mailer == nil || s.Audit == nil || s.Audit.Repo != s.Repo {
		t.Fatalf("auto-bound service = %+v", s)
	}
	if s.Embedded == nil || s.Embedded.Repo != s.Repo {
		t.Error("an embedded pointer is a dependency")
	}
	if s.Skipped != nil || s.hidden != nil || s.Limit != 0 {
		t.Errorf("fields that must stay untouched were set: %+v", s)
	}
	again := &controller{}
	_ = Inject(c, again)
	if again.PayRuns != s {
		t.Error("auto-bound values are singletons")
	}

	outsideMainModule(t)
	if err := Inject(New(), &controller{}); err == nil || !strings.Contains(err.Error(), "no provider for *di.payRunService") {
		t.Errorf("library types are never auto-bound: %v", err)
	}
	type withLogger struct{ Log *strings.Builder }
	if err := Inject(graph(), &withLogger{}); err == nil {
		t.Error("standard library types are never auto-bound")
	}
}

func TestInvoke(t *testing.T) {
	c := graph()
	var got string
	err := Invoke(c, func(s *service, cfg dbConfig) error {
		got = cfg.URL
		return nil
	})
	if err != nil || got != "postgres://x" {
		t.Errorf("Invoke = %q, %v", got, err)
	}
	boom := errors.New("boom")
	if err := Invoke(c, func(*service) error { return boom }); err != boom {
		t.Errorf("Invoke error = %v", err)
	}
	if err := Invoke(c, 42); err == nil {
		t.Error("Invoke of a non-function should fail")
	}
}

func TestContextAndSupplyContext(t *testing.T) {
	c := New()
	Supply(c, dbConfig{URL: "x"})
	Provide(c, openDB)
	if _, err := Resolve[*db](c); err != nil {
		t.Errorf("context.Background should be supplied by default: %v", err)
	}
	type ctxKey struct{}
	c = New()
	Supply[context.Context](c, context.WithValue(context.Background(), ctxKey{}, "v"))
	got := ""
	_ = Invoke(c, func(ctx context.Context) { got, _ = ctx.Value(ctxKey{}).(string) })
	if got != "v" {
		t.Error("a supplied context should be used")
	}
}

func TestBuildReportsEveryFailure(t *testing.T) {
	outsideMainModule(t)
	c := New()
	Provide(c, func() (*smtp, error) { return nil, errors.New("smtp down") })
	Provide(c, newRepo)
	err := c.Build()
	if err == nil || !strings.Contains(err.Error(), "smtp down") || !strings.Contains(err.Error(), "no provider for *di.db") {
		t.Errorf("Build = %v", err)
	}
	if err := c.AddTo(app.New("x")); err == nil {
		t.Error("AddTo should report build errors")
	}
}

func TestRegistrationPanics(t *testing.T) {
	for name, fn := range map[string]func(){
		"not a func":   func() { Provide(New(), 42) },
		"no results":   func() { Provide(New(), func() {}) },
		"bad second":   func() { Provide(New(), func() (*db, int) { return nil, 0 }) },
		"duplicate":    func() { c := New(); Provide(c, newRepo); Provide(c, newRepo) },
		"As non-iface": func() { As[*db]() },
		"As not impl":  func() { Provide(New(), newRepo, As[mailer]()) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: expected a panic", name)
				}
			}()
			fn()
		}()
	}
}

func TestConcurrentResolve(t *testing.T) {
	c := graph()
	var wg sync.WaitGroup
	results := make([]*service, 20)
	for i := range results {
		wg.Go(func() { results[i] = MustResolve[*service](c) })
	}
	wg.Wait()
	for _, r := range results {
		if r != results[0] {
			t.Fatal("concurrent resolves built more than one instance")
		}
	}
}

type alerter interface{ Alert(string) error }

type siren struct{}

func (siren) Alert(string) error { return nil }

type watchman struct{ a alerter }

func TestOptionalParameter(t *testing.T) {
	newWatchman := func(a Optional[alerter]) *watchman {
		v, _ := a.Get()
		return &watchman{v}
	}

	without := New()
	Provide(without, newWatchman)
	if w := MustResolve[*watchman](without); w.a != nil {
		t.Errorf("no alerter provided, got %v", w.a)
	}

	with := New()
	Provide(with, func() siren { return siren{} }, As[alerter]())
	Provide(with, newWatchman)
	if w := MustResolve[*watchman](with); w.a == nil {
		t.Error("the provided alerter was not passed")
	}

	if v, ok := Some[alerter](siren{}).Get(); !ok || v == nil {
		t.Error("Some is empty")
	}
}
