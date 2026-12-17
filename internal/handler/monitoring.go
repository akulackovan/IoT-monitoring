package handler

import (
	"encoding/json"
	"errors"
	"iot-monitoring/internal/analytics"
	"iot-monitoring/internal/cache"
	"iot-monitoring/internal/model"
	"iot-monitoring/internal/worker"
	"log"
	"net/http"
	"time"

	"github.com/redis/go-redis/v9"
)

type MonitoringHandler struct {
	Analyzer     *analytics.Analyzer
	Metrics      chan model.Telemetry
	RedisStorage *cache.RedisStorage
	ModeCtrl     *worker.ModeController
	l1           *l1Cache
}

func NewMonitoringHandler(analyzer *analytics.Analyzer, metrics chan model.Telemetry, redisStorage *cache.RedisStorage, mode *worker.ModeController) *MonitoringHandler {
	return &MonitoringHandler{
		Analyzer:     analyzer,
		Metrics:      metrics,
		RedisStorage: redisStorage,
		ModeCtrl:     mode,
		l1:           newL1Cache(500 * time.Millisecond),
	}
}

func (h *MonitoringHandler) RegisterRoutes(r *http.ServeMux) {
	r.HandleFunc("GET /health", h.Health)
	r.HandleFunc("POST /telemetry", h.PostTelemetry)
	r.HandleFunc("GET /analyze/{id}", h.GetTelemetry)
	r.HandleFunc("POST /mode/{mode}", h.SetStorageMode)
	r.HandleFunc("POST /reset", h.ResetStats)
	r.HandleFunc("POST /api/v1/alerts", h.PostAlert)

}

func (h *MonitoringHandler) InvalidateL1(device string) {
	h.l1.Invalidate(device)
}

func (h *MonitoringHandler) ResetL1() {
	h.l1.Reset()
}

func (h *MonitoringHandler) Health(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
}

func (h *MonitoringHandler) PostTelemetry(w http.ResponseWriter, r *http.Request) {

	var point model.Telemetry

	decoder := json.NewDecoder(r.Body)

	if err := decoder.Decode(&point); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	select {
	case h.Metrics <- point:
		w.WriteHeader(http.StatusAccepted)

	case <-r.Context().Done():
		return

	default:
		http.Error(w, "Analytics queue is full", http.StatusServiceUnavailable)
	}
}

func (h *MonitoringHandler) GetTelemetry(
	w http.ResponseWriter,
	r *http.Request,
) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "id is required", http.StatusBadRequest)
		return
	}

	var state analytics.SensorState

	if !h.ModeCtrl.ReadCache() {
		state = h.Analyzer.GetState(id)
	} else {
		if state, ok := h.l1.Get(id); ok {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(state)
			return
		}

		var err error
		state, err = h.RedisStorage.GetSensorData(r.Context(), id)
		if errors.Is(err, redis.Nil) {
			state = h.Analyzer.GetState(id)
		} else if err != nil {
			http.Error(w, "Failed to get Redis data", http.StatusInternalServerError)
			return
		}

		h.l1.Set(id, state)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(state)
}

func (h *MonitoringHandler) SetStorageMode(w http.ResponseWriter, r *http.Request) {
	switch r.PathValue("mode") {
	case "memory":
		h.ModeCtrl.Set(false, false)
	case "cache":
		h.ModeCtrl.Set(false, true)
	case "redis-calc":
		h.ModeCtrl.Set(true, false)
	case "full-redis":
		h.ModeCtrl.Set(true, true)
	default:
		http.Error(w, "allowed modes: memory, cache, redis-calc, full-redis", http.StatusBadRequest)
		return
	}

	w.WriteHeader(http.StatusOK)
}

func (h *MonitoringHandler) ResetStats(w http.ResponseWriter, r *http.Request) {
	h.Analyzer.Reset()
	_ = h.RedisStorage.ResetAll(r.Context())
	h.ResetL1()
	w.WriteHeader(http.StatusOK)
}

func (h *MonitoringHandler) PostAlert(w http.ResponseWriter, r *http.Request) {
	var payload struct {
		Status string `json:"status"`
		Alerts []struct {
			Status      string            `json:"status"`
			Labels      map[string]string `json:"labels"`
			Annotations map[string]string `json:"annotations"`
		} `json:"alerts"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}
	for _, alert := range payload.Alerts {
		alertName := alert.Labels["alertname"]
		if alertName == "" {
			alertName = "unknown"
		}
		status := alert.Status
		if status == "" {
			status = payload.Status
		}
		log.Printf("Alertmanager: alertname=%s status=%s summary=%s",
			alertName, status, alert.Annotations["summary"])
	}
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"status": "received"})
}
