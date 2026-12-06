package ddd

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"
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
