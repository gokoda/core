package ddd_test

import (
	"testing"
	"time"

	"gokoda.dev/core/ddd"
)

type runApproved struct {
	ddd.BaseEvent
	By string
}

func (runApproved) EventName() string { return "payrun.approved" }

type payRun struct {
	ddd.Root
	status string
}

func newPayRun(id string) *payRun {
	p := &payRun{status: "reviewed"}
	p.Init(id, 3)
	return p
}

func (p *payRun) approve(by string, at time.Time) {
	p.status = "approved"
	p.Record(runApproved{BaseEvent: ddd.NewEvent(p.ID(), at), By: by})
}

func TestRecordAndPullEvents(t *testing.T) {
	at := time.Date(2026, 12, 31, 9, 0, 0, 0, time.UTC)
	p := newPayRun("run-2026-12")
	p.approve("finance-approver", at)

	events := p.PullEvents()
	if len(events) != 1 {
		t.Fatalf("got %d events, want 1", len(events))
	}
	e := events[0]
	if e.EventName() != "payrun.approved" || e.AggregateID() != "run-2026-12" || !e.OccurredAt().Equal(at) {
		t.Fatalf("unexpected event: %+v", e)
	}
	if len(p.PullEvents()) != 0 {
		t.Fatal("PullEvents should clear the recorded events")
	}
}

func TestVersionTracksSaves(t *testing.T) {
	p := newPayRun("run-1")
	if p.Version() != 3 {
		t.Fatalf("Version = %d, want 3", p.Version())
	}
	p.Saved(p.Version() + 1)
	if p.Version() != 4 {
		t.Fatalf("Version = %d, want 4", p.Version())
	}
}
