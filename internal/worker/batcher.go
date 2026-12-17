package worker

import (
	"context"
	"encoding/json"
	"log"
	"sync"
	"time"

	"iot-monitoring/internal/analytics"
	"iot-monitoring/internal/cache"
)

type stateBatcher struct {
	mu    sync.Mutex
	dirty map[string]analytics.SensorState
}

func newStateBatcher() *stateBatcher {
	return &stateBatcher{dirty: make(map[string]analytics.SensorState)}
}

func (b *stateBatcher) Put(device string, s analytics.SensorState) {
	b.mu.Lock()
	b.dirty[device] = s
	b.mu.Unlock()
}

func (b *stateBatcher) run(ctx context.Context, r *cache.RedisStorage, onFlush func(device string)) {
	ticker := time.NewTicker(150 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			b.mu.Lock()
			if len(b.dirty) == 0 {
				b.mu.Unlock()
				continue
			}
			batch := b.dirty
			b.dirty = make(map[string]analytics.SensorState)
			b.mu.Unlock()

			pipe := r.Client().Pipeline()
			for dev, st := range batch {
				payload, err := json.Marshal(st)
				if err != nil {
					continue
				}
				pipe.Set(ctx, "analysis:"+dev, payload, r.TTL())
			}
			if _, err := pipe.Exec(ctx); err != nil {
				log.Printf("batch save error: %v", err)
				continue
			}
			if onFlush != nil {
				for dev := range batch {
					onFlush(dev)
				}
			}
		}
	}
}
