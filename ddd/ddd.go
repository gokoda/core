// Package ddd holds the building blocks for domain-driven design:
// aggregate roots that record domain events, the envelope events travel in,
// a repository port, entities with typed IDs, value objects, invariant
// checks and specifications.
//
//	type PayRun struct {
//		ddd.Root
//		Status string `db:"status"`
//		Net    int64  `db:"net"`
//	}
//
//	type PayRunApproved struct {
//		By string `json:"by"`
//	}
//
//	func (PayRunApproved) EventName() string { return "payrun.approved" }
//
//	func (p *PayRun) Approve(by string) error {
//		if err := ddd.Rule(p.Status == "draft", "payrun_not_draft", "only draft pay runs can be approved"); err != nil {
//			return err
//		}
//		p.Status = "approved"
//		p.Record(PayRunApproved{By: by})
//		return nil
//	}
//
// A repository saves the aggregate and the events from PullEvents in one
// transaction (github.com/gokoda/porm does this with its outbox).
package ddd

import (
	"context"
	"reflect"
	"slices"
	"time"

	"github.com/gokoda/core/meta"
	"github.com/gokoda/ids"
)

// Event is something that happened in the domain. EventName returns a
// stable name such as "payrun.approved"; consumers route on it, so it must
// not depend on the value (declare it on the value receiver and return a
// constant).
type Event interface {
	EventName() string
}

// Envelope is a recorded event with the facts consumers need to route,
// order, deduplicate and trace it.
type Envelope struct {
	ID               string    // unique event ID ("evt_…"), for consumer-side deduplication
	Event            Event     // the event itself
	Name             string    // Event.EventName()
	AggregateID      string    // the recording Root's ID; brokers use it as the ordering key
	AggregateType    string    // the aggregate's type, such as "PayRun" (see Typed)
	AggregateVersion int64     // the version the aggregate has once the event's change is saved
	OccurredAt       time.Time // when Record was called, in UTC
	CorrelationID    string    // the request that led to the event (core/meta request ID)
	CausationID      string    // the event whose handling recorded this one, if any
}

// Typed lets an aggregate choose the AggregateType of its events; by
// default it is the Go type name.
type Typed interface {
	AggregateType() string
}

// Root is embedded in an aggregate. ID and Version are exported so ORMs and
// encoders map them like any other field; the db tags match
// github.com/gokoda/porm. Version is the version the aggregate was loaded
// at: repositories update "WHERE version = Version" and then increment it.
type Root struct {
	ID      string `db:"id,pk" json:"id"`
	Version int64  `db:"version,version" json:"version"`

	events []Envelope
}

// Aggregate is implemented by every type that embeds Root.
type Aggregate interface {
	AggregateRoot() *Root
}

// AggregateRoot returns r, so code that receives any aggregate can reach
// its Root.
func (r *Root) AggregateRoot() *Root { return r }

// Record adds an event to be published once the aggregate is saved. The
// envelope gets a new event ID, the time, and the version the aggregate
// will have after its next save.
func (r *Root) Record(e Event) {
	r.events = append(r.events, Envelope{
		ID:               ids.New("evt"),
		Event:            e,
		Name:             e.EventName(),
		AggregateVersion: r.Version + 1,
		OccurredAt:       time.Now().UTC(),
	})
}

// Events returns the events recorded since the last PullEvents, without
// clearing them. Use it in tests; repositories use the package-level
// Events and PullEvents, which add the aggregate type and trace IDs.
func (r *Root) Events() []Envelope { return r.stamped(slices.Clone(r.events)) }

// PullEvents returns the recorded events and clears them. Each envelope's
// AggregateID is the Root's ID at the time of the call, so events recorded
// before the ID was set still carry it.
func (r *Root) PullEvents() []Envelope {
	out := r.stamped(r.events)
	r.events = nil
	return out
}

func (r *Root) stamped(evs []Envelope) []Envelope {
	for i := range evs {
		if evs[i].AggregateID == "" {
			evs[i].AggregateID = r.ID
		}
	}
	return evs
}

// Events returns a's recorded events without clearing them, completed with
// the aggregate type and, from ctx, the correlation and causation IDs (see
// core/meta). Repositories call it inside their transaction and PullEvents
// once it commits.
func Events(ctx context.Context, a Aggregate) []Envelope {
	return complete(ctx, a, a.AggregateRoot().Events())
}

// PullEvents is Events, clearing the recorded events.
func PullEvents(ctx context.Context, a Aggregate) []Envelope {
	return complete(ctx, a, a.AggregateRoot().PullEvents())
}

func complete(ctx context.Context, a Aggregate, evs []Envelope) []Envelope {
	typ := TypeOf(a)
	corr, cause := meta.RequestID(ctx), meta.CausationID(ctx)
	for i := range evs {
		if evs[i].AggregateType == "" {
			evs[i].AggregateType = typ
		}
		if evs[i].CorrelationID == "" {
			evs[i].CorrelationID = corr
		}
		if evs[i].CausationID == "" {
			evs[i].CausationID = cause
		}
	}
	return evs
}

// TypeOf returns a's aggregate type: its AggregateType method if it has
// one, otherwise its Go type name.
func TypeOf(a Aggregate) string {
	if t, ok := a.(Typed); ok {
		return t.AggregateType()
	}
	t := reflect.TypeOf(a)
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return t.Name()
}
