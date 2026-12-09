package discovery_test

import (
	"context"
	"fmt"

	"github.com/gokoda/core/discovery"
)

func Example() {
	ctx := context.Background()
	reg := discovery.NewMemory() // plug/etcd in a real service

	// A server announces itself when it starts…
	addr, _ := discovery.AdvertiseAddr("payroll-1.internal", "[::]:9090")
	_ = reg.Register(ctx, discovery.Endpoint{Service: "payroll", Protocol: discovery.ProtocolGRPC, ID: "payroll-1", Addr: addr})

	// …and a client finds it by name.
	eps, _ := reg.Resolve(ctx, "payroll", discovery.ProtocolGRPC)
	fmt.Println(eps[0].Addr)
	// Output: payroll-1.internal:9090
}
