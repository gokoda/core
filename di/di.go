// Package di is an optional dependency-injection container. Register
// constructors; the container calls each with dependencies resolved from
// its parameter types, once, and hands the components it built to app.App
// in dependency order. It also fills struct fields (see Inject), for code
// that prefers field injection to constructor parameters: exported
// interface and struct-pointer fields are dependencies, and structs of the
// application's own module are built automatically when nothing provides
// them.
//
//	c := di.New()
//	di.Supply(c, cfg.Postgres)                   // a ready value
//	di.Provide(c, pg.Open)                       // func(context.Context, pg.Config, ...pg.Option) (*pg.DB, error)
//	di.Provide(c, porm.NewRepo[PayRun])          // func(*pg.DB) *porm.Repo[PayRun]
//	di.Provide(c, payroll.NewService)            // func(ddd.Repository[PayRun]) *payroll.Service
//	di.ProvideStruct[api.Handler](c)             // *api.Handler with its `inject` fields filled
//
//	if err := c.AddTo(a); err != nil {           // build everything, a.Add components in order
//		return err
//	}
//
// Plain constructors keep working without the container: it only calls
// them. Rules:
//
//   - Values are singletons, built on first use (or by Build/AddTo).
//   - A parameter of an interface type resolves to the one provider whose
//     type implements it; register with As[I]() to choose when several do.
//   - context.Context parameters get the supplied context, or
//     context.Background(); variadic option parameters get nothing.
//   - Named(name) registers and resolves a second value of the same type;
//     fields ask for it with `inject:"name"`.
//   - Missing providers and cycles are errors that show the whole path.
//   - Constructors must not use the container themselves.
package di

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/gokoda/core/app"
)

type key struct {
	t    reflect.Type
	name string
}

func (k key) String() string {
	if k.name == "" {
		return k.t.String()
	}
	return fmt.Sprintf("%s (named %q)", k.t, k.name)
}

type provider struct {
	key    key
	fn     reflect.Value // the constructor; invalid for supplied values
	origin string        // the constructor's name, for messages
	value  reflect.Value
	built  bool
}

// Container holds providers and the values they built. It is safe for
// concurrent use; resolution is serialised.
type Container struct {
	mu        sync.Mutex
	providers map[key]*provider
	built     []reflect.Value // in creation order: dependencies first
	stack     []key           // being resolved, for cycle detection
}

// New returns an empty container.
func New() *Container { return &Container{providers: map[key]*provider{}} }

var (
	errorType   = reflect.TypeFor[error]()
	contextType = reflect.TypeFor[context.Context]()
)

// Option modifies a registration or a resolution.
type Option func(*options)

type options struct {
	name string
	as   []reflect.Type
}

// Named gives a registration a name, or asks for the value with that name.
func Named(name string) Option { return func(o *options) { o.name = name } }

// As also registers the value under interface I, so Resolve[I] picks it
// even when several providers implement I.
func As[I any]() Option {
	t := reflect.TypeFor[I]()
	if t.Kind() != reflect.Interface {
		panic(fmt.Sprintf("di.As[%s]: not an interface", t))
	}
	return func(o *options) { o.as = append(o.as, t) }
}

func collect(opts []Option) options {
	var o options
	for _, fn := range opts {
		fn(&o)
	}
	return o
}

// Provide registers a constructor: a function returning T or (T, error)
// whose parameters are other registered types. It panics if ctor isn't
// such a function or T is already registered: wiring is fixed at compile
// time, so these are programming errors.
func Provide(c *Container, ctor any, opts ...Option) {
	fn := reflect.ValueOf(ctor)
	ft := fn.Type()
	if ft.Kind() != reflect.Func {
		panic(fmt.Sprintf("di.Provide: %T is not a function", ctor))
	}
	if ft.NumOut() == 0 || ft.NumOut() > 2 || (ft.NumOut() == 2 && ft.Out(1) != errorType) {
		panic(fmt.Sprintf("di.Provide: %s must return T or (T, error)", ft))
	}
	o := collect(opts)
	p := &provider{key: key{ft.Out(0), o.name}, fn: fn, origin: funcName(fn)}
	c.register(p, o.as)
}

// Supply registers a ready value of type T.
func Supply[T any](c *Container, v T, opts ...Option) {
	o := collect(opts)
	t := reflect.TypeFor[T]()
	rv := reflect.ValueOf(&v).Elem()
	p := &provider{key: key{t, o.name}, origin: "di.Supply[" + t.String() + "]", value: rv, built: true}
	c.register(p, o.as)
	c.mu.Lock()
	c.built = append(c.built, rv)
	c.mu.Unlock()
}

// ProvideStruct registers *T built as new(T) with its `inject` fields
// filled, for types without a constructor.
func ProvideStruct[T any](c *Container, opts ...Option) {
	Provide(c, func() *T { return new(T) }, opts...)
	o := collect(opts)
	c.mu.Lock()
	c.providers[key{reflect.TypeFor[*T](), o.name}].origin = "di.ProvideStruct[" + reflect.TypeFor[T]().String() + "]"
	c.mu.Unlock()
}

func (c *Container) register(p *provider, as []reflect.Type) {
	c.mu.Lock()
	defer c.mu.Unlock()
	keys := []key{p.key}
	for _, it := range as {
		if !p.key.t.Implements(it) {
			panic(fmt.Sprintf("di: %s does not implement %s", p.key.t, it))
		}
		keys = append(keys, key{it, p.key.name})
	}
	for _, k := range keys {
		if prev, ok := c.providers[k]; ok {
			panic(fmt.Sprintf("di: %s is already provided by %s", k, prev.origin))
		}
	}
	for _, k := range keys {
		c.providers[k] = p
	}
}

// Resolve returns the value of type T, building it and its dependencies
// if needed. Pass Named to ask for a named value.
func Resolve[T any](c *Container, opts ...Option) (T, error) {
	var zero T
	o := collect(opts)
	c.mu.Lock()
	defer c.mu.Unlock()
	v, err := c.resolve(key{reflect.TypeFor[T](), o.name})
	if err != nil {
		return zero, err
	}
	return v.Interface().(T), nil
}

// MustResolve is Resolve that panics on error, for main.
func MustResolve[T any](c *Container, opts ...Option) T {
	v, err := Resolve[T](c, opts...)
	if err != nil {
		panic(err)
	}
	return v
}

// Invoke calls fn with its parameters resolved from the container. If fn's
// last result is an error, Invoke returns it.
func Invoke(c *Container, fn any) error {
	rv := reflect.ValueOf(fn)
	if rv.Kind() != reflect.Func {
		return fmt.Errorf("di.Invoke: %T is not a function", fn)
	}
	c.mu.Lock()
	args, err := c.args(rv.Type(), funcName(rv))
	c.mu.Unlock()
	if err != nil {
		return err
	}
	out := rv.Call(args)
	if n := len(out); n > 0 && rv.Type().Out(n-1) == errorType && !out[n-1].IsNil() {
		return out[n-1].Interface().(error)
	}
	return nil
}

// Build builds every registered value, reporting every failure.
func (c *Container) Build() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	var keys []key
	for k, p := range c.providers {
		if k == p.key { // skip As aliases
			keys = append(keys, k)
		}
	}
	slices.SortFunc(keys, func(a, b key) int { return strings.Compare(a.String(), b.String()) })
	var errs []error
	for _, k := range keys {
		if _, err := c.resolve(k); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// Components returns the built values that are app.Components, in the order
// they were built: dependencies before the things that use them, which is
// the order app.App should start them in.
func (c *Container) Components() []app.Component {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []app.Component
	seen := map[any]bool{}
	for _, v := range c.built {
		comp, ok := v.Interface().(app.Component)
		if !ok {
			continue
		}
		if v.Comparable() {
			if seen[v.Interface()] {
				continue
			}
			seen[v.Interface()] = true
		}
		out = append(out, comp)
	}
	return out
}

// AddTo builds everything and adds the components to a in dependency order.
func (c *Container) AddTo(a *app.App) error {
	if err := c.Build(); err != nil {
		return err
	}
	a.Add(c.Components()...)
	return nil
}

// resolve returns the value for k. The caller holds c.mu.
func (c *Container) resolve(k key) (reflect.Value, error) {
	p, err := c.lookup(k)
	if err != nil {
		return reflect.Value{}, err
	}
	if p.built {
		return p.value, nil
	}
	for _, s := range c.stack {
		if s == p.key {
			return reflect.Value{}, fmt.Errorf("di: dependency cycle: %s", c.path(p.key))
		}
	}
	c.stack = append(c.stack, p.key)
	defer func() { c.stack = c.stack[:len(c.stack)-1] }()

	args, err := c.args(p.fn.Type(), p.origin)
	if err != nil {
		return reflect.Value{}, err
	}
	out := p.fn.Call(args)
	if len(out) == 2 && !out[1].IsNil() {
		return reflect.Value{}, fmt.Errorf("di: %s: %w", p.origin, out[1].Interface().(error))
	}
	v := out[0]
	if err := c.injectFields(v); err != nil {
		return reflect.Value{}, fmt.Errorf("di: %s: %w", p.origin, err)
	}
	p.value, p.built = v, true
	c.built = append(c.built, v)
	return v, nil
}

// lookup finds the provider for k, falling back to the single provider
// implementing an interface type, and then to building a struct of the
// application's own module automatically (see autoBindable).
func (c *Container) lookup(k key) (*provider, error) {
	p, err := c.lookupExisting(k)
	if err == nil || k.name != "" || !autoBindable(k.t) {
		return p, err
	}
	elem := k.t.Elem()
	fn := reflect.MakeFunc(reflect.FuncOf(nil, []reflect.Type{k.t}, false), func([]reflect.Value) []reflect.Value {
		return []reflect.Value{reflect.New(elem)}
	})
	p = &provider{key: k, fn: fn, origin: "auto-bound " + k.t.String()}
	c.providers[k] = p
	return p, nil
}

// lookupExisting finds a registered provider for k, or the single provider
// implementing an interface type.
func (c *Container) lookupExisting(k key) (*provider, error) {
	if p, ok := c.providers[k]; ok {
		return p, nil
	}
	if k.t == contextType && k.name == "" {
		return &provider{key: k, value: reflect.ValueOf(context.Background()), built: true}, nil
	}
	if k.t.Kind() == reflect.Interface {
		var found []*provider
		for pk, p := range c.providers {
			if pk == p.key && pk.name == k.name && pk.t.Implements(k.t) {
				found = append(found, p)
			}
		}
		switch len(found) {
		case 1:
			return found[0], nil
		case 0:
		default:
			names := make([]string, len(found))
			for i, p := range found {
				names[i] = p.key.t.String()
			}
			slices.Sort(names)
			return nil, fmt.Errorf("di: %s is ambiguous: implemented by %s; register one with di.As (needed by %s)",
				k, strings.Join(names, ", "), c.path(k))
		}
	}
	return nil, fmt.Errorf("di: no provider for %s (needed by %s)", k, c.path(k))
}

// args resolves the parameters of a function type, skipping a variadic tail.
func (c *Container) args(ft reflect.Type, origin string) ([]reflect.Value, error) {
	n := ft.NumIn()
	if ft.IsVariadic() {
		n--
	}
	args := make([]reflect.Value, n)
	for i := range n {
		if ft.In(i).Implements(optionalType) {
			v, err := c.resolveOptional(ft.In(i))
			if err != nil {
				return nil, err
			}
			args[i] = v
			continue
		}
		v, err := c.resolve(key{t: ft.In(i)})
		if err != nil {
			return nil, err
		}
		args[i] = v
	}
	return args, nil
}

// path describes the resolution stack ending at k, for error messages.
func (c *Container) path(k key) string {
	parts := make([]string, 0, len(c.stack)+1)
	for _, s := range c.stack {
		parts = append(parts, s.String())
	}
	if len(parts) == 0 {
		return "the caller"
	}
	return strings.Join(append(parts, k.String()), " → ")
}

func funcName(fn reflect.Value) string {
	f := runtime.FuncForPC(fn.Pointer())
	if f == nil {
		return fn.Type().String()
	}
	name := f.Name()
	if i := strings.LastIndex(name, "/"); i >= 0 {
		name = name[i+1:]
	}
	return name
}
