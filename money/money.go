// Package money holds exact monetary amounts in minor units (cents), so sums,
// percentages and splits never drift through floating point.
//
//	salary := money.New(250_000_00, "SLE")          // SLE 250,000.00
//	tax := salary.Apply(money.Percent(15))          // rounded half away from zero
//	parts, _ := salary.Allocate(1, 1, 1)            // three shares, no cent lost
//
// The number of decimal places comes from the currency (2 for most, 0 for
// JPY, 3 for KWD). Errors are errs.KindInvalid, so they become 400s at the
// edge.
package money

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/gokoda/core/errs"
)

// ErrCurrencyMismatch is returned when two amounts in different currencies
// are combined. It is an errs.KindInvalid error.
var ErrCurrencyMismatch = errs.Invalid("currency mismatch").WithCode("currency_mismatch")

// Amount is a value in minor units of a currency. The zero value has no
// currency; build amounts with New, Zero or Parse.
type Amount struct {
	minor    int64
	currency string
}

// New returns an amount of minor units in the given ISO 4217 currency.
func New(minor int64, currency string) Amount {
	return Amount{minor: minor, currency: strings.ToUpper(strings.TrimSpace(currency))}
}

// Zero returns a zero amount in the given currency.
func Zero(currency string) Amount { return New(0, currency) }

// Parse reads a decimal string such as "1,234.56" or "-12.5" in the given
// currency. Thousands separators are allowed; more decimal places than the
// currency has are an error, never silently rounded.
func Parse(s, currency string) (Amount, error) {
	a := New(0, currency)
	exp := Exponent(a.currency)
	in := strings.ReplaceAll(strings.TrimSpace(s), ",", "")
	neg := strings.HasPrefix(in, "-")
	in = strings.TrimPrefix(strings.TrimPrefix(in, "-"), "+")
	whole, frac, hasDot := strings.Cut(in, ".")
	if whole == "" && frac == "" || hasDot && frac == "" || strings.ContainsAny(whole+frac, "+-") {
		return Amount{}, errs.Invalid("invalid amount %q", s)
	}
	if len(frac) > exp {
		return Amount{}, errs.Invalid("amount %q has more than %d decimal places for %s", s, exp, a.currency)
	}
	digits := whole + frac + strings.Repeat("0", exp-len(frac))
	n, err := strconv.ParseInt(digits, 10, 64)
	if err != nil {
		return Amount{}, errs.Invalid("invalid amount %q", s)
	}
	if neg {
		n = -n
	}
	a.minor = n
	return a, nil
}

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

// Mul returns a multiplied by a whole number, such as a quantity.
func (a Amount) Mul(n int64) Amount { return Amount{minor: a.minor * n, currency: a.currency} }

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

// Split divides a into n parts that differ by at most one minor unit and
// add up to a exactly; earlier parts get the extra units. n must be positive.
func (a Amount) Split(n int) ([]Amount, error) {
	if n <= 0 {
		return nil, errs.Invalid("cannot split into %d parts", n)
	}
	ratios := make([]int64, n)
	for i := range ratios {
		ratios[i] = 1
	}
	return a.Allocate(ratios...)
}

// Allocate divides a in proportion to ratios, such as 70/30, so the parts
// add up to a exactly: each part is rounded towards zero, and the minor
// units left over go one each to the earliest parts. Ratios must not be
// negative and must not all be zero.
func (a Amount) Allocate(ratios ...int64) ([]Amount, error) {
	var total int64
	for _, r := range ratios {
		if r < 0 {
			return nil, errs.Invalid("allocation ratios must not be negative")
		}
		total += r
	}
	if total == 0 {
		return nil, errs.Invalid("allocation ratios must not all be zero")
	}
	sign, abs := int64(1), a.minor
	if abs < 0 {
		sign, abs = -1, -abs
	}
	parts := make([]Amount, len(ratios))
	left := abs
	for i, r := range ratios {
		share := abs * r / total
		parts[i] = Amount{minor: share, currency: a.currency}
		left -= share
	}
	for i := 0; left > 0; i = (i + 1) % len(parts) {
		if ratios[i] > 0 {
			parts[i].minor++
			left--
		}
	}
	for i := range parts {
		parts[i].minor *= sign
	}
	return parts, nil
}

// divRound divides n by d (d > 0), rounding half away from zero.
func divRound(n, d int64) int64 {
	if n >= 0 {
		return (n + d/2) / d
	}
	return -((-n + d/2) / d)
}

// String formats the amount as "SLE 1,234.56", with as many decimal places
// as the currency has.
func (a Amount) String() string {
	sign, m := "", a.minor
	if m < 0 {
		sign, m = "-", -m
	}
	exp := Exponent(a.currency)
	if exp == 0 {
		return fmt.Sprintf("%s %s%s", a.currency, sign, groupThousands(m))
	}
	unit := pow10(exp)
	return fmt.Sprintf("%s %s%s.%0*d", a.currency, sign, groupThousands(m/unit), exp, m%unit)
}

type amountJSON struct {
	Value    int64  `json:"value"`
	Currency string `json:"currency"`
}

// MarshalJSON encodes the amount as {"value": <minor units>, "currency": "SLE"}.
func (a Amount) MarshalJSON() ([]byte, error) {
	return json.Marshal(amountJSON{Value: a.minor, Currency: a.currency})
}

// UnmarshalJSON decodes {"value": <minor units>, "currency": "SLE"}.
func (a *Amount) UnmarshalJSON(b []byte) error {
	var v amountJSON
	if err := json.Unmarshal(b, &v); err != nil {
		return errs.Wrap(err, errs.KindInvalid, "invalid amount")
	}
	if strings.TrimSpace(v.Currency) == "" {
		return errs.Invalid("amount has no currency")
	}
	*a = New(v.Value, v.Currency)
	return nil
}

// Exponent returns the number of decimal places of an ISO 4217 currency:
// 0 for currencies such as JPY and UGX, 3 for KWD and others, 2 otherwise.
func Exponent(currency string) int {
	switch strings.ToUpper(currency) {
	case "BIF", "CLP", "DJF", "GNF", "ISK", "JPY", "KMF", "KRW", "PYG",
		"RWF", "UGX", "UYI", "VND", "VUV", "XAF", "XOF", "XPF":
		return 0
	case "BHD", "IQD", "JOD", "KWD", "LYD", "OMR", "TND":
		return 3
	default:
		return 2
	}
}

func pow10(n int) int64 {
	p := int64(1)
	for range n {
		p *= 10
	}
	return p
}

func groupThousands(n int64) string {
	s := strconv.FormatInt(n, 10)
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
