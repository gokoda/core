package retry_test

import (
	"context"
	"fmt"
	"time"

	"github.com/gokoda/core/errs"
	"github.com/gokoda/core/retry"
)

func Example() {
	calls := 0
	err := retry.Do(context.Background(), func(ctx context.Context) error {
		calls++
		if calls < 3 {
			return errs.Unavailable("payments API is down")
		}
		return nil
	}, retry.WithBackoff(retry.Backoff{Initial: time.Millisecond}))

	fmt.Println(calls, err)
	// Output: 3 <nil>
}

func ExamplePermanent() {
	err := retry.Do(context.Background(), func(ctx context.Context) error {
		return retry.Permanent(fmt.Errorf("card declined"))
	})
	fmt.Println(err)
	// Output: card declined
}
