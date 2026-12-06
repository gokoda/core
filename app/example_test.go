package app_test

import (
	"context"
	"io"
	"os"
	"time"

	"github.com/gokoda/core/app"
	"github.com/gokoda/core/log"
)

func Example() {
	a := app.New("payrun", app.WithLogger(log.New(log.Config{Level: "warn"})))

	// Any component works: pools, servers, consumers. Workers wrap a loop.
	a.Add(app.Worker("relay", func(ctx context.Context) error {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return nil
			case <-ticker.C:
				log.Debug(ctx, "relaying outbox")
			}
		}
	}))

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	if err := a.Run(ctx); err != nil {
		os.Exit(1)
	}
	// Output:
}

func ExampleFail() {
	consumer := app.Func("consumer", func(ctx context.Context) error {
		go func() {
			// ... a background loop hits an unrecoverable error:
			app.Fail(ctx, os.ErrClosed)
		}()
		return nil
	}, nil)

	a := app.New("payrun", app.WithLogger(log.New(log.Config{Output: io.Discard})))
	a.Add(consumer)
	_ = a.Run(context.Background()) // returns os.ErrClosed
	// Output:
}
