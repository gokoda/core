package log

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
)

// IsTerminal reports whether w is a terminal (a character device), the
// test "auto" uses to choose the pretty format.
func IsTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	st, err := f.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}

// colors reports whether pretty output to w should be colored: only on a
// terminal, and never when NO_COLOR is set (https://no-color.org).
func colors(w io.Writer) bool {
	return os.Getenv("NO_COLOR") == "" && IsTerminal(w)
}

// PrettyOptions configures NewPrettyHandler.
type PrettyOptions struct {
	Level slog.Leveler // minimum level (default info)
	Color bool         // ANSI colors
	// Hide lists attribute keys left out of every line, such as the
	// service and version that the banner already shows.
	Hide []string
}

// NewPrettyHandler returns a handler that writes one aligned, readable line
// per record, for people watching a terminal rather than a log pipeline:
//
//	13:29:31.070 INFO  postgres     connected to postgres host=localhost database=rockwave
//	13:29:31.615 ERROR              stopped with error
//	                                  err: start pulsar-publisher: cannot create a producer
//
// The component attribute becomes the column after the level; durations
// read as 29.8ms; errors and other multi-line values go on their own
// indented lines.
func NewPrettyHandler(w io.Writer, o PrettyOptions) slog.Handler {
	if o.Level == nil {
		o.Level = slog.LevelInfo
	}
	h := &prettyHandler{w: w, o: o, mu: &sync.Mutex{}, width: &atomic.Int32{}}
	h.width.Store(minComponentWidth)
	return h
}

type prettyHandler struct {
	w      io.Writer
	o      PrettyOptions
	mu     *sync.Mutex
	width  *atomic.Int32 // the component column, shared by every clone
	attrs  []slog.Attr   // from WithAttrs, keys already prefixed with groups
	prefix string        // open groups, "a.b."
}

const (
	reset   = "\x1b[0m"
	bold    = "\x1b[1m"
	dim     = "\x1b[2m"
	red     = "\x1b[31m"
	green   = "\x1b[32m"
	yellow  = "\x1b[33m"
	blue    = "\x1b[34m"
	magenta = "\x1b[35m"
	cyan    = "\x1b[36m"
)

// The component column is as wide as the longest name logged so far, from
// minComponentWidth up to maxComponentWidth; longer names push the message
// right rather than widening every line or being cut.
const (
	minComponentWidth = 16
	maxComponentWidth = 24
)

// columnFor returns the component column's width, widening it for name.
func (h *prettyHandler) columnFor(name string) int {
	n := int32(len(name))
	for {
		w := h.width.Load()
		if n <= w || n > maxComponentWidth {
			return int(w)
		}
		if h.width.CompareAndSwap(w, n) {
			return int(n)
		}
	}
}

func (h *prettyHandler) Enabled(_ context.Context, l slog.Level) bool {
	return l >= h.o.Level.Level()
}

func (h *prettyHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	c := *h
	c.attrs = slices.Clone(h.attrs)
	for _, a := range attrs {
		c.attrs = append(c.attrs, prefixed(h.prefix, a))
	}
	return &c
}

func (h *prettyHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	c := *h
	c.prefix = h.prefix + name + "."
	return &c
}

func prefixed(prefix string, a slog.Attr) slog.Attr {
	if prefix != "" {
		a.Key = prefix + a.Key
	}
	return a
}

func (h *prettyHandler) paint(color, s string) string {
	if !h.o.Color || s == "" {
		return s
	}
	return color + s + reset
}

func (h *prettyHandler) Handle(_ context.Context, r slog.Record) error {
	attrs := slices.Clone(h.attrs)
	r.Attrs(func(a slog.Attr) bool {
		attrs = append(attrs, prefixed(h.prefix, a))
		return true
	})
	var flat []slog.Attr
	for _, a := range attrs {
		flat = flatten(flat, "", a)
	}

	var component string
	var inline, block []slog.Attr
	for _, a := range flat {
		switch {
		case a.Key == "component":
			component = a.Value.String()
		case slices.Contains(h.o.Hide, a.Key):
		case isBlock(a):
			block = append(block, a)
		default:
			inline = append(inline, a)
		}
	}

	var b bytes.Buffer
	t := r.Time
	if t.IsZero() {
		t = time.Now()
	}
	b.WriteString(h.paint(dim, t.Format("15:04:05.000")))
	b.WriteByte(' ')
	b.WriteString(h.level(r.Level))
	b.WriteByte(' ')
	b.WriteString(h.paint(blue, component))
	width := h.columnFor(component)
	if pad := width - len(component); pad > 0 {
		b.WriteString(strings.Repeat(" ", pad))
	}
	b.WriteByte(' ')
	msg := r.Message
	if r.Level >= slog.LevelError {
		msg = h.paint(bold, msg)
	}
	b.WriteString(msg)
	for _, a := range inline {
		b.WriteByte(' ')
		b.WriteString(h.paint(dim, a.Key+"="))
		v := formatValue(a.Value)
		if a.Key == "err" || a.Key == "error" {
			v = h.paint(red, v)
		}
		b.WriteString(v)
	}
	b.WriteByte('\n')
	indent := strings.Repeat(" ", len("15:04:05.000 LEVEL ")+width+1)
	for _, a := range block {
		color := dim
		if a.Key == "err" || a.Key == "error" {
			color = red
		}
		lines := strings.Split(strings.TrimRight(a.Value.Resolve().String(), "\n"), "\n")
		key := "  " + a.Key + ": "
		b.WriteString(indent + h.paint(dim, key) + h.paint(color, lines[0]) + "\n")
		for _, l := range lines[1:] {
			b.WriteString(indent + strings.Repeat(" ", len(key)) + h.paint(color, l) + "\n")
		}
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	_, err := h.w.Write(b.Bytes())
	return err
}

func (h *prettyHandler) level(l slog.Level) string {
	var name, color string
	switch {
	case l >= slog.LevelError:
		name, color = "ERROR", bold+red
	case l >= slog.LevelWarn:
		name, color = "WARN ", yellow
	case l >= slog.LevelInfo:
		name, color = "INFO ", green
	default:
		name, color = "DEBUG", magenta
	}
	return h.paint(color, name)
}

// flatten turns groups into dotted keys and drops empty attributes, as
// slog's handlers do.
func flatten(dst []slog.Attr, prefix string, a slog.Attr) []slog.Attr {
	a.Value = a.Value.Resolve()
	if a.Equal(slog.Attr{}) {
		return dst
	}
	if a.Value.Kind() == slog.KindGroup {
		p := prefix
		if a.Key != "" {
			p += a.Key + "."
		}
		for _, g := range a.Value.Group() {
			dst = flatten(dst, p, g)
		}
		return dst
	}
	a.Key = prefix + a.Key
	return append(dst, a)
}

// isBlock reports whether a value reads better on its own lines: one with
// a line break, or a long error.
func isBlock(a slog.Attr) bool {
	s := a.Value.String()
	if strings.Contains(s, "\n") {
		return true
	}
	return (a.Key == "err" || a.Key == "error") && len(s) > 60
}

func formatValue(v slog.Value) string {
	switch v.Kind() {
	case slog.KindDuration:
		return formatDuration(v.Duration())
	case slog.KindTime:
		return v.Time().Format(time.RFC3339Nano)
	case slog.KindString:
		return quote(v.String())
	case slog.KindAny:
		if d, ok := v.Any().(time.Duration); ok {
			return formatDuration(d)
		}
		return quote(fmt.Sprint(v.Any()))
	default:
		return v.String()
	}
}

// formatDuration keeps about three significant digits: 84ns, 4.7µs, 29.8ms, 1.52s.
func formatDuration(d time.Duration) string {
	for _, unit := range []time.Duration{time.Hour, time.Minute, time.Second, time.Millisecond, time.Microsecond} {
		if d >= 100*unit {
			return d.Round(unit).String()
		}
		if d >= 10*unit {
			return d.Round(unit / 10).String()
		}
		if d >= unit {
			return d.Round(unit / 100).String()
		}
	}
	return d.String()
}

func quote(s string) string {
	if s == "" {
		return `""`
	}
	for _, r := range s {
		if unicode.IsSpace(r) || r == '"' || r == '=' || !unicode.IsPrint(r) {
			return strconv.Quote(s)
		}
	}
	return s
}
