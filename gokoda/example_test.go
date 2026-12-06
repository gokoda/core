package gokoda_test

import (
	"context"
	"fmt"

	"github.com/gokoda/core/gokoda"
)

// The ports and adapters a service binds itself.
type Greeter interface{ Greet(name string) string }

type englishGreeter struct{}

func (englishGreeter) Greet(name string) string { return "hello " + name }

// A use case: its Greeter field is injected, and it is built
// automatically wherever it is needed.
type GreetingService struct {
	Greeter Greeter
}

// A controller a server module would receive.
type Controller struct {
	Greetings *GreetingService
}

func Example() {
	ctrl := &Controller{}
	_, err := gokoda.New("greeter").
		Bind(func(b *gokoda.Binder) {
			gokoda.Bind[Greeter](b, &englishGreeter{})
			b.Use(ctrl) // what httpserver.WithControllers does
		}).
		Build(context.Background()) // Start() in main
	fmt.Println(err, ctrl.Greetings.Greeter.Greet("ada"))
	// Output: <nil> hello ada
}
