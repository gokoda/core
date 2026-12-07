// Package event moves domain events between services. It defines the wire
// Message, the one-method Publisher port that brokers implement, JSON
// encoding from ddd envelopes, and a Mux that routes messages to typed
// handlers by event name.
//
//	msgs, err := event.Marshal(payrun.PullEvents()...)
//	err = publisher.Publish(ctx, msgs...)
//
//	mux := event.NewMux()
//	event.Handle(mux, func(ctx context.Context, e PayRunApproved) error { … })
//	err = mux.Dispatch(ctx, msg)
//
// Core has no broker: github.com/gokoda/plug/pulsar publishes and consumes
// Messages, and github.com/gokoda/porm's outbox stores them. A Mux is itself a
// Publisher that dispatches in-process, which is all most unit tests need.
//
// Events are JSON by default. To choose each event's topic and encoding
// (protobuf, for example), a service provides an Encoder, a Decoder and a
// Router; github.com/gokoda/plug/events builds all three from a list of
// topics.
package event

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/gokoda/core/ddd"
	"github.com/gokoda/core/errs"
)

// Message is an encoded event as it travels through a broker or outbox.
type Message struct {
	ID      string            // unique per message; publishers fill it in when empty
	Name    string            // the event name, used for routing
	Topic   string            // the topic it was received from; set by consumers
	Key     string            // ordering key, usually the aggregate ID
	Time    time.Time         // when the event occurred
	Headers map[string]string // optional metadata, e.g. a request ID
	Data    []byte            // the encoded event (JSON from Marshal)
}

// Encoder turns a recorded event into a message. porm uses one, when the
// service provides it, to encode the events of the aggregates it saves.
type Encoder interface {
	Encode(env ddd.Envelope) (Message, error)
}

// Decoder turns a received message back into an event. A Mux uses one,
// when given, instead of decoding JSON into each handler's type. Decode
// returns a nil event for a message it doesn't know, which the Mux then
// handles as JSON.
type Decoder interface {
	Decode(m Message) (ddd.Event, error)
}

// Router picks the topic a message is published to; "" leaves it to the
// publisher's default topic.
type Router interface {
	Route(m Message) string
}

// ErrSkip, returned by an Encoder or Decoder, drops the event: it isn't
// published, or isn't handled. It is not a failure.
var ErrSkip = errors.New("event: skipped")

// Publisher sends messages. Brokers, outboxes and fakes implement it, so
// the code that produces events doesn't know which one it talks to.
type Publisher interface {
	Publish(ctx context.Context, msgs ...Message) error
}

// Header names for the envelope facts Marshal carries. The request ID key
// matches the one the HTTP, gRPC and Pulsar adapters propagate.
const (
	HeaderRequestID        = "x-request-id"   // correlation: the request that led to the event
	HeaderCausationID      = "x-causation-id" // the event whose handling recorded this one
	HeaderAggregateType    = "aggregate-type"
	HeaderAggregateVersion = "aggregate-version"
)

// Marshal encodes envelopes, usually from ddd.Events or ddd.PullEvents, as
// JSON messages. The envelope's event ID becomes the message ID, and its
// correlation and causation IDs and aggregate type and version travel as
// headers.
func Marshal(envs ...ddd.Envelope) ([]Message, error) {
	out := make([]Message, 0, len(envs))
	for _, env := range envs {
		data, err := json.Marshal(env.Event)
		if err != nil {
			return nil, fmt.Errorf("event: encode %s: %w", env.Name, err)
		}
		out = append(out, NewMessage(env, data))
	}
	return out, nil
}

// NewMessage wraps already encoded data in a message carrying env's facts,
// as Marshal does: the event ID, name, aggregate ID as the key, and the
// correlation and causation IDs and aggregate type and version as headers.
// Encoders use it so every encoding carries the same facts.
func NewMessage(env ddd.Envelope, data []byte) Message {
	headers := map[string]string{}
	set := func(k, v string) {
		if v != "" {
			headers[k] = v
		}
	}
	set(HeaderRequestID, env.CorrelationID)
	set(HeaderCausationID, env.CausationID)
	set(HeaderAggregateType, env.AggregateType)
	if env.AggregateVersion > 0 {
		set(HeaderAggregateVersion, strconv.FormatInt(env.AggregateVersion, 10))
	}
	if len(headers) == 0 {
		headers = nil
	}
	return Message{
		ID:      env.ID,
		Name:    env.Name,
		Key:     env.AggregateID,
		Time:    env.OccurredAt,
		Headers: headers,
		Data:    data,
	}
}

// Unmarshal decodes a message's JSON data into T. A decoding failure is an
// errs.KindInvalid error, which consumers treat as a poison message (sent
// to the dead-letter topic rather than retried).
func Unmarshal[T any](m Message) (T, error) {
	var v T
	if err := json.Unmarshal(m.Data, &v); err != nil {
		return v, errs.Wrap(err, errs.KindInvalid, "cannot decode event %s", m.Name)
	}
	return v, nil
}

type messageKey struct{}

// WithMessage returns a copy of ctx that carries m. Mux.Dispatch does this
// for handlers.
func WithMessage(ctx context.Context, m Message) context.Context {
	return context.WithValue(ctx, messageKey{}, m)
}

// MessageFrom returns the message being handled, for handlers that need its
// ID (for idempotency), key or headers.
func MessageFrom(ctx context.Context) (Message, bool) {
	m, ok := ctx.Value(messageKey{}).(Message)
	return m, ok
}
