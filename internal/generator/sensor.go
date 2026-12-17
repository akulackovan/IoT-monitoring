package generator

import (
	"context"
	"fmt"
	"math/rand/v2"
	"sync"
	"time"

	"iot-monitoring/internal/model"
)

func GenerateValue(rng *rand.Rand, cfg model.SensorConfig) (float64, bool) {
	delta := (rng.Float64()*2 - 1) * cfg.MaxStep

	value := cfg.BaseValue + delta

	if value < cfg.Min {
		value = cfg.Min
	}
	if value > cfg.Max {
		value = cfg.Max
	}
	isAnomaly := false
	if rng.Float64() < cfg.AnomalyProb {
		value *= cfg.AnomalyMultiplier
		isAnomaly = true
	}

	return value, isAnomaly
}

func RunSensor(
	ctx context.Context,
	wg *sync.WaitGroup,
	cfg *model.Config,
	deviceID int,
	out chan<- model.Telemetry,
) {
	defer wg.Done()
	rng := rand.New(rand.NewPCG(cfg.Seed, uint64(deviceID)))
	ticker := time.NewTicker(cfg.Interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return

		case now := <-ticker.C:
			RPSValue, RPSAnomaly := GenerateValue(rng, cfg.RPSConfig)
			CPUValue, CPUAnomaly := GenerateValue(rng, cfg.CPUConfig)

			point := model.Telemetry{
				Device:     fmt.Sprintf("sensor-%d", deviceID),
				Timestamp:  now.UTC().Format(time.RFC3339Nano),
				RPS:        RPSValue,
				CPU:        CPUValue,
				RPSAnomaly: RPSAnomaly,
				CPUAnomaly: CPUAnomaly,
			}

			select {
			case out <- point:
			case <-ctx.Done():
				return
			}
		}
	}
}
