package handler

import (
	"sync"
	"time"

	"iot-monitoring/internal/analytics"
)

type l1Entry struct {
	state   analytics.SensorState
	expires time.Time
}

type l1Cache struct {
	mu  sync.RWMutex
	m   map[string]l1Entry
	ttl time.Duration
}

func newL1Cache(ttl time.Duration) *l1Cache {
	return &l1Cache{
		m:   make(map[string]l1Entry),
		ttl: ttl,
	}
}

func (c *l1Cache) Get(device string) (analytics.SensorState, bool) {
	c.mu.RLock()
	e, ok := c.m[device]
	c.mu.RUnlock()

	if !ok || time.Now().After(e.expires) {
		return analytics.SensorState{}, false
	}
	return e.state, true
}

func (c *l1Cache) Set(device string, state analytics.SensorState) {
	c.mu.Lock()
	c.m[device] = l1Entry{
		state:   state,
		expires: time.Now().Add(c.ttl),
	}
	c.mu.Unlock()
}

func (c *l1Cache) Invalidate(device string) {
	c.mu.Lock()
	delete(c.m, device)
	c.mu.Unlock()
}

func (c *l1Cache) Reset() {
	c.mu.Lock()
	c.m = make(map[string]l1Entry)
	c.mu.Unlock()
}
