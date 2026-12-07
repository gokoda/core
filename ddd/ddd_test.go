package ddd

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gokoda/core/meta"
)

type approved struct{ By string }

func (approved) EventName() string { return "payrun.approved" }

type paid struct{ Amount int64 }

func (paid) EventName() string { return "payrun.paid" }

type payRun struct {
	Root
	status string
}

func TestRecordAndPull(t *testing.T) {
	p := &payRun{Root: NewRoot("run_1")}
	before := time.Now().UTC()
	p.Record(approved{By: "ada"})
	p.Record(paid{Amount: 100})

	if got := p.Events(); len(got) != 2 || got[0].AggregateID != "run_1" {
		t.Fatalf("Events = %+v", got)
	}
	if len(p.Events()) != 2 {
		t.Fatal("Events must not clear")
	}

	evs := p.PullEvents()
	if len(evs) != 2 {
		t.Fatalf("PullEvents len = %d", len(evs))
	}
	if evs[0].Name != "payrun.approved" || evs[1].Name != "payrun.paid" {
		t.Errorf("names = %s, %s", evs[0].Name, evs[1].Name)
	}
	if evs[0].Event.(approved).By != "ada" {
		t.Errorf("event = %+v", evs[0].Event)
	}
	for _, e := range evs {
		if e.AggregateID != "run_1" {
			t.Errorf("AggregateID = %q", e.AggregateID)
		}
		if e.OccurredAt.Before(before) || e.OccurredAt.Location() != time.UTC {
			t.Errorf("OccurredAt = %v", e.OccurredAt)
		}
	}
	if len(p.PullEvents()) != 0 || len(p.Events()) != 0 {
		t.Error("PullEvents did not clear")
	}
}

func TestRoot(t *testing.T) {
	before := time.Now().UTC()
	r := NewRoot("run_1")
	if r.ID() != "run_1" || r.Version() != 0 || !r.IsNew() || r.CreateTime().Before(before) || !r.UpdateTime().Equal(r.CreateTime()) {
		t.Errorf("NewRoot = %+v", r)
	}
	if r.IsDeleted() || r.DeleteTime() != nil {
		t.Error("a new root is not deleted")
	}
	at := time.Date(2026, 12, 6, 10, 0, 0, 0, time.FixedZone("x", 3600))
	if !r.SoftDelete(at) || r.SoftDelete(at) || !r.IsDeleted() || r.DeleteTime().Location() != time.UTC {
		t.Errorf("SoftDelete = %v", r.DeleteTime())
	}
	*r.DeleteTime() = time.Time{}
	if r.DeleteTime().IsZero() {
		t.Error("DeleteTime must return a copy")
	}
	if !r.Undelete() || r.Undelete() || r.IsDeleted() {
		t.Error("Undelete")
	}

	created := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	stored := RestoreRoot("run_2", 7, created, created.Add(time.Hour), &at)
	if stored.ID() != "run_2" || stored.Version() != 7 || stored.IsNew() || !stored.CreateTime().Equal(created) || !stored.IsDeleted() {
		t.Errorf("RestoreRoot = %+v", stored)
	}
}

func TestAggregateInterface(t *testing.T) {
	var a Aggregate = &payRun{Root: RestoreRoot("x", 3, time.Time{}, time.Time{}, nil)}
	if a.AggregateRoot() != &a.(*payRun).Root {
		t.Error("AggregateRoot should return the embedded root")
	}
}

func TestRootFieldsArePrivateAndUntagged(t *testing.T) {
	// github.com/gokoda/porm knows Root's fields by these names.
	want := []string{"id", "version", "createTime", "updateTime", "deleteTime", "events"}
	typ := reflect.TypeFor[Root]()
	var got []string
	for i := range typ.NumField() {
		f := typ.Field(i)
		got = append(got, f.Name)
		if f.IsExported() {
			t.Errorf("Root.%s is exported", f.Name)
		}
		if f.Tag != "" {
			t.Errorf("Root.%s has tag %q; the domain carries no persistence detail", f.Name, f.Tag)
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Root fields = %v, want %v", got, want)
	}
	b, _ := json.Marshal(payRun{Root: NewRoot("run_1")})
	if string(b) != `{}` {
		t.Errorf("an aggregate's state must not leak through json: %s", b)
	}
}

type namedRun struct{ Root }

func (*namedRun) AggregateType() string { return "payroll.run" }

func TestEnvelopeFacts(t *testing.T) {
	p := &payRun{Root: RestoreRoot("run_1", 4, time.Time{}, time.Time{}, nil)}
	p.Record(approved{By: "ada"})
	p.Record(paid{Amount: 5})
	evs := p.Events()
	if !strings.HasPrefix(evs[0].ID, "evt_") || evs[0].ID == evs[1].ID {
		t.Errorf("event IDs = %s, %s", evs[0].ID, evs[1].ID)
	}
	if evs[0].AggregateVersion != 5 || evs[1].AggregateVersion != 5 {
		t.Errorf("events should carry the version after the next save: %d", evs[0].AggregateVersion)
	}

	ctx := meta.WithCausationID(meta.WithRequestID(context.Background(), "req_1"), "evt_cause")
	got := Events(ctx, p)
	if got[0].AggregateType != "payRun" || got[0].CorrelationID != "req_1" || got[0].CausationID != "evt_cause" {
		t.Errorf("completed envelope = %+v", got[0])
	}
	if len(p.Events()) != 2 {
		t.Error("Events must not clear")
	}
	pulled := PullEvents(context.Background(), p)
	if len(pulled) != 2 || pulled[0].CorrelationID != "" || len(p.Events()) != 0 {
		t.Errorf("PullEvents = %+v", pulled)
	}

	n := &namedRun{}
	n.Record(approved{})
	if Events(context.Background(), n)[0].AggregateType != "payroll.run" || TypeOf(n) != "payroll.run" {
		t.Error("Typed should choose the aggregate type")
	}
}
