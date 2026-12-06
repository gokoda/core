package di_test

import (
	"context"
	"fmt"

	"github.com/gokoda/core/app"
	"github.com/gokoda/core/di"
)

type Config struct{ DSN string }

type DB struct{ dsn string }

func OpenDB(_ context.Context, cfg Config) (*DB, error) { return &DB{dsn: cfg.DSN}, nil }
func (*DB) Name() string                                { return "db" }
func (*DB) Start(context.Context) error                 { return nil }
func (*DB) Stop(context.Context) error                  { return nil }

type PayRuns interface{ Count() int }

type payRunRepo struct{ db *DB }

func NewPayRunRepo(db *DB) *payRunRepo { return &payRunRepo{db: db} }
func (*payRunRepo) Count() int         { return 3 }

// Handler is built without a constructor; its fields are injected.
type Handler struct {
	PayRuns PayRuns `inject:""`
}

func Example() {
	c := di.New()
	di.Supply(c, Config{DSN: "postgres://payroll"})
	di.Provide(c, OpenDB)
	di.Provide(c, NewPayRunRepo) // resolves the PayRuns interface
	di.ProvideStruct[Handler](c)

	a := app.New("payrun")
	if err := c.AddTo(a); err != nil { // builds everything; adds *DB to the app
		panic(err)
	}

	h := di.MustResolve[*Handler](c)
	fmt.Println(h.PayRuns.Count(), len(c.Components()))
	// Output: 3 1
}
