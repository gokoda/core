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
	Status string `db:"status" json:"status"`
}

func TestRecordAndPull(t *testing.T) {
	p := &payRun{}
	before := time.Now().UTC()
	p.Record(approved{By: "ada"}) // recorded before the ID is set
	p.ID = "run_1"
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

func TestPullDoesNotOverwriteKeyOfEarlierPull(t *testing.T) {
	p := &payRun{Root: Root{ID: "a"}}
	p.Record(paid{})
	evs := p.Events()
	p.ID = "b"
	if evs[0].AggregateID != "a" {
		t.Error("Events result changed after the fact")
	}
}

func TestAggregateInterface(t *testing.T) {
	var a Aggregate = &payRun{Root: Root{ID: "x", Version: 3}}
	r := a.AggregateRoot()
	r.Version++
	if a.(*payRun).Version != 4 {
		t.Error("AggregateRoot should return the embedded root")
	}
}

func TestRootTagsAndJSON(t *testing.T) {
	f, _ := reflect.TypeFor[Root]().FieldByName("ID")
	v, _ := reflect.TypeFor[Root]().FieldByName("Version")
	if f.Tag.Get("db") != "id,pk" || v.Tag.Get("db") != "version,version" {
		t.Error("Root db tags changed; github.com/gokoda/orm depends on them")
	}
	p := payRun{Root: Root{ID: "run_1", Version: 2}, Status: "draft"}
	p.Record(paid{})
	b, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != `{"id":"run_1","version":2,"status":"draft"}` {
		t.Errorf("json = %s", b)
	}
}

type namedRun struct{ Root }

func (*namedRun) AggregateType() string { return "payroll.run" }

func TestEnvelopeFacts(t *testing.T) {
	p := &payRun{Root: Root{ID: "run_1", Version: 4}}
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
