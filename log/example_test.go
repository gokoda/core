package log_test

import (
	"context"
	"log/slog"
	"os"

	"github.com/gokoda/core/log"
)

func Example() {
	logger := log.New(log.Config{Format: "text", Output: os.Stdout})
	ctx := log.WithContext(context.Background(), logger)

	// In a middleware: every line logged with ctx gets the request ID.
	ctx = log.With(ctx, "request_id", "req_42")

	log.Info(ctx, "payrun approved", "payrun", "run_01")
}

func ExampleNewHandler() {
	// Bring your own handler and keep context attributes.
	h := log.NewHandler(slog.NewTextHandler(os.Stdout, nil))
	logger := slog.New(h)
	ctx := log.With(context.Background(), "tenant", "acme")
	logger.InfoContext(ctx, "hello")
}
