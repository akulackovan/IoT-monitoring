package config

import (
	"cmp"
	"iot-monitoring/internal/model"
	"os"
	"strconv"
	"time"
)

func LoadConfig() (*model.Config, error) {
	port := cmp.Or(os.Getenv("PORT"), "8080")
	host := cmp.Or(os.Getenv("SERVER_HOST"), "localhost")

	seed, err := strconv.ParseUint(
		cmp.Or(os.Getenv("SEED"), "42"), 10, 64)
	if err != nil {
		return nil, err
	}

	duration, err := time.ParseDuration(
		cmp.Or(os.Getenv("DURATION"), "60s"))
	if err != nil {
		return nil, err
	}

	timeout, err := time.ParseDuration(
		cmp.Or(os.Getenv("TIMEOUT"), "60s"))
	if err != nil {
		return nil, err
	}

	workers, err := strconv.Atoi(
		cmp.Or(os.Getenv("WORKERS"), "64"))
	if err != nil {
		return nil, err
	}

	interval, err := time.ParseDuration(
		cmp.Or(os.Getenv("INTERVAL"), "1s"))
	if err != nil {
		return nil, err
	}

	cpuBaseValue, err := strconv.ParseFloat(
		cmp.Or(os.Getenv("CPU_BASE_VALUE"), "25.0"), 64)
	if err != nil {
		return nil, err
	}

	cpuMax, err := strconv.ParseFloat(
		cmp.Or(os.Getenv("CPU_MAX"), "100.0"), 64)
	if err != nil {
		return nil, err
	}
	cpuMin, err := strconv.ParseFloat(
		cmp.Or(os.Getenv("CPU_MIN"), "0.0"), 64)
	if err != nil {
		return nil, err
	}
	cpuMaxStep, err := strconv.ParseFloat(
		cmp.Or(os.Getenv("CPU_MAX_STEP"), "2.0"), 64)
	if err != nil {
		return nil, err
	}
	cpuAnomalyProb, err := strconv.ParseFloat(
		cmp.Or(os.Getenv("CPU_ANOMALY_PROB"), "0.01"), 64)
	if err != nil {
		return nil, err
	}
	cpuAnomalyMultiplier, err := strconv.ParseFloat(
		cmp.Or(os.Getenv("CPU_ANOMALY_MULTIPLIER"), "3"), 64)
	if err != nil {
		return nil, err
	}

	rpsBaseValue, err := strconv.ParseFloat(
		cmp.Or(os.Getenv("RPS_BASE_VALUE"), "300.0"), 64)
	if err != nil {
		return nil, err
	}

	rpsMax, err := strconv.ParseFloat(
		cmp.Or(os.Getenv("RPS_MAX"), "5000.0"), 64)
	if err != nil {
		return nil, err
	}
	rpsMin, err := strconv.ParseFloat(
		cmp.Or(os.Getenv("RPS_MIN"), "0.0"), 64)
	if err != nil {
		return nil, err
	}
	rpsMaxStep, err := strconv.ParseFloat(
		cmp.Or(os.Getenv("RPS_MAX_STEP"), "30.0"), 64)
	if err != nil {
		return nil, err
	}
	rpsAnomalyProb, err := strconv.ParseFloat(
		cmp.Or(os.Getenv("RPS_ANOMALY_PROB"), "0.01"), 64)
	if err != nil {
		return nil, err
	}
	rpsAnomalyMultiplier, err := strconv.ParseFloat(
		cmp.Or(os.Getenv("RPS_ANOMALY_MULTIPLIER"), "3"), 64)
	if err != nil {
		return nil, err
	}

	return &model.Config{
		ServerURL: "http://" + host + ":" + port + "/telemetry",
		Duration:  duration,
		Timeout:   timeout,
		Seed:      seed,
		Workers:   workers,
		Interval:  interval,

		CPUConfig: model.SensorConfig{
			BaseValue:         cpuBaseValue,
			MaxStep:           cpuMaxStep,
			Max:               cpuMax,
			Min:               cpuMin,
			AnomalyProb:       cpuAnomalyProb,
			AnomalyMultiplier: cpuAnomalyMultiplier,
		},
		RPSConfig: model.SensorConfig{
			BaseValue:         rpsBaseValue,
			MaxStep:           rpsMaxStep,
			Max:               rpsMax,
			Min:               rpsMin,
			AnomalyProb:       rpsAnomalyProb,
			AnomalyMultiplier: rpsAnomalyMultiplier,
		},
	}, nil
}
