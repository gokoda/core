package meta

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/gokoda/core/log"
)

func TestRequestIDAndCaller(t *testing.T) {
	ctx := context.Background()
	if RequestID(ctx) != "" || Caller(ctx) != "" {
		t.Error("empty context should carry nothing")
	}
	if WithRequestID(ctx, "") != ctx || WithCaller(ctx, "") != ctx {
		t.Error("empty values should leave ctx unchanged")
	}

	var buf bytes.Buffer
	ctx = log.WithContext(ctx, log.New(log.Config{Output: &buf}))
	ctx = WithCaller(WithRequestID(ctx, "req_1"), "payrun")
	if RequestID(ctx) != "req_1" || Caller(ctx) != "payrun" {
		t.Errorf("got %q, %q", RequestID(ctx), Caller(ctx))
	}
	log.Info(ctx, "hello")
	if out := buf.String(); !strings.Contains(out, `"request_id":"req_1"`) || !strings.Contains(out, `"caller":"payrun"`) {
		t.Errorf("log line misses metadata: %s", out)
	}
}

func TestCausationID(t *testing.T) {
	ctx := context.Background()
	if CausationID(ctx) != "" || WithCausationID(ctx, "") != ctx {
		t.Error("empty")
	}
	if CausationID(WithCausationID(ctx, "evt_1")) != "evt_1" {
		t.Error("CausationID")
	}
}
