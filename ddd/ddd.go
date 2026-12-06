// Package ddd holds the building blocks for domain-driven design: an
// aggregate root that records domain events, and the envelope those events
// travel in.
//
//	type PayRun struct {
//		ddd.Root
//		Status string `db:"status"`
//	}
//
//	type PayRunApproved struct {
//		By string `json:"by"`
//	}
//
//	func (PayRunApproved) EventName() string { return "payrun.approved" }
//
//	func (p *PayRun) Approve(by string) error {
//		if p.Status != "draft" {
//			return errs.Precondition("only draft pay runs can be approved")
//		}
//		p.Status = "approved"
//		p.Record(PayRunApproved{By: by})
//		return nil
//	}
//
// A repository saves the aggregate and the events from PullEvents in one
// transaction (github.com/gokoda/orm does this with its outbox).
package ddd

import (
	"slices"
	"time"
)

// Event is something that happened in the domain. EventName returns a
// stable name such as "payrun.approved"; consumers route on it, so it must
// not depend on the value (declare it on the value receiver and return a
// constant).
type Event interface {
	EventName() string
}

// Envelope is a recorded event with the facts every event needs.
type Envelope struct {
	Event       Event
	Name        string    // Event.EventName()
	AggregateID string    // the recording Root's ID; brokers use it as the ordering key
	OccurredAt  time.Time // when Record was called, in UTC
}

// Root is embedded in an aggregate. ID and Version are exported so ORMs and
// encoders map them like any other field; the db tags match github.com/gokoda/orm.
// Version is the version the aggregate was loaded at: repositories update
// "WHERE version = Version" and then increment it.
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

// Record adds an event to be published once the aggregate is saved.
func (r *Root) Record(e Event) {
	r.events = append(r.events, Envelope{Event: e, Name: e.EventName(), OccurredAt: time.Now().UTC()})
}

// Events returns the events recorded since the last PullEvents, without
// clearing them. Use it in tests.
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
