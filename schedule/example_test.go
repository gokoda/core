package schedule_test

import (
	"context"
	"time"

	"github.com/gokoda/core/app"
	"github.com/gokoda/core/schedule"
)

func expireHolds(ctx context.Context) error  { return nil }
func closePayroll(ctx context.Context) error { return nil }

func Example() {
	freetown, _ := time.LoadLocation("Africa/Freetown")
	a := app.New("payrun")
	a.Add(
		schedule.Every("expire-holds", time.Minute, expireHolds, schedule.WithJitter(0.1)),
		schedule.Daily("payroll-close", "02:30", closePayroll,
			schedule.In(freetown),
			schedule.WithTimeout(10*time.Minute),
			// schedule.Singleton(db), // with a *pg.DB: only one replica runs it
		),
	)
	// Output:
}
