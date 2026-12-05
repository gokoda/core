// Package ddd holds small building blocks for domain-driven design:
// domain events and an aggregate root that records them.
//
//	type PayRun struct {
//		ddd.Root
//		status string
//	}
//
//	func (p *PayRun) Approve(by string, at time.Time) {
//		p.status = "approved"
//		p.Record(PayRunApproved{Event: ddd.NewEvent(p.ID(), at), By: by})
//	}
//
// A repository saves the aggregate, then publishes what PullEvents returns
// (usually through an outbox, in the same transaction).
package ddd

import "time"

// Event is something that happened in the domain.
type Event interface {
	EventName() string
	AggregateID() string
	OccurredAt() time.Time
}

// BaseEvent carries the fields every event has. Embed it and add
// EventName to the concrete type.
type BaseEvent struct {
	Aggregate string    `json:"aggregate_id"`
	At        time.Time `json:"occurred_at"`
}

// NewEvent returns the common fields for an event on aggregate id.
func NewEvent(aggregateID string, at time.Time) BaseEvent {
	return BaseEvent{Aggregate: aggregateID, At: at.UTC()}
}

func (e BaseEvent) AggregateID() string   { return e.Aggregate }
func (e BaseEvent) OccurredAt() time.Time { return e.At }

// Root is embedded in an aggregate. It holds the aggregate's identity, a
// version for optimistic concurrency, and the events recorded since load.
type Root struct {
	id      string
	version int64
	events  []Event
}

// Init sets the identity and the version the aggregate was loaded at.
// Call it in constructors and when rebuilding from storage.
func (r *Root) Init(id string, version int64) {
	r.id, r.version = id, version
}

// ID returns the aggregate's identity.
func (r *Root) ID() string { return r.id }

// Version returns the version the aggregate was loaded at. Repositories
// save with "WHERE version = Version()" and set it to Version()+1.
func (r *Root) Version() int64 { return r.version }

// Record adds an event to be published once the aggregate is saved.
func (r *Root) Record(e Event) { r.events = append(r.events, e) }

// PullEvents returns the recorded events and clears them.
func (r *Root) PullEvents() []Event {
	out := r.events
	r.events = nil
	return out
}

// Saved moves the aggregate to the version a repository just wrote.
func (r *Root) Saved(version int64) { r.version = version }
