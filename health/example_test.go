package health_test

import (
	"context"
	"errors"
	"fmt"

	"github.com/gokoda/core/health"
)

func Example() {
	var checks health.Registry
	checks.Add("postgres", func(ctx context.Context) error { return nil })
	checks.Add("redis", func(ctx context.Context) error { return errors.New("connection refused") })

	report := checks.Check(context.Background())

	fmt.Println(report.OK(), report.Failed())
	// Output: false [redis]
}
