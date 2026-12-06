package ddd

// Spec is a named business predicate over T that can be combined:
//
//	payable := ddd.Spec[PayRun](func(p PayRun) bool { return p.Status == "approved" })
//	large := ddd.Spec[PayRun](func(p PayRun) bool { return p.Net > 1_000_000_00 })
//	needsReview := payable.And(large)
//	if needsReview.IsSatisfiedBy(run) { … }
//
// Specs keep rules in the domain, out of handlers and queries, and make
// them testable on their own.
type Spec[T any] func(v T) bool

// IsSatisfiedBy reports whether v meets the spec. A nil spec is always met.
func (s Spec[T]) IsSatisfiedBy(v T) bool { return s == nil || s(v) }

// And is met when both specs are.
func (s Spec[T]) And(o Spec[T]) Spec[T] {
	return func(v T) bool { return s.IsSatisfiedBy(v) && o.IsSatisfiedBy(v) }
}

// Or is met when either spec is.
func (s Spec[T]) Or(o Spec[T]) Spec[T] {
	return func(v T) bool { return s.IsSatisfiedBy(v) || o.IsSatisfiedBy(v) }
}

// Not is met when s is not.
func (s Spec[T]) Not() Spec[T] { return func(v T) bool { return !s.IsSatisfiedBy(v) } }

// All is met when every spec is (and when there are none).
func All[T any](specs ...Spec[T]) Spec[T] {
	return func(v T) bool {
		for _, s := range specs {
			if !s.IsSatisfiedBy(v) {
				return false
			}
		}
		return true
	}
}

// Any is met when at least one spec is.
func Any[T any](specs ...Spec[T]) Spec[T] {
	return func(v T) bool {
		for _, s := range specs {
			if s.IsSatisfiedBy(v) {
				return true
			}
		}
		return false
	}
}

// Filter returns the values that meet the spec.
func Filter[T any](vs []T, s Spec[T]) []T {
	var out []T
	for _, v := range vs {
		if s.IsSatisfiedBy(v) {
			out = append(out, v)
		}
	}
	return out
}
