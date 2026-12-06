package di

import (
	"fmt"
	"reflect"
	"strings"
)

// Inject fills the `inject`-tagged fields of the struct target points to:
//
//	type Handler struct {
//		Payruns ddd.Repository[PayRun] `inject:""`
//		Replica *pg.DB                 `inject:"replica"`          // a Named value
//		Mailer  Mailer                 `inject:",optional"`        // left nil if not provided
//	}
//
// Values built by the container (from Provide and ProvideStruct) are
// injected automatically; call Inject for structs you create yourself.
func Inject(c *Container, target any) error {
	v := reflect.ValueOf(target)
	if v.Kind() != reflect.Pointer || v.IsNil() || v.Elem().Kind() != reflect.Struct {
		return fmt.Errorf("di.Inject: %T is not a pointer to a struct", target)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.injectFields(v)
}

// injectFields fills the tagged fields of v if it is a pointer to a struct.
// The caller holds c.mu.
func (c *Container) injectFields(v reflect.Value) error {
	if v.Kind() != reflect.Pointer || v.IsNil() || v.Elem().Kind() != reflect.Struct {
		return nil
	}
	s := v.Elem()
	t := s.Type()
	for i := range t.NumField() {
		f := t.Field(i)
		tag, ok := f.Tag.Lookup("inject")
		if !ok {
			continue
		}
		name, opts, _ := strings.Cut(tag, ",")
		optional := strings.TrimSpace(opts) == "optional"
		if !f.IsExported() {
			return fmt.Errorf("field %s.%s has an inject tag but is not exported", t, f.Name)
		}
		fv := s.Field(i)
		if !fv.IsZero() {
			continue // already set: constructors and callers win
		}
		k := key{f.Type, strings.TrimSpace(name)}
		if optional {
			if _, err := c.lookup(k); err != nil {
				continue
			}
		}
		dep, err := c.resolve(k)
		if err != nil {
			return fmt.Errorf("field %s.%s: %w", t, f.Name, err)
		}
		fv.Set(dep)
	}
	return nil
}
