package log

import (
	"context"
	"log/slog"
	"time"
)

var timeZero time.Time

// NewHandler wraps h so records include the attributes added to their
// context with With. New already does this; use NewHandler when you build
// your own slog handler.
func NewHandler(h slog.Handler) slog.Handler {
	if c, ok := h.(ctxHandler); ok {
		return c
	}
	return ctxHandler{h}
}

type ctxHandler struct{ slog.Handler }

func (h ctxHandler) Handle(ctx context.Context, r slog.Record) error {
	if attrs := attrsFrom(ctx); len(attrs) > 0 {
		r = r.Clone()
		r.AddAttrs(attrs...)
	}
	return h.Handler.Handle(ctx, r)
}

func (h ctxHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return ctxHandler{h.Handler.WithAttrs(attrs)}
}

func (h ctxHandler) WithGroup(name string) slog.Handler {
	return ctxHandler{h.Handler.WithGroup(name)}
}
