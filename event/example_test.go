package event_test

import (
	"context"
	"fmt"

	"github.com/gokoda/core/ddd"
	"github.com/gokoda/core/event"
)

type PayRun struct{ ddd.Root }

type PayRunApproved struct {
	By string `json:"by"`
}

func (PayRunApproved) EventName() string { return "payrun.approved" }

func Example() {
	// Consumer side: route events to typed handlers.
	mux := event.NewMux()
	event.Handle(mux, func(ctx context.Context, e PayRunApproved) error {
		msg, _ := event.MessageFrom(ctx)
		fmt.Printf("%s approved by %s\n", msg.Key, e.By)
		return nil
	})

	// Producer side: record on the aggregate, encode, publish.
	p := &PayRun{Root: ddd.Root{ID: "run_1"}}
	p.Record(PayRunApproved{By: "ada"})
	msgs, _ := event.Marshal(p.PullEvents()...)

	var pub event.Publisher = mux // in-memory here; a broker in production
	_ = pub.Publish(context.Background(), msgs...)
	// Output: run_1 approved by ada
}
