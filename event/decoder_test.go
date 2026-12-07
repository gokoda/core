package event_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/gokoda/core/ddd"
	"github.com/gokoda/core/errs"
	"github.com/gokoda/core/event"
)

// A decoder that knows "wire.v1" messages, whose data is the local event's
// note, and skips "wire.ignored".
type wireDecoder struct{}

type localNoted struct{ Note string }

func (localNoted) EventName() string { return "local.noted" }

func (wireDecoder) Decode(m event.Message) (ddd.Event, error) {
	switch m.Name {
	case "wire.v1":
		return localNoted{Note: string(m.Data)}, nil
	case "wire.ignored":
		return nil, event.ErrSkip
	case "wire.broken":
		return nil, errors.New("bad bytes")
	}
	return nil, nil
}

type jsonNoted struct {
	Note string `json:"note"`
}

func (jsonNoted) EventName() string { return "json.noted" }

func TestMuxWithDecoder(t *testing.T) {
	ctx := context.Background()
	mux := event.NewMux(event.WithDecoder(wireDecoder{}))
	var got []string
	event.Handle(mux, func(_ context.Context, e localNoted) error { got = append(got, "local:"+e.Note); return nil })
	event.Handle(mux, func(_ context.Context, e jsonNoted) error { got = append(got, "json:"+e.Note); return nil })

	// Routed by the decoded event's name, not the message's.
	if err := mux.Dispatch(ctx, event.Message{Name: "wire.v1", Data: []byte("hi")}); err != nil {
		t.Fatal(err)
	}
	// Unknown to the decoder: JSON, by the message's name.
	if err := mux.Dispatch(ctx, event.Message{Name: "json.noted", Data: []byte(`{"note":"yo"}`)}); err != nil {
		t.Fatal(err)
	}
	if err := mux.Dispatch(ctx, event.Message{Name: "wire.ignored"}); err != nil {
		t.Errorf("skipped message: %v", err)
	}
	if err := mux.Dispatch(ctx, event.Message{Name: "wire.broken"}); !errs.Is(err, errs.KindInvalid) {
		t.Errorf("broken message: %v, want invalid", err)
	}
	if strings.Join(got, ",") != "local:hi,json:yo" {
		t.Errorf("handled %v", got)
	}
}

type otherNoted struct{}

func (otherNoted) EventName() string { return "local.noted" }

func TestMuxDecodedTypeMismatch(t *testing.T) {
	mux := event.NewMux(event.WithDecoder(wireDecoder{}))
	event.Handle(mux, func(context.Context, otherNoted) error { return nil })
	err := mux.Dispatch(context.Background(), event.Message{Name: "wire.v1"})
	if !errs.Is(err, errs.KindInvalid) || !strings.Contains(err.Error(), "decoded as event_test.localNoted") {
		t.Errorf("err = %v", err)
	}
}

func TestNewMessageCarriesEnvelopeFacts(t *testing.T) {
	env := ddd.Envelope{ID: "evt_1", Name: "x", AggregateID: "agg_1", AggregateType: "Run", AggregateVersion: 3, CorrelationID: "req_1"}
	m := event.NewMessage(env, []byte("raw"))
	if m.ID != "evt_1" || m.Key != "agg_1" || string(m.Data) != "raw" ||
		m.Headers[event.HeaderAggregateVersion] != "3" || m.Headers[event.HeaderRequestID] != "req_1" {
		t.Errorf("message = %+v", m)
	}
}
