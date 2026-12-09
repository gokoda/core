package log

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"sync"
	"testing"
)

func decode(t *testing.T, b *bytes.Buffer) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(b.String()), "\n") {
		if line == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("not JSON: %q", line)
		}
		out = append(out, m)
	}
	return out
}

func TestNewDefaultsToJSONAtInfo(t *testing.T) {
	var buf bytes.Buffer
	l := New(Config{Output: &buf})
	l.Debug("hidden")
	l.Info("shown", "n", 1)
	lines := decode(t, &buf)
	if len(lines) != 1 || lines[0]["msg"] != "shown" || lines[0]["n"] != float64(1) {
		t.Fatalf("lines = %v", lines)
	}
}

func TestNewTextAndLevel(t *testing.T) {
	var buf bytes.Buffer
	l := New(Config{Level: "DEBUG", Format: "text", Output: &buf})
	l.Debug("hello")
	if !strings.Contains(buf.String(), "level=DEBUG msg=hello") {
		t.Fatalf("output = %q", buf.String())
	}
}

func TestParseLevel(t *testing.T) {
	for in, want := range map[string]slog.Level{
		"debug": slog.LevelDebug, " Warn ": slog.LevelWarn, "warning": slog.LevelWarn,
		"error": slog.LevelError, "": slog.LevelInfo, "nonsense": slog.LevelInfo,
	} {
		if got := ParseLevel(in); got != want {
			t.Errorf("ParseLevel(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestContextLogger(t *testing.T) {
	if FromContext(context.Background()) != slog.Default() {
		t.Error("FromContext without a logger should return slog.Default")
	}
	var buf bytes.Buffer
	l := New(Config{Output: &buf})
	ctx := WithContext(context.Background(), l)
	if FromContext(ctx) != l {
		t.Error("FromContext did not return the stored logger")
	}
	Info(ctx, "via helper")
	if lines := decode(t, &buf); len(lines) != 1 || lines[0]["msg"] != "via helper" {
		t.Fatalf("lines = %v", lines)
	}
}

func TestWithAddsAttrsToEveryRecord(t *testing.T) {
	var buf bytes.Buffer
	ctx := WithContext(context.Background(), New(Config{Output: &buf, Level: "debug"}))
	ctx = With(ctx, "request_id", "req_1")
	ctx = With(ctx, slog.String("user", "u1"))

	Debug(ctx, "a")
	Warn(ctx, "b", "extra", true)
	Error(ctx, "c")
	FromContext(ctx).With("component", "x").InfoContext(ctx, "d")

	lines := decode(t, &buf)
	if len(lines) != 4 {
		t.Fatalf("got %d lines", len(lines))
	}
	for _, m := range lines {
		if m["request_id"] != "req_1" || m["user"] != "u1" {
			t.Errorf("missing context attrs in %v", m)
		}
	}
	if lines[1]["extra"] != true || lines[3]["component"] != "x" {
		t.Errorf("call-site attrs lost: %v", lines)
	}
}

func TestWithDoesNotLeakIntoParent(t *testing.T) {
	var buf bytes.Buffer
	parent := WithContext(context.Background(), New(Config{Output: &buf}))
	parent = With(parent, "a", 1)
	child1 := With(parent, "b", 2)
	_ = With(parent, "c", 3)

	Info(parent, "p")
	Info(child1, "c1")
	lines := decode(t, &buf)
	if _, ok := lines[0]["b"]; ok {
		t.Error("child attr leaked into parent")
	}
	if _, ok := lines[1]["c"]; ok {
		t.Error("sibling attr leaked into child")
	}
	if With(parent) != parent {
		t.Error("With with no args should return ctx unchanged")
	}
}

func TestNewHandlerIsIdempotent(t *testing.T) {
	h := NewHandler(slog.NewJSONHandler(&bytes.Buffer{}, nil))
	if NewHandler(h) != h {
		t.Error("wrapping twice should return the same handler")
	}
}

func TestConcurrentUse(t *testing.T) {
	var buf bytes.Buffer
	var mu sync.Mutex
	l := New(Config{Output: writerFunc(func(p []byte) (int, error) {
		mu.Lock()
		defer mu.Unlock()
		return buf.Write(p)
	})})
	ctx := With(WithContext(context.Background(), l), "k", "v")
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			Info(With(ctx, "i", i), "x")
		}()
	}
	wg.Wait()
	if n := len(decode(t, &buf)); n != 20 {
		t.Errorf("got %d lines", n)
	}
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

func TestContextAttrsAreNotDuplicated(t *testing.T) {
	var buf bytes.Buffer
	base := New(Config{Output: &buf})
	ctx := With(context.Background(), "request_id", "req_1", "caller", "ledger")
	enriched := base.With("request_id", "req_1")
	ctx = WithContext(ctx, enriched)

	Info(ctx, "logger and context")                        // request_id from the logger only
	Info(ctx, "explicit", "caller", "billing")             // the argument wins over the context
	Info(With(ctx, "caller", "payroll"), "set twice")      // the later context value wins
	enriched.WithGroup("g").InfoContext(ctx, "in a group") // context attrs go inside the group
	base.InfoContext(ctx, "plain logger")                  // nothing to hide

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	want := []struct{ requestIDs, callers int }{{1, 1}, {1, 1}, {1, 1}, {2, 1}, {1, 1}}
	for i, line := range lines {
		ids, callers := strings.Count(line, `"request_id"`), strings.Count(line, `"caller"`)
		if ids != want[i].requestIDs || callers != want[i].callers {
			t.Errorf("line %d: %d request_id, %d caller: %s", i, ids, callers, line)
		}
	}
	m := decode(t, &buf)
	if m[1]["caller"] != "billing" || m[2]["caller"] != "payroll" {
		t.Errorf("winners: %v / %v", m[1]["caller"], m[2]["caller"])
	}
	if g, _ := m[3]["g"].(map[string]any); g["request_id"] != "req_1" || m[3]["request_id"] != "req_1" {
		t.Errorf("group line: %v", m[3])
	}
}
