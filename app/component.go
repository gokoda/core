package app

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

// Func builds a Component from a name and two functions; either may be nil.
func Func(name string, start, stop func(context.Context) error) Component {
	return funcComponent{name: name, start: start, stop: stop}
}

type funcComponent struct {
	name        string
	start, stop func(context.Context) error
}

func (f funcComponent) Name() string { return f.name }

func (f funcComponent) Start(ctx context.Context) error {
	if f.start == nil {
		return nil
	}
	return f.start(ctx)
}

func (f funcComponent) Stop(ctx context.Context) error {
	if f.stop == nil {
		return nil
	}
	return f.stop(ctx)
}

// Worker builds a Component that runs fn in a goroutine until its context
// is cancelled: a consumer loop, a relay, a scheduler. If fn returns an
// error or panics while the app is running, the app shuts down with that
// error. Returning nil just ends the worker. Stop cancels the context and
// waits for fn to return.
func Worker(name string, fn func(ctx context.Context) error) Component {
	return &worker{name: name, fn: fn}
}

type worker struct {
	name string
	fn   func(context.Context) error

	mu     sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
}

func (w *worker) Name() string { return w.name }

func (w *worker) Start(ctx context.Context) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.done != nil {
		return errors.New("worker already started")
	}
	wctx, cancel := context.WithCancel(ctx)
	w.cancel, w.done = cancel, make(chan struct{})
	go w.run(wctx, w.done)
	return nil
}

func (w *worker) run(ctx context.Context, done chan struct{}) {
	defer close(done)
	defer func() {
		if p := recover(); p != nil {
			Fail(ctx, fmt.Errorf("worker %s panicked: %v", w.name, p))
		}
	}()
	if err := w.fn(ctx); err != nil && ctx.Err() == nil {
		Fail(ctx, fmt.Errorf("worker %s: %w", w.name, err))
	}
}

func (w *worker) Stop(ctx context.Context) error {
	w.mu.Lock()
	cancel, done := w.cancel, w.done
	w.mu.Unlock()
	if done == nil {
		return nil
	}
	cancel()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("worker %s did not stop in time: %w", w.name, ctx.Err())
	}
}
