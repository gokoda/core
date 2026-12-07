package log

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"
)

func TestPrettyLine(t *testing.T) {
	var buf bytes.Buffer
	l := slog.New(NewPrettyHandler(&buf, PrettyOptions{Hide: []string{"service"}})).With("service", "payroll")
	l.Info("started", "component", "postgres", "took", 29757042*time.Nanosecond, "note", "two words")
	l.Debug("hidden")
	got := buf.String()
	for _, want := range []string{"INFO  postgres         started took=29.8ms note=\"two words\"\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("output %q\nlacks %q", got, want)
		}
	}
	if strings.Contains(got, "payroll") || strings.Contains(got, "hidden") || strings.Contains(got, "\x1b[") {
		t.Errorf("hidden key, debug line or colors in %q", got)
	}
}

func TestPrettyErrorsAndGroups(t *testing.T) {
	var buf bytes.Buffer
	l := slog.New(NewPrettyHandler(&buf, PrettyOptions{Level: slog.LevelDebug, Color: true}))
	l.WithGroup("req").Error("stopped with error", "err", errors.New("start pulsar: TopicNotFound\ncannot create the topic"), slog.Group("peer", "port", 6650))
	got := buf.String()
	lines := strings.Split(strings.TrimRight(got, "\n"), "\n")
	if len(lines) != 3 {
		t.Fatalf("want the message and two error lines, got %q", got)
	}
	for _, want := range []string{"ERROR", "req.peer.port=", "6650", "req.err: ", "TopicNotFound", "cannot create the topic", "\x1b[31m"} {
		if !strings.Contains(got, want) {
			t.Errorf("output %q\nlacks %q", got, want)
		}
	}
	if !strings.HasPrefix(lines[2], strings.Repeat(" ", 30)) {
		t.Errorf("continuation not indented: %q", lines[2])
	}
}

func TestFormatDuration(t *testing.T) {
	for d, want := range map[time.Duration]string{
		84: "84ns", 4712: "4.71µs", 29757042: "29.8ms", 1523456789: "1.52s", 150 * time.Second: "2m30s",
	} {
		if got := formatDuration(d); got != want {
			t.Errorf("formatDuration(%d) = %q, want %q", d, got, want)
		}
	}
}

func TestAutoFormat(t *testing.T) {
	var buf bytes.Buffer
	if (Config{Output: &buf}).Pretty() || (Config{Format: "auto", Output: &buf}).Pretty() {
		t.Error("auto chose pretty for a buffer")
	}
	if !(Config{Format: "pretty", Output: &buf}).Pretty() || (Config{Format: "pretty", Output: &buf}).Color() {
		t.Error("pretty not forced, or colored off a terminal")
	}
	New(Config{Format: "pretty", Output: &buf}).Info("hi", "service", "s", "version", "v")
	if got := buf.String(); !strings.Contains(got, "INFO") || strings.Contains(got, "service=") {
		t.Errorf("pretty New = %q", got)
	}
}

func TestPrettyColumnFitsLongerNames(t *testing.T) {
	var buf bytes.Buffer
	l := slog.New(NewPrettyHandler(&buf, PrettyOptions{}))
	l.Info("a", "component", "postgres")
	l.With("x", 1).Info("b", "component", "pulsar-publisher-dlq") // 20: widens every clone
	l.Info("c", "component", "grpc")
	l.Info("d", "component", "pulsar-publisher:persistent://acme/ns/events") // too long: overflows
	lines := strings.Split(strings.TrimRight(buf.String(), "\n"), "\n")
	col := func(i int) int { return strings.Index(lines[i], " "+string(rune('a'+i))) }
	if col(0) != len("15:04:05.000 INFO  ")+16 {
		t.Errorf("first line: message at %d in %q", col(0), lines[0])
	}
	if col(1) != col(2) || col(1) != len("15:04:05.000 INFO  ")+20 {
		t.Errorf("widened lines don't line up:\n%s", buf.String())
	}
	if col(3) <= col(2) {
		t.Errorf("an over-long name was cut:\n%s", buf.String())
	}
}
