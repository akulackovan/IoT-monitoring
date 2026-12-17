package cache

import (
	"context"
	"encoding/json"
	"fmt"
	"iot-monitoring/internal/analytics"
	"iot-monitoring/internal/config"
	"iot-monitoring/internal/model"
	"strconv"
	"time"

	_ "embed"

	"github.com/redis/go-redis/v9"
)

//go:embed lua/calculate.lua
var calculateLua string

var calculateTelemetryScript = redis.NewScript(calculateLua)

type RedisStorage struct {
	client *redis.Client
	config *model.ConfigRedis
}

func NewRedisStorage(ctx context.Context) (*RedisStorage, error) {
	cfg, err := config.LoadConfigRedis()
	if err != nil {
		return nil, err
	}

	db := redis.NewClient(&redis.Options{
		Addr:         cfg.Addr,
		Password:     cfg.Password,
		DB:           cfg.DB,
		Username:     cfg.User,
		MaxRetries:   cfg.MaxRetries,
		DialTimeout:  cfg.DialTimeout,
		ReadTimeout:  cfg.Timeout,
		WriteTimeout: cfg.Timeout,
		PoolSize:     100,
		MinIdleConns: 20,
		PoolTimeout:  500 * time.Millisecond,
	})

	if err := db.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("failed to connect to redis server: %w", err)
	}

	return &RedisStorage{client: db, config: cfg}, nil
}

func (r *RedisStorage) Client() *redis.Client { return r.client }
func (r *RedisStorage) TTL() time.Duration    { return r.config.TTL }

func (r *RedisStorage) Close() error {
	return r.client.Close()
}

func (r *RedisStorage) SaveSensorData(ctx context.Context, device string, data analytics.SensorState) error {
	payload, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("sensor state: %w", err)
	}
	return r.client.Set(ctx, "analysis:"+device, payload, r.config.TTL).Err()
}

func (r *RedisStorage) GetSensorData(
	ctx context.Context,
	device string,
) (analytics.SensorState, error) {
	var state analytics.SensorState

	key := "analysis:" + device

	data, err := r.client.Get(ctx, key).Bytes()
	if err != nil {
		return state, err
	}

	if err := json.Unmarshal(data, &state); err != nil {
		return state, fmt.Errorf("failed to sensor state: %w", err)
	}

	return state, nil
}

func (r *RedisStorage) Calculate(ctx context.Context, device string, point model.Telemetry) (model.TelemetryWindow, error) {
	var window model.TelemetryWindow

	payload, err := json.Marshal(point)
	if err != nil {
		return window, err
	}

	prefix := "calc:{" + device + "}:"
	keys := []string{
		prefix + "cpu",
		prefix + "rps",
		prefix + "meta",
	}
	maxLen := 50
	ttlSec := int(r.config.TTL.Seconds())

	res, err := calculateTelemetryScript.Run(ctx, r.client, keys, payload, maxLen, ttlSec).Text()
	if err != nil {
		return window, err
	}

	if err := json.Unmarshal([]byte(res), &window); err != nil {
		return window, err
	}
	return window, nil
}

func (r *RedisStorage) GetTelemetryWindow(
	ctx context.Context,
	device string,
) (model.TelemetryWindow, error) {
	var window model.TelemetryWindow
	prefix := "calc:{" + device + "}:"

	pipe := r.client.Pipeline()
	cpuCmd := pipe.LRange(ctx, prefix+"cpu", 0, -1)
	rpsCmd := pipe.LRange(ctx, prefix+"rps", 0, -1)
	metaCmd := pipe.HGetAll(ctx, prefix+"meta")
	if _, err := pipe.Exec(ctx); err != nil {
		return window, err
	}

	cpuVals := cpuCmd.Val()
	for i := len(cpuVals) - 1; i >= 0; i-- {
		if v, err := strconv.ParseFloat(cpuVals[i], 64); err == nil {
			window.DataCPU = append(window.DataCPU, v)
		}
	}
	rpsVals := rpsCmd.Val()
	for i := len(rpsVals) - 1; i >= 0; i-- {
		if v, err := strconv.ParseFloat(rpsVals[i], 64); err == nil {
			window.DataRPS = append(window.DataRPS, v)
		}
	}

	meta := metaCmd.Val()
	window.SumCPU, _ = strconv.ParseFloat(meta["sum_CPU"], 64)
	window.SumSqCPU, _ = strconv.ParseFloat(meta["sum_sq_CPU"], 64)
	window.SumRPS, _ = strconv.ParseFloat(meta["sum_RPS"], 64)
	window.SumSqRPS, _ = strconv.ParseFloat(meta["sum_sq_RPS"], 64)
	window.CPUZScore, _ = strconv.ParseFloat(meta["z_cpu"], 64)
	window.RPSZScore, _ = strconv.ParseFloat(meta["z_rps"], 64)
	window.CPUAnomaly = meta["anom_cpu"] == "1"
	window.RPSAnomaly = meta["anom_rps"] == "1"
	window.LenCPU = len(window.DataCPU)
	window.LenRPS = len(window.DataRPS)

	return window, nil
}

func (r *RedisStorage) ResetAll(ctx context.Context) error {
	for _, pattern := range []string{"calc:*", "analysis:*"} {
		var cursor uint64
		for {
			keys, next, err := r.client.Scan(ctx, cursor, pattern, 100).Result()
			if err != nil {
				return err
			}
			if len(keys) > 0 {
				if err := r.client.Del(ctx, keys...).Err(); err != nil {
					return err
				}
			}
			cursor = next
			if cursor == 0 {
				break
			}
		}
	}
	return nil
}
