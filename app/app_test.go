package app_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"reflect"
	"testing"
	"time"

	"gokoda.dev/core/app"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

func recorder(name string, trace *[]string, startErr error) app.Component {
	return app.Func(name,
		func(context.Context) error { *trace = append(*trace, "start "+name); return startErr },
		func(context.Context) error { *trace = append(*trace, "stop "+name); return nil },
	)
}

func TestRunStartsInOrderAndStopsInReverse(t *testing.T) {
	var trace []string
	a := app.New(quiet)
	a.Add(recorder("db", &trace, nil), recorder("grpc", &trace, nil))

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error)
	go func() { done <- a.Run(ctx) }()
	time.Sleep(20 * time.Millisecond)
	cancel()

	if err := <-done; err != nil {
		t.Fatalf("Run = %v, want nil", err)
	}
	want := []string{"start db", "start grpc", "stop grpc", "stop db"}
	if !reflect.DeepEqual(trace, want) {
		t.Fatalf("trace = %v, want %v", trace, want)
	}
}

func TestFailedStartStopsOnlyWhatStarted(t *testing.T) {
	var trace []string
	boom := errors.New("port in use")
	a := app.New(quiet)
	a.Add(recorder("db", &trace, nil), recorder("http", &trace, boom), recorder("consumer", &trace, nil))

	err := a.Run(context.Background())
	if !errors.Is(err, boom) {
		t.Fatalf("Run = %v, want it to wrap %v", err, boom)
	}
	want := []string{"start db", "start http", "stop db"}
	if !reflect.DeepEqual(trace, want) {
		t.Fatalf("trace = %v, want %v", trace, want)
	}
}

func TestFailTriggersShutdown(t *testing.T) {
	boom := errors.New("pulsar disconnected")
	a := app.New(quiet)
	a.Add(app.Func("consumer", func(context.Context) error {
		go a.Fail(boom)
		return nil
	}, nil))

	if err := a.Run(context.Background()); !errors.Is(err, boom) {
		t.Fatalf("Run = %v, want it to wrap %v", err, boom)
	}
}
