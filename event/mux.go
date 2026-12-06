package event

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"sync"

	"github.com/gokoda/core/ddd"
	"github.com/gokoda/core/meta"
)

// Mux routes messages to handlers by event name. The zero value is ready to
// use, and a Mux is safe for concurrent use.
type Mux struct {
	mu       sync.RWMutex
	handlers map[string][]func(context.Context, Message) error
}

// NewMux returns an empty Mux.
func NewMux() *Mux { return &Mux{} }

// Handle registers h for events of type T, routed by T's EventName. The
// message data is decoded into a T before h is called; a decoding error is
// returned as errs.KindInvalid without calling h.
func Handle[T ddd.Event](m *Mux, h func(ctx context.Context, e T) error) {
	m.HandleFunc(eventName[T](), func(ctx context.Context, msg Message) error {
		e, err := Unmarshal[T](msg)
		if err != nil {
			return err
		}
		return h(ctx, e)
	})
}

// HandleFunc registers h for messages with the given event name, without
// decoding. Several handlers may share a name; they run in the order they
// were registered.
func (m *Mux) HandleFunc(name string, h func(ctx context.Context, msg Message) error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.handlers == nil {
		m.handlers = make(map[string][]func(context.Context, Message) error)
	}
	m.handlers[name] = append(m.handlers[name], h)
}

// Dispatch calls every handler registered for msg.Name, in order, with a
// context that carries msg (see MessageFrom), the message's request ID if
// the context has none, and msg.ID as the causation ID (see core/meta), so
// events recorded by the handlers point back at this one. All handlers run
// even if one fails; their errors are joined. A message with no handlers is
// ignored and Dispatch returns nil.
func (m *Mux) Dispatch(ctx context.Context, msg Message) error {
	m.mu.RLock()
	hs := m.handlers[msg.Name]
	m.mu.RUnlock()
	if len(hs) == 0 {
		return nil
	}
	ctx = WithMessage(ctx, msg)
	if meta.RequestID(ctx) == "" {
		ctx = meta.WithRequestID(ctx, msg.Headers[HeaderRequestID])
	}
	ctx = meta.WithCausationID(ctx, msg.ID)
	var errs []error
	for _, h := range hs {
		if err := h(ctx, msg); err != nil {
			errs = append(errs, err)
		}
	}
	if len(errs) == 1 {
		return errs[0]
	}
	return errors.Join(errs...)
}

// Publish dispatches each message in-process, in order, which makes a Mux
// an in-memory Publisher for tests and single-process setups. It stops at
// the first message whose handlers fail.
func (m *Mux) Publish(ctx context.Context, msgs ...Message) error {
	for _, msg := range msgs {
		if err := m.Dispatch(ctx, msg); err != nil {
			return fmt.Errorf("event %s: %w", msg.Name, err)
		}
	}
	return nil
}

// Names returns the event names that have handlers, sorted. Consumers use
// it to know what to subscribe to.
func (m *Mux) Names() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	names := make([]string, 0, len(m.handlers))
	for n := range m.handlers {
		names = append(names, n)
	}
	slices.Sort(names)
	return names
}

// eventName returns T's event name, allocating a value when T is a pointer
// type so the method is never called on nil.
func eventName[T ddd.Event]() string {
	var zero T
	if t := reflect.TypeFor[T](); t.Kind() == reflect.Pointer {
		return reflect.New(t.Elem()).Interface().(ddd.Event).EventName()
	}
	return zero.EventName()
}
