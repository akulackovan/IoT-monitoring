package main

import (
	"cmp"
	"context"
	"iot-monitoring/internal/analytics"
	"iot-monitoring/internal/cache"
	"iot-monitoring/internal/handler"
	"iot-monitoring/internal/metrics"
	"iot-monitoring/internal/model"
	"iot-monitoring/internal/worker"
	"log"
	"net/http"
	_ "net/http/pprof"
	"os"
	"strconv"
	"time"

	"github.com/joho/godotenv"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

func main() {
	if err := godotenv.Load(); err != nil {
		log.Println("Файл .env не найден, используем переменные окружения")
	}
	redis, err := cache.NewRedisStorage(context.Background())
	if err != nil {
		log.Fatalf("Ошибка подключения к Redis: %v", err)
	}
	defer redis.Close()

	analyzer := analytics.NewAnalyzer()

	queueSize := 1000
	if val, err := strconv.Atoi(os.Getenv("QUEUE_SIZE")); err == nil && val > 0 {
		queueSize = val
	}
	telemetry := make(chan model.Telemetry, queueSize)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	modeController := worker.NewModeController(false, false)
	workers := 1
	if val, err := strconv.Atoi(os.Getenv("WORKERS_TELEMETRY")); err == nil && val > 0 {
		workers = val
	}

	monitoringHandler := handler.NewMonitoringHandler(
		analyzer,
		telemetry,
		redis,
		modeController,
	)
	for i := 0; i < workers; i++ {
		worker.StartWorker(ctx, analyzer, redis, telemetry, modeController, monitoringHandler.InvalidateL1)
	}

	mux := http.NewServeMux()
	monitoringHandler.RegisterRoutes(mux)
	mux.Handle("GET /metrics", promhttp.Handler())
	wrappedMux := metrics.MetricsMiddleware(mux)

	go func() {
		log.Println(http.ListenAndServe("localhost:6060", nil))
	}()
	port := cmp.Or(os.Getenv("PORT"), "8080")

	server := &http.Server{
		Addr:         ":" + port,
		Handler:      wrappedMux,
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 10 * time.Second,
	}

	log.Printf("Сервер запущен на порту :%s", port)
	if err := server.ListenAndServe(); err != nil {
		log.Fatalf("Ошибка запуска сервера: %v", err)
	}
}
