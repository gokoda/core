// Package meta carries request metadata in the context — the request ID
// and the calling service — so servers, clients and logs agree on it
// without importing each other.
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
	HeaderRequestID = "X-Request-ID"
	HeaderCaller    = "X-Caller"
)

type requestIDKey struct{}
type callerKey struct{}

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
