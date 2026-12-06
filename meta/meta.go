// Package meta carries request metadata in the context — the request ID,
// the calling service and the causing event — so servers, clients, event
// consumers and logs agree on it without importing each other.
//
// The request ID doubles as the correlation ID: it follows a request across
// HTTP and gRPC calls and into the events it causes. The causation ID is
// the ID of the event being handled, so events recorded while handling it
// point back at it.
//
// Servers (the HTTP and gRPC adapters in github.com/gokoda/plug) read the
// incoming values and store them with WithRequestID and WithCaller;
// clients read them with RequestID and send them on outgoing calls, so one
// request ID follows a request across services.
package meta

import (
	"context"

	"github.com/gokoda/core/log"
)

// Header names used on the wire. gRPC metadata uses the lower-case forms.
const (
	HeaderRequestID   = "X-Request-ID"
	HeaderCaller      = "X-Caller"
	HeaderCausationID = "X-Causation-ID"
)

type requestIDKey struct{}
type callerKey struct{}
type causationKey struct{}

// WithRequestID returns a copy of ctx carrying the request ID, and adds it
// as "request_id" to every log line written with the context (see
// log.With).
func WithRequestID(ctx context.Context, id string) context.Context {
	if id == "" {
		return ctx
	}
	ctx = context.WithValue(ctx, requestIDKey{}, id)
	return log.With(ctx, "request_id", id)
}

// RequestID returns the request ID carried by ctx, or "".
func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

// WithCaller returns a copy of ctx carrying the name of the service that
// made the request, and adds it as "caller" to log lines.
func WithCaller(ctx context.Context, caller string) context.Context {
	if caller == "" {
		return ctx
	}
	ctx = context.WithValue(ctx, callerKey{}, caller)
	return log.With(ctx, "caller", caller)
}

// Caller returns the calling service carried by ctx, or "".
func Caller(ctx context.Context) string {
	c, _ := ctx.Value(callerKey{}).(string)
	return c
}

// WithCausationID returns a copy of ctx carrying the ID of the event that
// caused the current work, and adds it as "causation_id" to log lines.
func WithCausationID(ctx context.Context, id string) context.Context {
	if id == "" {
		return ctx
	}
	ctx = context.WithValue(ctx, causationKey{}, id)
	return log.With(ctx, "causation_id", id)
}

// CausationID returns the causing event's ID carried by ctx, or "".
func CausationID(ctx context.Context) string {
	id, _ := ctx.Value(causationKey{}).(string)
	return id
}
