// Package discovery lets services find each other by name instead of by
// address. A server registers the address it serves on with a Registry
// when it starts and removes it when it stops; a client watches a Resolver
// for the addresses of the service it calls.
//
// Most platforms already do this with DNS: on Kubernetes, Docker Compose
// and Railway a service is reachable by its name, and clients configured
// with a target such as "payroll:9090" need nothing from this package. A
// registry is for the places DNS doesn't reach, such as VMs, or when
// clients need every instance's address as soon as it changes.
//
// The ports are implemented by github.com/gokoda/plug/etcd. With its module
// in a service, the gRPC and HTTP servers register themselves, and clients
// reach other services through "discovery:///payroll" (gRPC) or
// "discovery://payroll" (HTTP):
//
//	gokoda.New("search").Modules(
//		etcd.Module(),
//		grpcclient.Module("PAYROLL", payrollv1.NewPayrollServiceClient), // PAYROLL_GRPC_TARGET=discovery:///payroll
//	)
//
// Memory implements both ports in memory, for tests and for running
// several services in one process.
package discovery

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"sync"
)

// Protocols a gokoda server registers under.
const (
	ProtocolGRPC = "grpc"
	ProtocolHTTP = "http"
)

// Endpoint is one address that one instance of a service serves a protocol
// on. A service with three replicas, each serving gRPC and HTTP, has six.
type Endpoint struct {
	Service  string            `json:"service"`        // the service's name, such as "payroll"
	Protocol string            `json:"protocol"`       // ProtocolGRPC, ProtocolHTTP or another
	ID       string            `json:"id"`             // the instance, unique among the service's instances
	Addr     string            `json:"addr"`           // host:port that other services can reach
	Meta     map[string]string `json:"meta,omitempty"` // optional labels, such as the version
}

// Registry is where servers announce their endpoints.
type Registry interface {
	// Register announces e until Deregister is called or the registry
	// stops. Registering the same service, protocol and ID again replaces
	// the endpoint. If the process dies without deregistering, the
	// registry removes the endpoint after a short time.
	Register(ctx context.Context, e Endpoint) error
	// Deregister removes e, found by its service, protocol and ID.
	Deregister(ctx context.Context, e Endpoint) error
}

// Resolver finds the endpoints of a service.
type Resolver interface {
	// Resolve returns the endpoints registered for service and protocol
	// now, in no particular order; none is not an error.
	Resolve(ctx context.Context, service, protocol string) ([]Endpoint, error)
	// Watch sends the current endpoints at once and then the complete
	// list again after every change, until ctx ends and the channel is
	// closed. A reader that falls behind gets the latest list, not every
	// one in between.
	Watch(ctx context.Context, service, protocol string) (<-chan []Endpoint, error)
}

// InstanceID returns an ID for this process: the host name and a random
// suffix, the same for every call. Servers register under it, so a
// process's gRPC and HTTP endpoints share an ID.
func InstanceID() string { return instanceID() }

var instanceID = sync.OnceValue(func() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	host, err := os.Hostname()
	if err != nil || host == "" {
		host = "instance"
	}
	return host + "-" + hex.EncodeToString(b)
})
