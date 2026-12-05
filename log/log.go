// Package log sets up structured logging on top of log/slog, with the
// service name on every line and a logger carried in the context.
package log

import (
	"context"
	"io"
	"log/slog"
	"os"
	"strings"
)

// Logger is the standard library's structured logger.
type Logger = slog.Logger

// Options configures New.
type Options struct {
	Service string    // added to every line as "service"
	Level   string    // debug, info (default), warn or error
	Text    bool      // human-readable text instead of JSON
	Output  io.Writer // defaults to os.Stdout
}

// New returns a logger for a service.
func New(o Options) *Logger {
	out := o.Output
	if out == nil {
		out = os.Stdout
	}
	ho := &slog.HandlerOptions{Level: ParseLevel(o.Level)}

	var h slog.Handler
	if o.Text {
		h = slog.NewTextHandler(out, ho)
	} else {
		h = slog.NewJSONHandler(out, ho)
	}

	l := slog.New(h)
	if o.Service != "" {
		l = l.With("service", o.Service)
	}
	return l
}

// ParseLevel turns "debug", "warn" or "error" into a level; anything else is info.
func ParseLevel(s string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

type ctxKey struct{}

// WithContext returns a copy of ctx that carries the logger.
func WithContext(ctx context.Context, l *Logger) context.Context {
	return context.WithValue(ctx, ctxKey{}, l)
}

// FromContext returns the logger carried in ctx, or slog's default logger.
func FromContext(ctx context.Context) *Logger {
	if l, ok := ctx.Value(ctxKey{}).(*Logger); ok {
		return l
	}
	return slog.Default()
}
