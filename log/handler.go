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
//
// A context attribute is left out when the record already has its key:
// when the logger was given it with slog.Logger.With (at the same group
// level), or the call passes it. So a logger enriched with "request_id"
// and a context carrying it write it once, and an explicit argument wins.
// If the context holds a key twice, the later value is used.
func NewHandler(h slog.Handler) slog.Handler {
	if c, ok := h.(ctxHandler); ok {
		return c
	}
	return ctxHandler{Handler: h}
}

type ctxHandler struct {
	slog.Handler
	keys *keySet // keys the logger adds at the current group level; a pointer keeps handlers comparable
}

// keySet is a set of attribute keys, never changed once built.
type keySet struct{ m map[string]bool }

func (k *keySet) has(key string) bool { return k != nil && k.m[key] }

func (h ctxHandler) Handle(ctx context.Context, r slog.Record) error {
	attrs := attrsFrom(ctx)
	if len(attrs) == 0 {
		return h.Handler.Handle(ctx, r)
	}
	var given map[string]bool
	if r.NumAttrs() > 0 {
		given = make(map[string]bool, r.NumAttrs())
		r.Attrs(func(a slog.Attr) bool {
			given[a.Key] = true
			return true
		})
	}
	kept := make([]slog.Attr, 0, len(attrs))
	for i, a := range attrs {
		if h.keys.has(a.Key) || given[a.Key] || setLater(attrs[i+1:], a.Key) {
			continue
		}
		kept = append(kept, a)
	}
	if len(kept) > 0 {
		r = r.Clone()
		r.AddAttrs(kept...)
	}
	return h.Handler.Handle(ctx, r)
}

// setLater reports whether key is set again among attrs.
func setLater(attrs []slog.Attr, key string) bool {
	for _, a := range attrs {
		if a.Key == key {
			return true
		}
	}
	return false
}

func (h ctxHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	keys := map[string]bool{}
	if h.keys != nil {
		for k := range h.keys.m {
			keys[k] = true
		}
	}
	for _, a := range attrs {
		if a.Key != "" {
			keys[a.Key] = true
		}
	}
	return ctxHandler{Handler: h.Handler.WithAttrs(attrs), keys: &keySet{keys}}
}

// WithGroup opens a group: context attributes land inside it, so only
// keys the logger adds inside it hide them.
func (h ctxHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	return ctxHandler{Handler: h.Handler.WithGroup(name)}
}
