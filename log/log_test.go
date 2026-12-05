package log_test

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	"gokoda.dev/core/log"
)

func TestNewAddsServiceAndRespectsLevel(t *testing.T) {
	var buf bytes.Buffer
	l := log.New(log.Options{Service: "payrun-service", Level: "warn", Output: &buf})

	l.Info("hidden")
	l.Warn("shown", "run", "2026-12")

	var line map[string]any
	if err := json.Unmarshal(buf.Bytes(), &line); err != nil {
		t.Fatalf("want exactly one JSON line, got %q: %v", buf.String(), err)
	}
	if line["service"] != "payrun-service" || line["msg"] != "shown" || line["run"] != "2026-12" {
		t.Fatalf("unexpected line: %v", line)
	}
}

func TestContextRoundTrip(t *testing.T) {
	l := log.New(log.Options{Service: "x"})
	if got := log.FromContext(log.WithContext(context.Background(), l)); got != l {
		t.Fatal("FromContext should return the logger put in by WithContext")
	}
	if log.FromContext(context.Background()) == nil {
		t.Fatal("FromContext should fall back to the default logger")
	}
}
