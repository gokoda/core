package discovery_test

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/gokoda/core/discovery"
	"github.com/gokoda/core/errs"
)

func ids(eps []discovery.Endpoint) string {
	var out []string
	for _, e := range eps {
		out = append(out, e.ID+"="+e.Addr)
	}
	return strings.Join(out, ",")
}

func next(t *testing.T, ch <-chan []discovery.Endpoint) []discovery.Endpoint {
	t.Helper()
	select {
	case eps, ok := <-ch:
		if !ok {
			t.Fatal("watch closed")
		}
		return eps
	case <-time.After(time.Second):
		t.Fatal("no update")
		return nil
	}
}

func TestMemoryRegisterResolve(t *testing.T) {
	ctx := context.Background()
	m := discovery.NewMemory()
	a := discovery.Endpoint{Service: "payroll", Protocol: discovery.ProtocolGRPC, ID: "a", Addr: "10.0.0.1:9090"}
	b := discovery.Endpoint{Service: "payroll", Protocol: discovery.ProtocolGRPC, ID: "b", Addr: "10.0.0.2:9090"}
	h := discovery.Endpoint{Service: "payroll", Protocol: discovery.ProtocolHTTP, ID: "a", Addr: "10.0.0.1:8080"}
	for _, e := range []discovery.Endpoint{b, a, h} {
		if err := m.Register(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	eps, _ := m.Resolve(ctx, "payroll", discovery.ProtocolGRPC)
	if got := ids(eps); got != "a=10.0.0.1:9090,b=10.0.0.2:9090" {
		t.Fatalf("grpc = %s", got)
	}
	a.Addr = "10.0.0.9:9090" // re-registering replaces
	_ = m.Register(ctx, a)
	_ = m.Deregister(ctx, b)
	_ = m.Deregister(ctx, b) // twice is fine
	eps, _ = m.Resolve(ctx, "payroll", discovery.ProtocolGRPC)
	if got := ids(eps); got != "a=10.0.0.9:9090" {
		t.Fatalf("after changes = %s", got)
	}
	eps, _ = m.Resolve(ctx, "ledger", discovery.ProtocolGRPC)
	if len(eps) != 0 {
		t.Fatalf("unknown service = %v", eps)
	}
}

func TestMemoryWatch(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	m := discovery.NewMemory()
	a := discovery.Endpoint{Service: "payroll", Protocol: "grpc", ID: "a", Addr: "a:1"}
	_ = m.Register(ctx, a)
	ch, err := m.Watch(ctx, "payroll", "grpc")
	if err != nil {
		t.Fatal(err)
	}
	if got := ids(next(t, ch)); got != "a=a:1" {
		t.Fatalf("initial = %s", got)
	}
	_ = m.Register(ctx, discovery.Endpoint{Service: "payroll", Protocol: "http", ID: "a", Addr: "a:2"}) // other protocol: no update
	_ = m.Register(ctx, discovery.Endpoint{Service: "payroll", Protocol: "grpc", ID: "b", Addr: "b:1"})
	if got := ids(next(t, ch)); got != "a=a:1,b=b:1" {
		t.Fatalf("after register = %s", got)
	}
	// A slow reader gets the latest list only.
	_ = m.Deregister(ctx, a)
	_ = m.Register(ctx, discovery.Endpoint{Service: "payroll", Protocol: "grpc", ID: "c", Addr: "c:1"})
	if got := ids(next(t, ch)); got != "b=b:1,c=c:1" {
		t.Fatalf("latest = %s", got)
	}
	cancel()
	select {
	case _, ok := <-ch:
		if ok {
			t.Fatal("unexpected update after cancel")
		}
	case <-time.After(time.Second):
		t.Fatal("watch not closed")
	}
}

func TestAdvertiseAddr(t *testing.T) {
	for _, tc := range []struct{ advertise, bound, want string }{
		{"payroll.internal:9090", "[::]:9090", "payroll.internal:9090"},
		{"payroll.internal", "[::]:9090", "payroll.internal:9090"},
		{"fd12::5", "[::]:8080", "[fd12::5]:8080"},
		{"", "127.0.0.1:9090", "127.0.0.1:9090"},
		{"", "10.1.2.3:9090", "10.1.2.3:9090"},
	} {
		got, err := discovery.AdvertiseAddr(tc.advertise, tc.bound)
		if err != nil || got != tc.want {
			t.Errorf("AdvertiseAddr(%q, %q) = %q, %v; want %q", tc.advertise, tc.bound, got, err, tc.want)
		}
	}
	for _, bound := range []string{"[::]:9090", "0.0.0.0:9090", ":9090"} {
		got, err := discovery.AdvertiseAddr("", bound)
		if err != nil {
			t.Fatal(err)
		}
		host, port, _ := net.SplitHostPort(got)
		if port != "9090" || host == "" {
			t.Errorf("AdvertiseAddr(%q) = %q", bound, got)
		}
		if ip := net.ParseIP(host); ip != nil && (ip.IsUnspecified() || ip.IsLoopback()) {
			t.Errorf("AdvertiseAddr(%q) = %q, want this machine's address", bound, got)
		}
	}
	if _, err := discovery.AdvertiseAddr("", "nonsense"); !errs.Is(err, errs.KindInvalid) {
		t.Errorf("bad bound: %v", err)
	}
	if _, err := discovery.AdvertiseAddr(":9090", "[::]:9090"); !errs.Is(err, errs.KindInvalid) {
		t.Errorf("advertise without host: %v", err)
	}
}

func TestInstanceID(t *testing.T) {
	if a, b := discovery.InstanceID(), discovery.InstanceID(); a == "" || a != b {
		t.Fatalf("InstanceID = %q, %q", a, b)
	}
}
