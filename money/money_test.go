package money_test

import (
	"errors"
	"testing"

	"gokoda.dev/core/money"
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
