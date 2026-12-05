// Package money holds exact monetary amounts in minor units (for example
// cents), so sums and percentages never drift through floating point.
package money

import (
	"errors"
	"fmt"
	"strings"
)

// ErrCurrencyMismatch is returned when two amounts in different currencies
// are combined.
var ErrCurrencyMismatch = errors.New("money: currency mismatch")

// Amount is a value in minor units of a currency. The zero value is not
// usable; build one with New or Zero.
type Amount struct {
	minor    int64
	currency string
}

// New returns an amount of minor units (cents) in the given ISO 4217 currency.
func New(minor int64, currency string) Amount {
	return Amount{minor: minor, currency: strings.ToUpper(currency)}
}

// Zero returns a zero amount in the given currency.
func Zero(currency string) Amount { return New(0, currency) }

// Minor returns the amount in minor units.
func (a Amount) Minor() int64 { return a.minor }

// Currency returns the ISO 4217 currency code.
func (a Amount) Currency() string { return a.currency }

// IsZero reports whether the amount is zero.
func (a Amount) IsZero() bool { return a.minor == 0 }

// IsNegative reports whether the amount is below zero.
func (a Amount) IsNegative() bool { return a.minor < 0 }

// Add returns a + b.
func (a Amount) Add(b Amount) (Amount, error) {
	if a.currency != b.currency {
		return Amount{}, ErrCurrencyMismatch
	}
	return Amount{minor: a.minor + b.minor, currency: a.currency}, nil
}

// Sub returns a - b.
func (a Amount) Sub(b Amount) (Amount, error) {
	if a.currency != b.currency {
		return Amount{}, ErrCurrencyMismatch
	}
	return Amount{minor: a.minor - b.minor, currency: a.currency}, nil
}

// Neg returns -a.
func (a Amount) Neg() Amount { return Amount{minor: -a.minor, currency: a.currency} }

// Cmp returns -1, 0 or +1 as a is less than, equal to or greater than b.
func (a Amount) Cmp(b Amount) (int, error) {
	if a.currency != b.currency {
		return 0, ErrCurrencyMismatch
	}
	switch {
	case a.minor < b.minor:
		return -1, nil
	case a.minor > b.minor:
		return 1, nil
	default:
		return 0, nil
	}
}

// BasisPoints is a rate in hundredths of a percent: 500 is 5%, 10000 is 100%.
type BasisPoints int64

// Percent returns whole percentage points as basis points: Percent(15) is 15%.
func Percent(p int64) BasisPoints { return BasisPoints(p * 100) }

// Apply returns the amount multiplied by the rate, rounded half away from
// zero to the nearest minor unit.
func (a Amount) Apply(rate BasisPoints) Amount {
	return Amount{minor: divRound(a.minor*int64(rate), 10000), currency: a.currency}
}

// divRound divides n by d (d > 0), rounding half away from zero.
func divRound(n, d int64) int64 {
	if n >= 0 {
		return (n + d/2) / d
	}
	return -((-n + d/2) / d)
}

// String formats the amount as "SLE 1,234.56".
func (a Amount) String() string {
	sign := ""
	m := a.minor
	if m < 0 {
		sign = "-"
		m = -m
	}
	whole, frac := m/100, m%100
	return fmt.Sprintf("%s %s%s.%02d", a.currency, sign, groupThousands(whole), frac)
}

func groupThousands(n int64) string {
	s := fmt.Sprint(n)
	if len(s) <= 3 {
		return s
	}
	var b strings.Builder
	head := len(s) % 3
	if head > 0 {
		b.WriteString(s[:head])
	}
	for i := head; i < len(s); i += 3 {
		if b.Len() > 0 {
			b.WriteByte(',')
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}
