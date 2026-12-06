// Package ddd holds the building blocks for domain-driven design:
// aggregate roots that record domain events, the envelope events travel in,
// a repository port, entities with typed IDs, value objects, invariant
// checks and specifications.
//
//	type PayRun struct {
//		ddd.Root
//		status string
//		net    int64
//	}
//
//	type PayRunApproved struct {
//		By string `json:"by"`
//	}
//
//	func (PayRunApproved) EventName() string { return "payrun.approved" }
//
//	func (p *PayRun) Approve(by string) error {
//		if err := ddd.Rule(p.status == "draft", "payrun_not_draft", "only draft pay runs can be approved"); err != nil {
//			return err
//		}
//		p.status = "approved"
//		p.Record(PayRunApproved{By: by})
//		return nil
//	}
//
// Aggregates keep their state in unexported fields and expose it through
// methods. A repository saves the aggregate and the events from PullEvents
// in one transaction; github.com/gokoda/porm does both, mapping the
// unexported fields to columns itself.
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

// Root is embedded in an aggregate. It keeps the aggregate's identity,
// optimistic-lock version, timestamps and recorded events private, so only
// the aggregate's own methods change them; read them with ID, Version,
// CreateTime, UpdateTime and DeleteTime.
//
// The db tags tell github.com/gokoda/porm what each field is: the primary
// key, the version it checks and increments, the times it stamps on insert
// and update, and the soft-delete time. porm reads and writes these private
// fields itself, so aggregates need no persistence code.
type Root struct {
	id         string     `db:"id,pk"`
	version    int64      `db:"version,version"`
	createTime time.Time  `db:"create_time,created"`
	updateTime time.Time  `db:"update_time,updated"`
	deleteTime *time.Time `db:"delete_time,soft_delete"`

	events []Envelope `db:"-"`
}

// NewRoot starts a new aggregate with the given ID, created now. Use it in
// the aggregate's constructor:
//
//	p := &PayRun{Root: ddd.NewRoot(ids.New("prun")), status: "draft"}
func NewRoot(id string) Root {
	now := time.Now().UTC()
	return Root{id: id, createTime: now, updateTime: now}
}

// RestoreRoot rebuilds the Root of a stored aggregate, for repositories
// that don't use porm.
func RestoreRoot(id string, version int64, createTime, updateTime time.Time, deleteTime *time.Time) Root {
	return Root{id: id, version: version, createTime: createTime, updateTime: updateTime, deleteTime: clonePtr(deleteTime)}
}

// ID returns the aggregate's identity.
func (r *Root) ID() string { return r.id }

// Version returns the version the aggregate was loaded at (0 if it has
// never been saved). Repositories update "WHERE version = Version" and then
// increment it.
func (r *Root) Version() int64 { return r.version }

// IsNew reports whether the aggregate has never been saved.
func (r *Root) IsNew() bool { return r.version == 0 }

// CreateTime returns when the aggregate was created.
func (r *Root) CreateTime() time.Time { return r.createTime }

// UpdateTime returns when the aggregate was last saved (or created).
func (r *Root) UpdateTime() time.Time { return r.updateTime }

// DeleteTime returns when the aggregate was soft-deleted, or nil.
func (r *Root) DeleteTime() *time.Time { return clonePtr(r.deleteTime) }

// IsDeleted reports whether the aggregate is soft-deleted.
func (r *Root) IsDeleted() bool { return r.deleteTime != nil }

// SoftDelete marks the aggregate deleted at the given time; saving it then
// hides it from queries. It reports whether anything changed.
func (r *Root) SoftDelete(at time.Time) bool {
	if r.deleteTime != nil {
		return false
	}
	at = at.UTC()
	r.deleteTime = &at
	return true
}

// Undelete clears a soft delete. It reports whether anything changed.
func (r *Root) Undelete() bool {
	if r.deleteTime == nil {
		return false
	}
	r.deleteTime = nil
	return true
}

func clonePtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	c := *t
	return &c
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
		AggregateVersion: r.version + 1,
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
			evs[i].AggregateID = r.id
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
