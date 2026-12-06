package ddd

import (
	"fmt"
	"strings"

	"github.com/gokoda/core/errs"
)

// Violations collects failed input checks so a caller learns about every
// problem at once:
//
//	var v ddd.Violations
//	v.Check(req.Amount > 0, "amount", "must be positive")
//	v.Check(req.Employee != "", "employee", "is required")
//	if err := v.Err(); err != nil {
//		return err // errs.KindInvalid, code "validation_failed", details per field
//	}
type Violations struct {
	fields []string
	msgs   []string
}

// Check records a violation of field when ok is false. The message may use
// fmt verbs with args.
func (v *Violations) Check(ok bool, field, format string, args ...any) *Violations {
	if !ok {
		v.Add(field, format, args...)
	}
	return v
}

// Add records a violation of field unconditionally.
func (v *Violations) Add(field, format string, args ...any) *Violations {
	msg := format
	if len(args) > 0 {
		msg = fmt.Sprintf(format, args...)
	}
	v.fields = append(v.fields, field)
	v.msgs = append(v.msgs, msg)
	return v
}

// Merge adds another set of violations, prefixing their fields
// ("address" + "city" → "address.city"), for nested values.
func (v *Violations) Merge(prefix string, other Violations) *Violations {
	for i, f := range other.fields {
		if prefix != "" {
			f = prefix + "." + f
		}
		v.fields = append(v.fields, f)
		v.msgs = append(v.msgs, other.msgs[i])
	}
	return v
}

// Len returns the number of violations.
func (v *Violations) Len() int { return len(v.fields) }

// Err returns nil when nothing was violated, otherwise an errs.KindInvalid
// error with code "validation_failed", a message listing every violation,
// and one detail per field (the first message for that field).
func (v *Violations) Err() error {
	if len(v.fields) == 0 {
		return nil
	}
	parts := make([]string, len(v.fields))
	e := errs.Invalid("").WithCode("validation_failed")
	for i, f := range v.fields {
		parts[i] = f + " " + v.msgs[i]
		if _, seen := e.Details[f]; !seen {
			e = e.WithDetail(f, v.msgs[i])
		}
	}
	e.Message = strings.Join(parts, "; ")
	return e
}

// Rule checks a business rule that depends on the aggregate's state rather
// than on the input: it returns nil when ok, otherwise an
// errs.KindPrecondition error with the given code and message (HTTP 422,
// gRPC FailedPrecondition).
//
//	if err := ddd.Rule(p.Status == "draft", "payrun_not_draft", "pay run %s is %s", p.ID, p.Status); err != nil {
//		return err
//	}
func Rule(ok bool, code, format string, args ...any) error {
	if ok {
		return nil
	}
	return errs.Precondition(format, args...).WithCode(code)
}
