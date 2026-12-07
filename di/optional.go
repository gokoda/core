package di

import "reflect"

// Optional is a constructor parameter for a value the service may not
// provide. It is filled when T is provided and left empty otherwise, so a
// module can use another module's value without requiring it:
//
//	b.Provide(func(db *pg.DB, enc di.Optional[event.Encoder]) *Repo {
//		if e, ok := enc.Get(); ok { … }
//	})
type Optional[T any] struct {
	value T
	ok    bool
}

// Get returns the value and whether it was provided.
func (o Optional[T]) Get() (T, bool) { return o.value, o.ok }

// Some returns an Optional holding v, for calling such constructors
// directly, as tests do.
func Some[T any](v T) Optional[T] { return Optional[T]{value: v, ok: true} }

func (Optional[T]) optionalOf() reflect.Type { return reflect.TypeFor[T]() }

func (o *Optional[T]) fill(v reflect.Value) { o.value, o.ok = v.Interface().(T), true }

type optional interface{ optionalOf() reflect.Type }

type fillable interface{ fill(reflect.Value) }

var optionalType = reflect.TypeFor[optional]()

// resolveOptional builds the Optional parameter type t: filled when its
// value type has a provider, empty when it has none.
func (c *Container) resolveOptional(t reflect.Type) (reflect.Value, error) {
	out := reflect.New(t)
	inner := reflect.Zero(t).Interface().(optional).optionalOf()
	if _, err := c.lookupExisting(key{t: inner}); err != nil {
		return out.Elem(), nil
	}
	v, err := c.resolve(key{t: inner})
	if err != nil {
		return reflect.Value{}, err
	}
	out.Interface().(fillable).fill(v)
	return out.Elem(), nil
}
