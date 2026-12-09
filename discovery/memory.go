package discovery

import (
	"context"
	"maps"
	"slices"
	"strings"
	"sync"
)

// Memory is a Registry and a Resolver in memory.
type Memory struct {
	mu       sync.Mutex
	services map[string]map[string]Endpoint // service/protocol → ID → endpoint
	watchers map[string]map[*Feed]struct{}  // service/protocol → watchers
}

var (
	_ Registry = (*Memory)(nil)
	_ Resolver = (*Memory)(nil)
)

// NewMemory returns an empty in-memory registry.
func NewMemory() *Memory {
	return &Memory{services: map[string]map[string]Endpoint{}, watchers: map[string]map[*Feed]struct{}{}}
}

func memKey(service, protocol string) string { return service + "/" + protocol }

// Register adds e, or replaces the endpoint with its ID.
func (m *Memory) Register(_ context.Context, e Endpoint) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := memKey(e.Service, e.Protocol)
	if m.services[k] == nil {
		m.services[k] = map[string]Endpoint{}
	}
	e.Meta = maps.Clone(e.Meta)
	m.services[k][e.ID] = e
	m.notify(k)
	return nil
}

// Deregister removes e.
func (m *Memory) Deregister(_ context.Context, e Endpoint) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := memKey(e.Service, e.Protocol)
	if _, ok := m.services[k][e.ID]; !ok {
		return nil
	}
	delete(m.services[k], e.ID)
	m.notify(k)
	return nil
}

// Resolve returns the registered endpoints, sorted by ID.
func (m *Memory) Resolve(_ context.Context, service, protocol string) ([]Endpoint, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.list(memKey(service, protocol)), nil
}

// Watch sends the endpoints now and after every change.
func (m *Memory) Watch(ctx context.Context, service, protocol string) (<-chan []Endpoint, error) {
	k := memKey(service, protocol)
	f := NewFeed()
	m.mu.Lock()
	if m.watchers[k] == nil {
		m.watchers[k] = map[*Feed]struct{}{}
	}
	m.watchers[k][f] = struct{}{}
	f.Send(m.list(k))
	m.mu.Unlock()
	go func() {
		<-ctx.Done()
		m.mu.Lock()
		delete(m.watchers[k], f)
		m.mu.Unlock()
		f.Close()
	}()
	return f.C(), nil
}

func (m *Memory) list(k string) []Endpoint {
	eps := slices.Collect(maps.Values(m.services[k]))
	slices.SortFunc(eps, func(a, b Endpoint) int { return strings.Compare(a.ID, b.ID) })
	return eps
}

func (m *Memory) notify(k string) {
	list := m.list(k)
	for f := range m.watchers[k] {
		f.Send(list)
	}
}

// Feed delivers endpoint lists to one Watch reader, keeping only the
// latest when the reader falls behind. Resolver implementations use it to
// give Watch its semantics.
type Feed struct {
	ch     chan []Endpoint
	mu     sync.Mutex
	closed bool
}

// NewFeed returns an open feed.
func NewFeed() *Feed { return &Feed{ch: make(chan []Endpoint, 1)} }

// C returns the channel the reader receives from.
func (f *Feed) C() <-chan []Endpoint { return f.ch }

// Send offers list to the reader without blocking, replacing a list it
// hasn't received yet. Sends after Close are ignored.
func (f *Feed) Send(list []Endpoint) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed {
		return
	}
	select {
	case <-f.ch: // drop the stale list
	default:
	}
	f.ch <- list
}

// Close closes the channel; a list not yet received is still delivered.
func (f *Feed) Close() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.closed {
		f.closed = true
		close(f.ch)
	}
}
