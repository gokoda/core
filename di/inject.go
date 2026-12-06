package di

import (
	"fmt"
	"reflect"
	"runtime/debug"
	"strings"
	"sync"
)

// Inject fills the dependency fields of the struct target points to:
//
//	type Controller struct {
//		PayRuns *services.PayRunService // a *struct: provided, or built automatically
//		Repo    payrun.Repository       // an interface: the provider that implements it
//		Replica *pg.DB  `inject:"replica"`  // a Named value
//		Mailer  Mailer  `inject:",optional"` // left nil if not provided
//		Clock   Clock   `inject:"-"`         // never injected
//	}
//
// Exported fields whose type is an interface or a pointer to a struct are
// dependencies without any tag; a tag names the value, makes it optional,
// opts a field of another type in, or (with "-") opts it out. Embedded
// pointers and interfaces are dependencies too, so an adapter can embed
// *porm.Repo[T]; embedded struct values are not. Fields that are already
// set are left alone. Values built by the container are injected automatically; call
// Inject for structs you create yourself.
func Inject(c *Container, target any) error {
	v := reflect.ValueOf(target)
	if v.Kind() != reflect.Pointer || v.IsNil() || v.Elem().Kind() != reflect.Struct {
		return fmt.Errorf("di.Inject: %T is not a pointer to a struct", target)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.injectFields(v)
}

// injectFields fills the dependency fields of v if it is a pointer to a
// struct. The caller holds c.mu.
func (c *Container) injectFields(v reflect.Value) error {
	if v.Kind() != reflect.Pointer || v.IsNil() || v.Elem().Kind() != reflect.Struct {
		return nil
	}
	s := v.Elem()
	t := s.Type()
	for i := range t.NumField() {
		f := t.Field(i)
		tag, tagged := f.Tag.Lookup("inject")
		if tag == "-" {
			continue
		}
		if !tagged && (!f.IsExported() || !dependency(f.Type)) {
			continue // embedded values (such as grpc's Unimplemented servers) fall here too
		}
		if !f.IsExported() {
			return fmt.Errorf("field %s.%s has an inject tag but is not exported", t, f.Name)
		}
		name, opts, _ := strings.Cut(tag, ",")
		optional := strings.TrimSpace(opts) == "optional"
		fv := s.Field(i)
		if !fv.IsZero() {
			continue // already set: constructors and callers win
		}
		k := key{f.Type, strings.TrimSpace(name)}
		if optional {
			if _, ok := c.providers[k]; !ok {
				if _, err := c.lookupExisting(k); err != nil {
					continue
				}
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

// dependency reports whether an untagged field of type t is injected:
// interfaces and pointers to structs are, plain values are not.
func dependency(t reflect.Type) bool {
	return t.Kind() == reflect.Interface || t.Kind() == reflect.Pointer && t.Elem().Kind() == reflect.Struct
}

// autoBindable reports whether *T may be built as new(T) when nothing
// provides it: only structs of the application's own module are, so a
// forgotten provider for a library type (a logger, a client, a repository)
// is reported at start-up instead of leaving a zero value that fails later.
func autoBindable(t reflect.Type) bool {
	if t.Kind() != reflect.Pointer || t.Elem().Kind() != reflect.Struct || t.Elem().Name() == "" {
		return false
	}
	pkg := strings.TrimSuffix(t.Elem().PkgPath(), "_test") // external test packages belong to their module
	if main := mainModule(); main != "" {
		return pkg == main || strings.HasPrefix(pkg, main+"/")
	}
	// Without module information, refuse the standard library and Gokoda.
	first, _, _ := strings.Cut(pkg, "/")
	return strings.Contains(first, ".") && !strings.HasPrefix(pkg, "github.com/gokoda/")
}

// mainModule returns the main module path, or "" when unknown; a variable
// so tests can pretend to be another application.
var mainModule = sync.OnceValue(func() string {
	info, ok := debug.ReadBuildInfo()
	if !ok || info.Main.Path == "" || info.Main.Path == "command-line-arguments" {
		return ""
	}
	return info.Main.Path
})
