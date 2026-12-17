package worker

import (
	"context"
	"log"

	"iot-monitoring/internal/analytics"
	"iot-monitoring/internal/cache"
	"iot-monitoring/internal/model"
)

func StartWorker(
	ctx context.Context,
	analyzer *analytics.Analyzer,
	redisStorage *cache.RedisStorage,
	metrics <-chan model.Telemetry,
	modeCtrl *ModeController,
	onSave func(device string),
) {
	batcher := newStateBatcher()
	go batcher.run(ctx, redisStorage, onSave)
	go func() {
		for {
			select {
			case <-ctx.Done():
				return

			case point, ok := <-metrics:
				if !ok {
					return
				}

				var state analytics.SensorState

				if modeCtrl.CalcInRedis() {
					window, err := redisStorage.Calculate(ctx, point.Device, point)
					if err != nil {
						log.Printf("Redis calculation error: %v", err)
						continue
					}
					state = analyzer.ProcessRedis(point, window)
				} else {
					state = analyzer.Process(point)
				}

				if modeCtrl.ReadCache() {
					batcher.Put(point.Device, state)
				}
			}
		}
	}()
}
