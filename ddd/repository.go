package ddd

import "context"

// Repository is the port domain services use to load and store aggregates
// of type T. github.com/gokoda/porm's *Repo[T] and porm/memdb implement it,
// so a service depends on this interface and tests swap the backend.
//
// Find returns an errs.KindNotFound error for a missing aggregate. Save
// inserts a new aggregate (Version 0) or updates one with an optimistic
// version check (errs.KindConflict with code "version_conflict" when it
// changed since it was loaded), and stores the recorded events with it.
type Repository[T any] interface {
	Find(ctx context.Context, id any) (*T, error)
	Save(ctx context.Context, aggregate *T) error
	Delete(ctx context.Context, id any) error
}
