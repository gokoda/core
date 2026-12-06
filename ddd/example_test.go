package ddd_test

import (
	"fmt"

	"github.com/gokoda/core/ddd"
	"github.com/gokoda/core/errs"
)

type PayRun struct {
	ddd.Root
	status string
}

func NewPayRun(id string) *PayRun {
	return &PayRun{Root: ddd.NewRoot(id), status: "draft"}
}

func (p *PayRun) Status() string { return p.status }

type PayRunApproved struct {
	By string `json:"by"`
}

func (PayRunApproved) EventName() string { return "payrun.approved" }

func (p *PayRun) Approve(by string) error {
	if p.status != "draft" {
		return errs.Precondition("only draft pay runs can be approved")
	}
	p.status = "approved"
	p.Record(PayRunApproved{By: by})
	return nil
}

func Example() {
	p := NewPayRun("run_01JF8Z3K6V0M2T7QW9XB4N5C8D")
	_ = p.Approve("ada")
	fmt.Println(p.ID(), p.Status(), p.IsNew())

	for _, e := range p.PullEvents() {
		fmt.Println(e.Name, e.AggregateID, e.Event.(PayRunApproved).By)
	}
	fmt.Println(p.Approve("ada"))
	// Output:
	// run_01JF8Z3K6V0M2T7QW9XB4N5C8D approved true
	// payrun.approved run_01JF8Z3K6V0M2T7QW9XB4N5C8D ada
	// only draft pay runs can be approved
}
