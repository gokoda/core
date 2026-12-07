// Package log sets up structured logging on top of log/slog: a logger built
// from a Config that config.Load can fill, a logger carried in the context,
// and request-scoped attributes that appear on every line logged with that
// context.
//
//	ctx = log.With(ctx, "request_id", id)
//	log.Info(ctx, "payrun approved", "payrun", p.ID) // includes request_id
//
// Everything is plain slog: *log.Logger is *slog.Logger, so any library that
// takes a *slog.Logger works with it.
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

// Config chooses the level and format. Its zero value logs at info, pretty
// on a terminal and JSON otherwise.
type Config struct {
	Level string `env:"LOG_LEVEL" default:"info"` // debug, info, warn or error
	// Format is json, text, pretty (aligned and colored, for people) or
	// auto: pretty when Output is a terminal, JSON otherwise, so a service
	// run by hand reads well and one in a container logs JSON.
	Format string    `env:"LOG_FORMAT" default:"auto"`
	Output io.Writer // defaults to os.Stdout; not loaded from the environment
}

func (c Config) output() io.Writer {
	if c.Output == nil {
		return os.Stdout
	}
	return c.Output
}

// Pretty reports whether New writes the pretty format: Format is pretty, or
// auto (or empty) with a terminal as the output.
func (c Config) Pretty() bool {
	switch strings.ToLower(strings.TrimSpace(c.Format)) {
	case "pretty":
		return true
	case "", "auto":
		return IsTerminal(c.output())
	default:
		return false
	}
}

// Writer returns the output New writes to.
func (c Config) Writer() io.Writer { return c.output() }

// Color reports whether pretty output is colored: on a terminal, unless
// NO_COLOR is set.
func (c Config) Color() bool { return colors(c.output()) }

// New returns a logger built from cfg. Attributes added to a context with
// With are included on every record logged with that context.
func New(cfg Config) *Logger {
	out := cfg.output()
	level := ParseLevel(cfg.Level)
	ho := &slog.HandlerOptions{Level: level}
	var h slog.Handler
	switch {
	case cfg.Pretty():
		// The banner shows the service, version and environment once.
		h = NewPrettyHandler(out, PrettyOptions{Level: level, Color: cfg.Color(), Hide: []string{"service", "version", "environment"}})
	case strings.EqualFold(strings.TrimSpace(cfg.Format), "text"):
		h = slog.NewTextHandler(out, ho)
	default:
		h = slog.NewJSONHandler(out, ho)
	}
	return slog.New(NewHandler(h))
}

// ParseLevel turns "debug", "warn" or "error" into a level; anything else is
// info.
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

type loggerKey struct{}

// WithContext returns a copy of ctx that carries l.
func WithContext(ctx context.Context, l *Logger) context.Context {
	return context.WithValue(ctx, loggerKey{}, l)
}

// FromContext returns the logger carried in ctx, or slog.Default().
func FromContext(ctx context.Context) *Logger {
	if l, ok := ctx.Value(loggerKey{}).(*Logger); ok {
		return l
	}
	return slog.Default()
}

type attrsKey struct{}

// With returns a copy of ctx with extra attributes, given as alternating
// keys and values or slog.Attr values, as in slog.Logger.With. Records logged
// with the returned context include them, through any logger built by New
// or wrapped with NewHandler.
func With(ctx context.Context, args ...any) context.Context {
	if len(args) == 0 {
		return ctx
	}
	r := slog.NewRecord(timeZero, 0, "", 0)
	r.Add(args...)
	prev := attrsFrom(ctx)
	attrs := make([]slog.Attr, 0, len(prev)+r.NumAttrs())
	attrs = append(attrs, prev...)
	r.Attrs(func(a slog.Attr) bool {
		attrs = append(attrs, a)
		return true
	})
	return context.WithValue(ctx, attrsKey{}, attrs)
}

func attrsFrom(ctx context.Context) []slog.Attr {
	if ctx == nil {
		return nil
	}
	attrs, _ := ctx.Value(attrsKey{}).([]slog.Attr)
	return attrs
}

// Debug logs at debug level with the context's logger and attributes.
func Debug(ctx context.Context, msg string, args ...any) {
	FromContext(ctx).DebugContext(ctx, msg, args...)
}

// Info logs at info level with the context's logger and attributes.
func Info(ctx context.Context, msg string, args ...any) {
	FromContext(ctx).InfoContext(ctx, msg, args...)
}

// Warn logs at warn level with the context's logger and attributes.
func Warn(ctx context.Context, msg string, args ...any) {
	FromContext(ctx).WarnContext(ctx, msg, args...)
}

// Error logs at error level with the context's logger and attributes.
func Error(ctx context.Context, msg string, args ...any) {
	FromContext(ctx).ErrorContext(ctx, msg, args...)
}
