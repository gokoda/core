package ddd

import (
	"github.com/gokoda/core/errs"
	"github.com/gokoda/ids"
)

// ID is a typed identifier: ID[PayRun] and ID[Employee] are different types,
// so the compiler catches an employee ID passed where a pay run ID is
// expected. Its underlying type is string, so it stores and encodes as one.
//
//	type PayRunID = ddd.ID[PayRun]
//	id := ddd.NewID[PayRun]("run") // "run_01JF…"
type ID[T any] string

// NewID returns a new sortable ID with the given prefix (see
// github.com/gokoda/ids).
func NewID[T any](prefix string) ID[T] { return ID[T](ids.New(prefix)) }

// ParseID checks that s is an ID with the given prefix and returns it typed.
// A malformed ID is an errs.KindInvalid error with code "invalid_id".
func ParseID[T any](s, prefix string) (ID[T], error) {
	if err := ids.Check(s, prefix); err != nil {
		return "", errs.Wrap(err, errs.KindInvalid, "invalid %s id %q", prefix, s)
	}
	return ID[T](s), nil
}

// String returns the ID as a plain string.
func (id ID[T]) String() string { return string(id) }

// IsZero reports whether the ID is empty.
func (id ID[T]) IsZero() bool { return id == "" }

// Entity gives a type identity: two entities are the same when their IDs
// are, whatever their other fields. Embed it in entities that are not
// aggregate roots (aggregates embed Root).
//
//	type Payslip struct {
//		ddd.Entity[ddd.ID[Payslip]]
//		net int64
//	}
//
//	s := Payslip{Entity: ddd.NewEntity(ddd.NewID[Payslip]("slip")), net: 850_00}
type Entity[K comparable] struct {
	id K `db:"id,pk"`
}

// NewEntity returns an Entity with the given ID.
func NewEntity[K comparable](id K) Entity[K] { return Entity[K]{id: id} }

// ID returns the entity's identity.
func (e Entity[K]) ID() K { return e.id }

// SameAs reports whether two entities have the same, non-zero identity.
func (e Entity[K]) SameAs(other interface{ ID() K }) bool {
	var zero K
	return e.id != zero && e.id == other.ID()
}

// Validator is implemented by value objects that check their own rules.
type Validator interface {
	Validate() error
}

// NewValue validates v and returns it, so value objects are only ever
// created valid:
//
//	type Email string
//	func (e Email) Validate() error { … }
//	email, err := ddd.NewValue(Email(input))
//
// Value objects are plain comparable Go values: compare them with ==.
func NewValue[V Validator](v V) (V, error) {
	if err := v.Validate(); err != nil {
		var zero V
		return zero, err
	}
	return v, nil
}
