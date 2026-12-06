package money_test

import (
	"fmt"

	"github.com/gokoda/core/money"
)

func Example() {
	gross, _ := money.Parse("2,500.00", "SLE")
	tax := gross.Apply(money.Percent(15))
	net, _ := gross.Sub(tax)

	fmt.Println(gross, tax, net)
	// Output: SLE 2,500.00 SLE 375.00 SLE 2,125.00
}

func ExampleAmount_Allocate() {
	bonus := money.New(100_00, "SLE")
	parts, _ := bonus.Allocate(1, 1, 1) // no cent is lost

	fmt.Println(parts)
	// Output: [SLE 33.34 SLE 33.33 SLE 33.33]
}
