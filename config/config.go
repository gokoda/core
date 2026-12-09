// Package config loads typed settings from environment variables into a
// struct, using `env`, `default`, `required` and `secret` tags.
//
//	type Config struct {
//		Port     int           `env:"PORT" default:"8080"`
//		Timeout  time.Duration `env:"TIMEOUT" default:"5s"`
//		APIKey   string        `env:"API_KEY" required:"true" secret:"true"`
//		Log      log.Config    // untagged struct: fields keep the same prefix
//		Postgres pg.Config     `env:"PG"` // tagged struct: adds PG_ to its fields
//	}
//
//	var cfg Config
//	err := config.Load("PAYRUN", &cfg) // PAYRUN_PORT, PAYRUN_LOG_LEVEL, PAYRUN_PG_DSN, …
//
// Supported field types: string, bool, integers, floats, time.Duration,
// anything implementing encoding.TextUnmarshaler, slices of those
// (comma-separated), and pointers to those. A pointer stays nil when the
// variable is unset and has no default, so a *bool can tell "false" from
// "not configured". An empty variable counts as unset. `env:"-"` skips a
// field.
package config

import (
	"encoding"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"
	"time"
)

// Load fills dst, a pointer to a struct, from the environment. A non-empty
// prefix is joined to each variable name with an underscore. Every missing
// or malformed variable is reported in one joined error.
func Load(prefix string, dst any) error {
	return load(prefix, dst, os.LookupEnv)
}

// MustLoad is like Load but panics on error. Use it at the top of main.
func MustLoad(prefix string, dst any) {
	if err := Load(prefix, dst); err != nil {
		panic(err)
	}
}

// Describe returns the variables dst reads and their current values, with
// fields tagged `secret:"true"` masked. Log it at start-up to see the
// effective configuration without leaking credentials.
func Describe(prefix string, src any) map[string]string {
	out := map[string]string{}
	v := reflect.ValueOf(src)
	if v.Kind() == reflect.Pointer {
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return out
	}
	fields(prefix, v, func(name string, f reflect.StructField, fv reflect.Value) {
		val := format(fv)
		if f.Tag.Get("secret") == "true" && val != "" {
			val = "****"
		}
		out[name] = val
	})
	return out
}

func load(prefix string, dst any, lookup func(string) (string, bool)) error {
	v := reflect.ValueOf(dst)
	if v.Kind() != reflect.Pointer || v.IsNil() || v.Elem().Kind() != reflect.Struct {
		return errors.New("config: dst must be a non-nil pointer to a struct")
	}
	var problems []error
	fields(prefix, v.Elem(), func(name string, f reflect.StructField, fv reflect.Value) {
		raw, ok := lookup(name)
		if !ok || raw == "" {
			raw, ok = f.Tag.Lookup("default")
		}
		if !ok {
			if f.Tag.Get("required") == "true" {
				problems = append(problems, fmt.Errorf("config: %s is required", name))
			}
			return
		}
		if err := set(fv, raw); err != nil {
			problems = append(problems, fmt.Errorf("config: %s: %w", name, err))
		}
	})
	return errors.Join(problems...)
}

var (
	durationType      = reflect.TypeFor[time.Duration]()
	textUnmarshalType = reflect.TypeFor[encoding.TextUnmarshaler]()
)

// fields calls visit for every leaf field with an env tag, walking nested
// structs. A nested struct with an env tag adds that tag to the prefix.
func fields(prefix string, v reflect.Value, visit func(name string, f reflect.StructField, fv reflect.Value)) {
	t := v.Type()
	for i := range t.NumField() {
		f, fv := t.Field(i), v.Field(i)
		if !f.IsExported() {
			continue
		}
		tag, tagged := f.Tag.Lookup("env")
		if tag == "-" {
			continue
		}
		if isNested(f.Type) {
			fields(join(prefix, tag), fv, visit)
			continue
		}
		if tagged {
			visit(join(prefix, tag), f, fv)
		}
	}
}

func isNested(t reflect.Type) bool {
	return t.Kind() == reflect.Struct && !isLeaf(t)
}

// isLeaf reports whether values of t are parsed from a single string.
func isLeaf(t reflect.Type) bool {
	return t == durationType || reflect.PointerTo(t).Implements(textUnmarshalType)
}

func join(prefix, name string) string {
	switch {
	case prefix == "":
		return name
	case name == "":
		return prefix
	default:
		return prefix + "_" + name
	}
}

func set(fv reflect.Value, raw string) error {
	if fv.Kind() == reflect.Pointer {
		p := reflect.New(fv.Type().Elem())
		if err := set(p.Elem(), raw); err != nil {
			return err
		}
		fv.Set(p)
		return nil
	}
	if fv.Kind() == reflect.Slice && !fv.Addr().Type().Implements(textUnmarshalType) {
		var parts []string
		for p := range strings.SplitSeq(raw, ",") {
			if p = strings.TrimSpace(p); p != "" {
				parts = append(parts, p)
			}
		}
		s := reflect.MakeSlice(fv.Type(), len(parts), len(parts))
		for i, p := range parts {
			if err := setOne(s.Index(i), p); err != nil {
				return fmt.Errorf("item %d: %w", i, err)
			}
		}
		fv.Set(s)
		return nil
	}
	return setOne(fv, raw)
}

func setOne(fv reflect.Value, raw string) error {
	if u, ok := fv.Addr().Interface().(encoding.TextUnmarshaler); ok {
		return u.UnmarshalText([]byte(raw))
	}
	if fv.Type() == durationType {
		d, err := time.ParseDuration(raw)
		if err != nil {
			return err
		}
		fv.SetInt(int64(d))
		return nil
	}
	switch fv.Kind() {
	case reflect.String:
		fv.SetString(raw)
	case reflect.Bool:
		b, err := strconv.ParseBool(raw)
		if err != nil {
			return err
		}
		fv.SetBool(b)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n, err := strconv.ParseInt(raw, 10, fv.Type().Bits())
		if err != nil {
			return err
		}
		fv.SetInt(n)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		n, err := strconv.ParseUint(raw, 10, fv.Type().Bits())
		if err != nil {
			return err
		}
		fv.SetUint(n)
	case reflect.Float32, reflect.Float64:
		n, err := strconv.ParseFloat(raw, fv.Type().Bits())
		if err != nil {
			return err
		}
		fv.SetFloat(n)
	default:
		return fmt.Errorf("unsupported type %s", fv.Type())
	}
	return nil
}

func format(fv reflect.Value) string {
	if fv.Kind() == reflect.Pointer {
		if fv.IsNil() {
			return ""
		}
		return format(fv.Elem())
	}
	if m, ok := fv.Interface().(encoding.TextMarshaler); ok {
		b, err := m.MarshalText()
		if err == nil {
			return string(b)
		}
	}
	if fv.Kind() == reflect.Slice {
		parts := make([]string, fv.Len())
		for i := range parts {
			parts[i] = format(fv.Index(i))
		}
		return strings.Join(parts, ",")
	}
	return fmt.Sprint(fv.Interface())
}
