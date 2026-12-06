package ddd

import (
	"context"
	"strings"
	"testing"

	"github.com/gokoda/core/errs"
)

type employee struct{ Name string }

type payslip struct {
	Entity[ID[payslip]]
	Net int64
}

func TestTypedIDs(t *testing.T) {
	id := NewID[employee]("emp")
	if !strings.HasPrefix(id.String(), "emp_") || id.IsZero() || ID[employee]("").IsZero() == false {
		t.Errorf("NewID = %s", id)
	}
	if got, err := ParseID[employee](id.String(), "emp"); err != nil || got != id {
		t.Errorf("ParseID = %s, %v", got, err)
	}
	_, err := ParseID[employee]("run_01JF8Z3K6V0M2T7QW9XB4N5C8D", "emp")
	if !errs.Is(err, errs.KindInvalid) {
		t.Errorf("wrong prefix: %v", err)
	}
	// ID[payslip] and ID[employee] are distinct types; this would not compile:
	//	var _ ID[payslip] = id
}

func TestEntityIdentity(t *testing.T) {
	a := payslip{Entity: Entity[ID[payslip]]{ID: "ps_1"}, Net: 1}
	b := payslip{Entity: Entity[ID[payslip]]{ID: "ps_1"}, Net: 2}
	c := payslip{Entity: Entity[ID[payslip]]{ID: "ps_2"}}
	if !a.SameAs(b) || a.SameAs(c) || a.Identity() != "ps_1" {
		t.Error("entities compare by ID")
	}
	var zero payslip
	if zero.SameAs(payslip{}) {
		t.Error("zero identities are not the same entity")
	}
}

type email string

func (e email) Validate() error {
	if !strings.Contains(string(e), "@") {
		return errs.Invalid("%q is not an email address", string(e))
	}
	return nil
}

func TestNewValue(t *testing.T) {
	if v, err := NewValue(email("ada@example.com")); err != nil || v != "ada@example.com" {
		t.Errorf("valid = %q, %v", v, err)
	}
	if v, err := NewValue(email("nope")); !errs.Is(err, errs.KindInvalid) || v != "" {
		t.Errorf("invalid = %q, %v", v, err)
	}
}

func TestViolations(t *testing.T) {
	var v Violations
	if v.Err() != nil || v.Len() != 0 {
		t.Fatal("no violations, no error")
	}
	v.Check(true, "name", "is required")
	v.Check(false, "amount", "must be above %d", 0)
	v.Check(false, "amount", "must be whole")
	var addr Violations
	addr.Add("city", "is required")
	v.Merge("address", addr)

	err := v.Err()
	e, _ := errs.As(err)
	if !errs.Is(err, errs.KindInvalid) || errs.Code(err) != "validation_failed" || v.Len() != 3 {
		t.Fatalf("err = %v (%s)", err, errs.Code(err))
	}
	if e.Message != "amount must be above 0; amount must be whole; address.city is required" {
		t.Errorf("message = %q", e.Message)
	}
	if e.Details["amount"] != "must be above 0" || e.Details["address.city"] != "is required" || len(e.Details) != 2 {
		t.Errorf("details = %v", e.Details)
	}
}

func TestRule(t *testing.T) {
	if Rule(true, "x", "never") != nil {
		t.Error("ok rule returns nil")
	}
	err := Rule(false, "payrun_not_draft", "pay run %s is %s", "run_1", "paid")
	if !errs.Is(err, errs.KindPrecondition) || errs.Code(err) != "payrun_not_draft" || errs.Message(err) != "pay run run_1 is paid" {
		t.Errorf("rule = %v / %s", err, errs.Code(err))
	}
}

func TestSpecs(t *testing.T) {
	even := Spec[int](func(n int) bool { return n%2 == 0 })
	big := Spec[int](func(n int) bool { return n > 10 })
	if !even.And(big).IsSatisfiedBy(12) || even.And(big).IsSatisfiedBy(4) {
		t.Error("And")
	}
	if !even.Or(big).IsSatisfiedBy(11) || even.Or(big).IsSatisfiedBy(3) {
		t.Error("Or")
	}
	if even.Not().IsSatisfiedBy(2) || !even.Not().IsSatisfiedBy(3) {
		t.Error("Not")
	}
	if !All(even, big).IsSatisfiedBy(20) || All(even, big).IsSatisfiedBy(2) || !All[int]().IsSatisfiedBy(1) {
		t.Error("All")
	}
	if !Any(even, big).IsSatisfiedBy(13) || Any(even, big).IsSatisfiedBy(1) || Any[int]().IsSatisfiedBy(1) {
		t.Error("Any")
	}
	var none Spec[int]
	if !none.IsSatisfiedBy(1) {
		t.Error("nil spec is always met")
	}
	if got := Filter([]int{1, 2, 12, 14, 15}, even.And(big)); len(got) != 2 || got[0] != 12 {
		t.Errorf("Filter = %v", got)
	}
}

// Compile-time check that the port is implementable.
type fakeRepo struct{}

func (fakeRepo) Find(context.Context, any) (*payslip, error) { return nil, nil }
func (fakeRepo) Save(context.Context, *payslip) error        { return nil }
func (fakeRepo) Delete(context.Context, any) error           { return nil }

var _ Repository[payslip] = fakeRepo{}
