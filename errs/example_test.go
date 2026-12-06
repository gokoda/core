package errs_test

import (
	"fmt"

	"github.com/gokoda/core/errs"
)

func Example() {
	err := errs.Precondition("balance is %d, need %d", 200, 500).WithCode("insufficient_funds")

	fmt.Println(errs.KindOf(err), errs.HTTPStatus(err), errs.Code(err))
	fmt.Println(errs.Message(err))
	// Output:
	// precondition 422 insufficient_funds
	// balance is 200, need 500
}

func ExampleWrap() {
	cause := fmt.Errorf("dial tcp 10.0.0.5:5432: connection refused")
	err := errs.Wrap(cause, errs.KindUnavailable, "payroll is temporarily unavailable")

	fmt.Println(errs.Message(err)) // shown to callers
	fmt.Println(err)               // logged
	// Output:
	// payroll is temporarily unavailable
	// payroll is temporarily unavailable: dial tcp 10.0.0.5:5432: connection refused
}
