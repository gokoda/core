// Package config loads typed settings from environment variables into a
// struct, using `env`, `default` and `required` tags.
//
//	type Config struct {
//		Port     int           `env:"PORT" default:"8080"`
//		DSN      string        `env:"DATABASE_URL" required:"true"`
//		Timeout  time.Duration `env:"TIMEOUT" default:"5s"`
//		Brokers  []string      `env:"PULSAR_URLS"`
//	}
//
//	var c Config
//	err := config.Load("PAYRUN", &c) // reads PAYRUN_PORT, PAYRUN_DATABASE_URL, ...
package config

import (
	"errors"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"
	"time"
)

// Load fills dst, a pointer to a struct, from the environment. A non-empty
// prefix is joined to each variable name with an underscore. Nested structs
// are walked. All missing or malformed variables are reported together.
func Load(prefix string, dst any) error {
	return load(prefix, dst, os.LookupEnv)
}

func load(prefix string, dst any, lookup func(string) (string, bool)) error {
	v := reflect.ValueOf(dst)
	if v.Kind() != reflect.Pointer || v.Elem().Kind() != reflect.Struct {
		return errors.New("config: dst must be a pointer to a struct")
	}
	var problems []error
	walk(prefix, v.Elem(), lookup, &problems)
	return errors.Join(problems...)
}

var durationType = reflect.TypeOf(time.Duration(0))

func walk(prefix string, v reflect.Value, lookup func(string) (string, bool), problems *[]error) {
	t := v.Type()
	for i := 0; i < t.NumField(); i++ {
		f, fv := t.Field(i), v.Field(i)
		if !f.IsExported() {
			continue
		}
		name, tagged := f.Tag.Lookup("env")
		if !tagged {
			if fv.Kind() == reflect.Struct && f.Type != durationType {
				walk(prefix, fv, lookup, problems)
			}
			continue
		}
		if prefix != "" {
			name = prefix + "_" + name
		}

		raw, ok := lookup(name)
		if !ok || raw == "" {
			raw, ok = f.Tag.Lookup("default")
		}
		if !ok {
			if f.Tag.Get("required") == "true" {
				*problems = append(*problems, fmt.Errorf("config: %s is required", name))
			}
			continue
		}
		if err := set(fv, raw); err != nil {
			*problems = append(*problems, fmt.Errorf("config: %s: %w", name, err))
		}
	}
}

func set(fv reflect.Value, raw string) error {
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
	case reflect.Slice:
		if fv.Type().Elem().Kind() != reflect.String {
			return fmt.Errorf("unsupported slice type %s", fv.Type())
		}
		parts := strings.Split(raw, ",")
		out := make([]string, 0, len(parts))
		for _, p := range parts {
			if p = strings.TrimSpace(p); p != "" {
				out = append(out, p)
			}
		}
		fv.Set(reflect.ValueOf(out))
	default:
		return fmt.Errorf("unsupported type %s", fv.Type())
	}
	return nil
}
