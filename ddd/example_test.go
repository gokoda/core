package ddd_test

import (
	"fmt"

	"github.com/gokoda/core/ddd"
	"github.com/gokoda/core/errs"
)

type PayRun struct {
	ddd.Root
	Status string `db:"status"`
}

type PayRunApproved struct {
	By string `json:"by"`
}

func (PayRunApproved) EventName() string { return "payrun.approved" }

func (p *PayRun) Approve(by string) error {
	if p.Status != "draft" {
		return errs.Precondition("only draft pay runs can be approved")
	}
	p.Status = "approved"
	p.Record(PayRunApproved{By: by})
	return nil
}

func Example() {
	p := &PayRun{Root: ddd.Root{ID: "run_01JF8Z3K6V0M2T7QW9XB4N5C8D"}, Status: "draft"}
	_ = p.Approve("ada")

	for _, e := range p.PullEvents() {
		fmt.Println(e.Name, e.AggregateID, e.Event.(PayRunApproved).By)
	}
	fmt.Println(p.Approve("ada"))
	// Output:
	// payrun.approved run_01JF8Z3K6V0M2T7QW9XB4N5C8D ada
	// only draft pay runs can be approved
}
