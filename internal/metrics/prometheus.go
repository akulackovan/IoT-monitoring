package metrics

import (
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

type statusRecorder struct {
	http.ResponseWriter
	status int
}

var (
	TotalRequests = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "http_requests_total",
			Help: "Total number of HTTP requests",
		},
		[]string{"method", "endpoint", "status"},
	)

	RequestDuration = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "http_request_duration_seconds",
			Help:    "Request duration",
			Buckets: []float64{0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.5},
		},
		[]string{"method", "endpoint"},
	)
	DetectedAnomaliesTotal = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "anomalies_detected_total",
		Help: "Number of detected anomalies (z-score > 2)",
	})
	RealAnomaliesTotal = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "anomalies_real_total",
		Help: "Number of real anomalies",
	})
	FalsePositiveAnomaliesTotal = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "anomalies_false_positive_total",
		Help: "Number of false positive anomalies",
	})
	FalseNegativeAnomaliesTotal = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "anomalies_false_negative_total",
		Help: "Number of false negative anomalies",
	})
	RequestAnomaliesTotal = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "anomalies_request_total",
		Help: "Number of all request for check anomalies",
	})
)

func init() {
	prometheus.MustRegister(TotalRequests)
	prometheus.MustRegister(RequestDuration)
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func MetricsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		route := r.Pattern
		if route == "" {
			route = "unmatched"
		}
		TotalRequests.WithLabelValues(r.Method, route, strconv.Itoa(rec.status)).Inc()
		RequestDuration.WithLabelValues(r.Method, route).Observe(time.Since(start).Seconds())
	})
}

func ResetAnomalies() {
	DetectedAnomaliesTotal.Set(0)
	RealAnomaliesTotal.Set(0)
	FalsePositiveAnomaliesTotal.Set(0)
	FalseNegativeAnomaliesTotal.Set(0)
	RequestAnomaliesTotal.Set(0)
}
