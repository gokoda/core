package event

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"sync"

	"github.com/gokoda/core/ddd"
	"github.com/gokoda/core/errs"
	"github.com/gokoda/core/meta"
)

// Mux routes messages to handlers by event name. The zero value is ready to
// use, and a Mux is safe for concurrent use.
type Mux struct {
	mu       sync.RWMutex
	handlers map[string][]handler
	decoder  Decoder
}

// handler gets the message and, when the Mux has a Decoder that knew it,
// the decoded event.
type handler func(ctx context.Context, msg Message, e ddd.Event) error

// MuxOption configures a Mux.
type MuxOption func(*Mux)

// WithDecoder decodes every message with d before routing it. The decoded
// event's name chooses the handlers, so a service can decode another
// service's messages into its own event types. Messages d doesn't know
// are routed by their name and decoded as JSON, as without a Decoder.
func WithDecoder(d Decoder) MuxOption { return func(m *Mux) { m.decoder = d } }

// NewMux returns an empty Mux.
func NewMux(opts ...MuxOption) *Mux {
	m := &Mux{}
	for _, o := range opts {
		o(m)
	}
	return m
}

// Handle registers h for events of type T, routed by T's EventName. The
// event comes from the Mux's Decoder, or else from decoding the message's
// JSON into a T; a decoding error, or a decoded event that isn't a T, is
// returned as errs.KindInvalid without calling h.
func Handle[T ddd.Event](m *Mux, h func(ctx context.Context, e T) error) {
	m.add(eventName[T](), func(ctx context.Context, msg Message, decoded ddd.Event) error {
		if decoded == nil {
			e, err := Unmarshal[T](msg)
			if err != nil {
				return err
			}
			return h(ctx, e)
		}
		e, ok := decoded.(T)
		if !ok {
			return errs.Invalid("event %s decoded as %T, but its handler takes %s", msg.Name, decoded, reflect.TypeFor[T]())
		}
		return h(ctx, e)
	})
}

// HandleFunc registers h for messages with the given event name, without
// decoding. Several handlers may share a name; they run in the order they
// were registered.
func (m *Mux) HandleFunc(name string, h func(ctx context.Context, msg Message) error) {
	m.add(name, func(ctx context.Context, msg Message, _ ddd.Event) error { return h(ctx, msg) })
}

func (m *Mux) add(name string, h handler) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.handlers == nil {
		m.handlers = make(map[string][]handler)
	}
	m.handlers[name] = append(m.handlers[name], h)
}

// Dispatch calls every handler registered for msg.Name (or, with a
// Decoder, the decoded event's name), in order, with a
// context that carries msg (see MessageFrom), the message's request ID if
// the context has none, and msg.ID as the causation ID (see core/meta), so
// events recorded by the handlers point back at this one. All handlers run
// even if one fails; their errors are joined. A message with no handlers is
// ignored and Dispatch returns nil, as is one the Decoder skips (ErrSkip).
// Any other decoding error is returned as errs.KindInvalid.
func (m *Mux) Dispatch(ctx context.Context, msg Message) error {
	name, decoded := msg.Name, ddd.Event(nil)
	if m.decoder != nil {
		e, err := m.decoder.Decode(msg)
		switch {
		case errors.Is(err, ErrSkip):
			return nil
		case err != nil:
			return errs.Wrap(err, errs.KindInvalid, "cannot decode event %s", msg.Name)
		case e != nil:
			name, decoded = e.EventName(), e
		}
	}
	m.mu.RLock()
	hs := m.handlers[name]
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
		if err := h(ctx, msg, decoded); err != nil {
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
