package main

import (
	"context"
	"fmt"
	"iot-monitoring/internal/config"
	"iot-monitoring/internal/generator"
	"iot-monitoring/internal/model"
	"log"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/joho/godotenv"
)

func main() {
	if err := godotenv.Load(); err != nil {
		log.Println("Файл .env не найден")
	}
	cfg, err := config.LoadConfig()
	if err != nil {
		panic(err)
	}

	out := make(chan model.Telemetry, 1000)

	ctx, cancel := context.WithTimeout(context.Background(), cfg.Duration)
	defer cancel()
	client := &http.Client{Timeout: cfg.Timeout}

	var genWg sync.WaitGroup
	for i := 0; i < cfg.Workers; i++ {
		genWg.Add(1)
		go generator.RunSensor(ctx, &genWg, cfg, i, out)
	}

	go func() {
		genWg.Wait()
		close(out)
	}()

	var requests, errors atomic.Int64
	start := time.Now()

	const senders = 20
	var sendWg sync.WaitGroup
	for i := 0; i < senders; i++ {
		sendWg.Add(1)
		go func() {
			defer sendWg.Done()
			for point := range out {
				err := generator.SendTelemetry(client, cfg.ServerURL, point)
				requests.Add(1)
				if err != nil {
					errors.Add(1)
				}
			}
		}()
	}
	sendWg.Wait()

	elapsed := time.Since(start)
	fmt.Printf("requests=%d errors=%d duration=%.2fs rps=%.2f\n",
		requests.Load(), errors.Load(), elapsed.Seconds(),
		float64(requests.Load())/elapsed.Seconds())
}
