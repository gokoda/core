package gokoda

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/gokoda/core/health"
)

// A tiny service: a "database" module, a repository port bound to an
// adapter, a use case built automatically, and a "server" module that
// receives its controller with everything injected.

type store struct{ started, stopped bool }

func (s *store) Name() string                { return "store" }
func (s *store) Start(context.Context) error { s.started = true; return nil }
func (s *store) Stop(context.Context) error  { s.stopped = true; return nil }

func storeModule() Module {
	return NewModule("store", func(b *Binder) error {
		var cfg struct {
			URL string `env:"URL" default:"mem://"`
		}
		if err := b.Config("STORE", &cfg); err != nil {
			return err
		}
		b.Provide(func() *store { return &store{} })
		return nil
	})
}

type repository interface{ Count() int }

type repoAdapter struct{ Store *store }

func (r *repoAdapter) Count() int { return 1 }

type payRunService struct {
	Repo repository
}

type controller struct {
	PayRuns *payRunService
	Health  *health.Registry
}

type server struct {
	ctrl             *controller
	started, stopped bool
	up               chan struct{}
}

func (s *server) Name() string { return "server" }
func (s *server) Start(context.Context) error {
	s.started = true
	close(s.up)
	return nil
}
func (s *server) Stop(context.Context) error { s.stopped = true; return nil }

func TestServiceAssemblesAndRuns(t *testing.T) {
	ctrl := &controller{}
	var srv *server
	s := New("payroll").
		Bind(func(b *Binder) { Bind[repository](b, &repoAdapter{}) }).
		Modules(storeModule(), NewModule("server", func(b *Binder) error {
			b.ProvideWith([]any{ctrl}, func(h *health.Registry) *server {
				if ctrl.PayRuns == nil || h == nil {
					t.Error("ProvideWith must run after its deps are injected")
				}
				srv = &server{ctrl: ctrl, up: make(chan struct{})}
				return srv
			})
			return nil
		}))
	a, err := s.Build(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if ctrl.PayRuns == nil || ctrl.PayRuns.Repo == nil || ctrl.PayRuns.Repo.Count() != 1 || ctrl.Health != a.Health() {
		t.Fatalf("controller = %+v", ctrl)
	}
	if ctrl.PayRuns.Repo.(*repoAdapter).Store == nil {
		t.Error("the bound adapter's fields are injected too")
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	select {
	case <-srv.up:
	case <-time.After(2 * time.Second):
		t.Fatal("server never started")
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	st := ctrl.PayRuns.Repo.(*repoAdapter).Store
	if !st.started || !st.stopped || !srv.started || !srv.stopped {
		t.Errorf("lifecycle: store %+v, server %+v", st, srv)
	}
}

func TestWiringErrors(t *testing.T) {
	_, err := New("x").Bind(func(b *Binder) { Bind[repository](b, &controller{}) }).Build(context.Background())
	if err == nil || !strings.Contains(err.Error(), "does not implement") {
		t.Errorf("bad Bind = %v", err)
	}
	_, err = New("x").Modules(NewModule("broken", func(*Binder) error { return errors.New("no URL") })).Build(context.Background())
	if err == nil || !strings.Contains(err.Error(), "module broken: no URL") {
		t.Errorf("module error = %v", err)
	}
	type needsPort struct{ Repo repository }
	_, err = New("x").Bind(func(b *Binder) { b.Use(&needsPort{}) }).Build(context.Background())
	if err == nil || !strings.Contains(err.Error(), "no provider for gokoda.repository") {
		t.Errorf("unbound port = %v", err)
	}
}

func TestEnvironmentFromTheEnvironment(t *testing.T) {
	t.Setenv("ENVIRONMENT", "staging")
	t.Setenv("LOG_FORMAT", "json")
	var seen string
	svc := New("payroll").Modules(NewModule("probe", func(b *Binder) error {
		seen = b.Environment()
		return nil
	}))
	a, err := svc.Build(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if seen != "staging" || a.Environment() != "staging" {
		t.Errorf("module saw %q, app has %q", seen, a.Environment())
	}
}
