package money_test

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/gokoda/core/errs"
	"github.com/gokoda/core/money"
)

func TestApplyRoundsHalfAwayFromZero(t *testing.T) {
	tests := []struct {
		minor int64
		rate  money.BasisPoints
		want  int64
	}{
		{250000, money.Percent(5), 12500},  // 5% of 2,500.00 = 125.00
		{57500, money.Percent(25), 14375},  // 25% of 575.00 = 143.75
		{1, money.Percent(50), 1},          // 0.005 rounds up to 0.01
		{-1, money.Percent(50), -1},        // and away from zero when negative
		{333, money.BasisPoints(1500), 50}, // 15% of 3.33 = 0.4995 -> 0.50
	}
	for _, tt := range tests {
		got := money.New(tt.minor, "SLE").Apply(tt.rate).Minor()
		if got != tt.want {
			t.Errorf("Apply(%d, %d) = %d, want %d", tt.minor, tt.rate, got, tt.want)
		}
	}
}

func TestAddRejectsMixedCurrencies(t *testing.T) {
	_, err := money.New(100, "SLE").Add(money.New(100, "USD"))
	if !errors.Is(err, money.ErrCurrencyMismatch) {
		t.Fatalf("got %v, want ErrCurrencyMismatch", err)
	}
}

func TestString(t *testing.T) {
	tests := map[int64]string{
		0:         "SLE 0.00",
		5:         "SLE 0.05",
		123456:    "SLE 1,234.56",
		-24212500: "SLE -242,125.00",
	}
	for minor, want := range tests {
		if got := money.New(minor, "sle").String(); got != want {
			t.Errorf("String(%d) = %q, want %q", minor, got, want)
		}
	}
}

func TestMismatchIsInvalid(t *testing.T) {
	_, err := money.New(1, "SLE").Sub(money.New(1, "USD"))
	if !errs.Is(err, errs.KindInvalid) || errs.Code(err) != "currency_mismatch" {
		t.Errorf("err = %v, kind %v", err, errs.KindOf(err))
	}
	if _, err := money.New(1, "SLE").Cmp(money.New(1, "USD")); !errors.Is(err, money.ErrCurrencyMismatch) {
		t.Error("Cmp should reject mixed currencies")
	}
}

func TestStringUsesCurrencyExponent(t *testing.T) {
	tests := map[money.Amount]string{
		money.New(123456, "JPY"):   "JPY 123,456",
		money.New(-1234567, "kwd"): "KWD -1,234.567",
		money.New(5, "KWD"):        "KWD 0.005",
		money.New(5, " usd "):      "USD 0.05",
	}
	for a, want := range tests {
		if got := a.String(); got != want {
			t.Errorf("String = %q, want %q", got, want)
		}
	}
}

func TestParse(t *testing.T) {
	tests := []struct {
		in, cur string
		want    int64
	}{
		{"1,234.56", "SLE", 123456},
		{"12.5", "SLE", 1250},
		{"-0.05", "SLE", -5},
		{"+7", "SLE", 700},
		{".5", "SLE", 50},
		{"1500", "JPY", 1500},
		{"1.005", "KWD", 1005},
	}
	for _, tt := range tests {
		a, err := money.Parse(tt.in, tt.cur)
		if err != nil || a.Minor() != tt.want || a.Currency() != tt.cur {
			t.Errorf("Parse(%q, %s) = %v, %v; want %d", tt.in, tt.cur, a, err, tt.want)
		}
	}
	for _, bad := range []string{"", "-", "1.", "1.234", "abc", "1.2.3", "--1", "1-2", "99999999999999999999"} {
		if _, err := money.Parse(bad, "SLE"); !errs.Is(err, errs.KindInvalid) {
			t.Errorf("Parse(%q) err = %v, want invalid", bad, err)
		}
	}
	if _, err := money.Parse("1.5", "JPY"); err == nil {
		t.Error("JPY has no decimals")
	}
}

func TestMulAndNeg(t *testing.T) {
	if got := money.New(1250, "SLE").Mul(3); got != money.New(3750, "SLE") {
		t.Errorf("Mul = %v", got)
	}
	if got := money.New(5, "SLE").Neg(); !got.IsNegative() || got.Minor() != -5 {
		t.Errorf("Neg = %v", got)
	}
}

func sum(t *testing.T, parts []money.Amount) int64 {
	t.Helper()
	var s int64
	for _, p := range parts {
		s += p.Minor()
	}
	return s
}

func TestSplit(t *testing.T) {
	parts, err := money.New(1000, "SLE").Split(3)
	if err != nil {
		t.Fatal(err)
	}
	if parts[0].Minor() != 334 || parts[1].Minor() != 333 || parts[2].Minor() != 333 || sum(t, parts) != 1000 {
		t.Errorf("Split = %v", parts)
	}
	neg, _ := money.New(-1000, "SLE").Split(3)
	if neg[0].Minor() != -334 || sum(t, neg) != -1000 {
		t.Errorf("negative Split = %v", neg)
	}
	if _, err := money.New(1, "SLE").Split(0); !errs.Is(err, errs.KindInvalid) {
		t.Error("Split(0) should be invalid")
	}
}

func TestAllocate(t *testing.T) {
	parts, err := money.New(10001, "SLE").Allocate(70, 30, 0)
	if err != nil {
		t.Fatal(err)
	}
	if parts[0].Minor() != 7001 || parts[1].Minor() != 3000 || parts[2].Minor() != 0 {
		t.Errorf("Allocate = %v", parts)
	}
	for total := int64(-50); total <= 50; total++ {
		parts, _ := money.New(total, "SLE").Allocate(1, 2, 3, 0, 7)
		if sum(t, parts) != total || parts[3].Minor() != 0 {
			t.Fatalf("Allocate(%d) = %v", total, parts)
		}
	}
	for _, ratios := range [][]int64{{}, {0, 0}, {1, -1}} {
		if _, err := money.New(1, "SLE").Allocate(ratios...); !errs.Is(err, errs.KindInvalid) {
			t.Errorf("Allocate(%v) err = %v", ratios, err)
		}
	}
}

func TestJSON(t *testing.T) {
	type payslip struct {
		Net money.Amount `json:"net"`
	}
	b, err := json.Marshal(payslip{Net: money.New(123456, "SLE")})
	if err != nil || string(b) != `{"net":{"value":123456,"currency":"SLE"}}` {
		t.Fatalf("Marshal = %s, %v", b, err)
	}
	var p payslip
	if err := json.Unmarshal(b, &p); err != nil || p.Net != money.New(123456, "SLE") {
		t.Fatalf("Unmarshal = %v, %v", p.Net, err)
	}
	for _, bad := range []string{`{"net":{"value":1}}`, `{"net":{"value":"x","currency":"SLE"}}`} {
		if err := json.Unmarshal([]byte(bad), &p); !errs.Is(err, errs.KindInvalid) {
			t.Errorf("Unmarshal(%s) err = %v", bad, err)
		}
	}
}

func TestExponent(t *testing.T) {
	if money.Exponent("jpy") != 0 || money.Exponent("KWD") != 3 || money.Exponent("SLE") != 2 {
		t.Error("Exponent mismatch")
	}
}
