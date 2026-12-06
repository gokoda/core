package event

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gokoda/core/ddd"
	"github.com/gokoda/core/errs"
	"github.com/gokoda/core/meta"
)

type approved struct {
	By string `json:"by"`
}

func (approved) EventName() string { return "payrun.approved" }

type paid struct {
	Amount int64 `json:"amount"`
}

func (*paid) EventName() string { return "payrun.paid" }

type payRun struct{ ddd.Root }

func TestMarshal(t *testing.T) {
	p := &payRun{Root: ddd.NewRoot("run_1")}
	p.Record(approved{By: "ada"})
	p.Record(&paid{Amount: 500})

	msgs, err := Marshal(p.PullEvents()...)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 2 {
		t.Fatalf("len = %d", len(msgs))
	}
	m := msgs[0]
	if !strings.HasPrefix(m.ID, "evt_") || m.Name != "payrun.approved" || m.Key != "run_1" || m.Time.IsZero() || string(m.Data) != `{"by":"ada"}` {
		t.Errorf("message = %+v", m)
	}
	if string(msgs[1].Data) != `{"amount":500}` {
		t.Errorf("pointer event data = %s", msgs[1].Data)
	}
}

type unencodable struct{ C chan int }

func (unencodable) EventName() string { return "bad" }

func TestMarshalError(t *testing.T) {
	_, err := Marshal(ddd.Envelope{Event: unencodable{}, Name: "bad"})
	if err == nil || !strings.Contains(err.Error(), "encode bad") {
		t.Fatalf("err = %v", err)
	}
}

func TestUnmarshal(t *testing.T) {
	e, err := Unmarshal[approved](Message{Data: []byte(`{"by":"ada"}`)})
	if err != nil || e.By != "ada" {
		t.Fatalf("e = %+v, err = %v", e, err)
	}
	_, err = Unmarshal[approved](Message{Name: "payrun.approved", Data: []byte(`{`)})
	if !errs.Is(err, errs.KindInvalid) {
		t.Errorf("decode error kind = %v", errs.KindOf(err))
	}
}

func TestMuxRoutesByName(t *testing.T) {
	mux := NewMux()
	var got []string
	Handle(mux, func(ctx context.Context, e approved) error {
		m, ok := MessageFrom(ctx)
		if !ok || m.ID != "m1" {
			t.Errorf("MessageFrom = %+v, %v", m, ok)
		}
		got = append(got, "approved:"+e.By)
		return nil
	})
	Handle(mux, func(ctx context.Context, e *paid) error {
		got = append(got, "paid")
		return nil
	})

	ctx := context.Background()
	if err := mux.Dispatch(ctx, Message{ID: "m1", Name: "payrun.approved", Data: []byte(`{"by":"ada"}`)}); err != nil {
		t.Fatal(err)
	}
	if err := mux.Dispatch(ctx, Message{Name: "payrun.paid", Data: []byte(`{"amount":1}`)}); err != nil {
		t.Fatal(err)
	}
	if err := mux.Dispatch(ctx, Message{Name: "unknown"}); err != nil {
		t.Errorf("unknown event should be ignored, got %v", err)
	}
	if strings.Join(got, ",") != "approved:ada,paid" {
		t.Errorf("got = %v", got)
	}
	if names := mux.Names(); strings.Join(names, ",") != "payrun.approved,payrun.paid" {
		t.Errorf("Names = %v", names)
	}
	if _, ok := MessageFrom(ctx); ok {
		t.Error("MessageFrom on a plain context should be false")
	}
}

func TestMuxDecodeErrorSkipsHandler(t *testing.T) {
	var mux Mux // zero value works
	called := false
	Handle(&mux, func(context.Context, approved) error { called = true; return nil })
	err := mux.Dispatch(context.Background(), Message{Name: "payrun.approved", Data: []byte("nope")})
	if !errs.Is(err, errs.KindInvalid) || called {
		t.Fatalf("err = %v, called = %v", err, called)
	}
}

func TestMuxRunsAllHandlersAndJoinsErrors(t *testing.T) {
	mux := NewMux()
	e1, e2 := errors.New("e1"), errors.New("e2")
	var order []int
	mux.HandleFunc("x", func(context.Context, Message) error { order = append(order, 1); return e1 })
	mux.HandleFunc("x", func(context.Context, Message) error { order = append(order, 2); return nil })
	mux.HandleFunc("x", func(context.Context, Message) error { order = append(order, 3); return e2 })

	err := mux.Dispatch(context.Background(), Message{Name: "x"})
	if !errors.Is(err, e1) || !errors.Is(err, e2) || len(order) != 3 {
		t.Fatalf("err = %v, order = %v", err, order)
	}
	single := NewMux()
	single.HandleFunc("y", func(context.Context, Message) error { return errs.Unavailable("down") })
	if err := single.Dispatch(context.Background(), Message{Name: "y"}); !errs.Is(err, errs.KindUnavailable) {
		t.Errorf("single handler error should be returned as is, got %v", err)
	}
}

func TestMuxAsPublisher(t *testing.T) {
	var _ Publisher = (*Mux)(nil)
	mux := NewMux()
	var seen []string
	Handle(mux, func(ctx context.Context, e approved) error { seen = append(seen, e.By); return nil })
	mux.HandleFunc("fails", func(context.Context, Message) error { return errors.New("boom") })

	p := &payRun{Root: ddd.NewRoot("run_1")}
	p.Record(approved{By: "a"})
	p.Record(approved{By: "b"})
	msgs, _ := Marshal(p.PullEvents()...)
	var pub Publisher = mux
	if err := pub.Publish(context.Background(), msgs...); err != nil {
		t.Fatal(err)
	}
	if strings.Join(seen, "") != "ab" {
		t.Errorf("seen = %v", seen)
	}
	err := pub.Publish(context.Background(), Message{Name: "fails"}, msgs[0])
	if err == nil || !strings.Contains(err.Error(), "event fails: boom") || len(seen) != 2 {
		t.Errorf("err = %v, seen = %v", err, seen)
	}
}

func TestMuxConcurrent(t *testing.T) {
	mux := NewMux()
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			mux.HandleFunc("x", func(context.Context, Message) error { return nil })
			_ = mux.Dispatch(context.Background(), Message{Name: "x", Time: time.Now()})
			_ = mux.Names()
		})
	}
	wg.Wait()
}

func TestMarshalCarriesTraceHeaders(t *testing.T) {
	p := &payRun{Root: ddd.RestoreRoot("run_1", 2, time.Time{}, time.Time{}, nil)}
	p.Record(approved{By: "ada"})
	ctx := meta.WithCausationID(meta.WithRequestID(context.Background(), "req_1"), "evt_0")
	msgs, _ := Marshal(ddd.PullEvents(ctx, p)...)
	h := msgs[0].Headers
	if h[HeaderRequestID] != "req_1" || h[HeaderCausationID] != "evt_0" || h[HeaderAggregateType] != "payRun" || h[HeaderAggregateVersion] != "3" {
		t.Errorf("headers = %v", h)
	}
	bare, _ := Marshal(ddd.Envelope{Event: approved{}, Name: "payrun.approved"})
	if bare[0].Headers != nil {
		t.Errorf("no facts, no headers: %v", bare[0].Headers)
	}
}

func TestDispatchSetsCausationAndCorrelation(t *testing.T) {
	mux := NewMux()
	var got []string
	Handle(mux, func(ctx context.Context, e approved) error {
		// An aggregate saved here records events caused by this message.
		q := &payRun{Root: ddd.NewRoot("run_2")}
		q.Record(&paid{})
		env := ddd.Events(ctx, q)[0]
		got = append(got, meta.RequestID(ctx), meta.CausationID(ctx), env.CorrelationID, env.CausationID)
		return nil
	})
	msg := Message{ID: "evt_1", Name: "payrun.approved", Data: []byte(`{}`), Headers: map[string]string{HeaderRequestID: "req_9"}}
	_ = mux.Dispatch(context.Background(), msg)
	if strings.Join(got, ",") != "req_9,evt_1,req_9,evt_1" {
		t.Errorf("got %v", got)
	}
	got = nil
	_ = mux.Dispatch(meta.WithRequestID(context.Background(), "req_ctx"), msg)
	if got[0] != "req_ctx" {
		t.Errorf("a request ID already in the context wins: %v", got)
	}
}
