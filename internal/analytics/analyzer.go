package analytics

import (
	"math"
	"sync"

	"iot-monitoring/internal/metrics"
	"iot-monitoring/internal/model"
)

const (
	windowSize       = 50
	anomalyThreshold = 2.0
)

type SensorInfo struct {
	LastValue    float64 `json:"last_value"`
	AvgValue     float64 `json:"rolling_avg"`
	ZScoreResult float64 `json:"z_score"`

	FalsePositiveAnomalyCount int `json:"false_positive_anomaly_count"`
	FalseNegativeAnomalyCount int `json:"false_negative_anomaly_count"`
	FoundAnomalyCount         int `json:"found_anomaly_count"`
	RealAnomalyCount          int `json:"real_anomaly_count"`

	LastIsAnomaly bool `json:"last_is_anomaly"`
}

type SensorState struct {
	Device string `json:"device"`

	CPUSensorInfo SensorInfo `json:"cpu_info"`
	RPSSensorInfo SensorInfo `json:"rps_info"`
}

type SensorAnalytics struct {
	Window model.TelemetryWindow

	CPUInfo SensorInfo
	RPSInfo SensorInfo
}

type Analyzer struct {
	mu sync.RWMutex

	Sensors map[string]*SensorAnalytics
}

func NewAnalyzer() *Analyzer {
	return &Analyzer{
		Sensors: make(map[string]*SensorAnalytics),
	}
}

func calculateZScore(
	data []float64,
	sum float64,
	sumSq float64,
	value float64,
) (float64, bool) {

	n := len(data)

	if n < windowSize {
		return 0, false
	}

	mean := sum / float64(n)

	variance := math.Max(
		0,
		sumSq/float64(n)-mean*mean,
	)

	stddev := math.Sqrt(variance)

	if stddev < 0.5 {
		return 0, false
	}

	score := (value - mean) / stddev

	return score, math.Abs(score) > anomalyThreshold
}

func addCPU(window *model.TelemetryWindow, value float64) {
	window.DataCPU = append(window.DataCPU, value)

	window.SumCPU += value
	window.SumSqCPU += value * value

	if len(window.DataCPU) > windowSize {
		oldest := window.DataCPU[0]

		window.DataCPU = window.DataCPU[1:]

		window.SumCPU -= oldest
		window.SumSqCPU -= oldest * oldest
	}
}

func addRPS(window *model.TelemetryWindow, value float64) {
	window.DataRPS = append(window.DataRPS, value)

	window.SumRPS += value
	window.SumSqRPS += value * value

	if len(window.DataRPS) > windowSize {
		oldest := window.DataRPS[0]

		window.DataRPS = window.DataRPS[1:]

		window.SumRPS -= oldest
		window.SumSqRPS -= oldest * oldest
	}
}

func updateAnomalyStats(
	info *SensorInfo,
	detected bool,
	real bool,
) {
	metrics.RequestAnomaliesTotal.Inc()

	if real {
		info.RealAnomalyCount++
		metrics.RealAnomaliesTotal.Inc()

	}

	if detected {
		info.FoundAnomalyCount++
		metrics.DetectedAnomaliesTotal.Inc()

	}
	if detected && !real {
		info.FalsePositiveAnomalyCount++
		metrics.FalsePositiveAnomaliesTotal.Inc()
	}

	if !detected && real {
		info.FalseNegativeAnomalyCount++
		metrics.FalseNegativeAnomaliesTotal.Inc()
	}

}

func (a *Analyzer) Process(point model.Telemetry) SensorState {
	a.mu.Lock()
	defer a.mu.Unlock()

	sensor, exists := a.Sensors[point.Device]

	if !exists {
		sensor = &SensorAnalytics{
			Window: model.TelemetryWindow{
				DataCPU: []float64{},
				DataRPS: []float64{},
			},
		}

		a.Sensors[point.Device] = sensor
	}

	window := &sensor.Window

	cpuZ, cpuZIsAnomaly := calculateZScore(
		window.DataCPU,
		window.SumCPU,
		window.SumSqCPU,
		point.CPU,
	)

	rpsZ, rpsZIsAnomaly := calculateZScore(
		window.DataRPS,
		window.SumRPS,
		window.SumSqRPS,
		point.RPS,
	)
	if !cpuZIsAnomaly {
		addCPU(window, point.CPU)
	}

	if !rpsZIsAnomaly {
		addRPS(window, point.RPS)
	}

	window.CPUZScore = cpuZ
	window.RPSZScore = rpsZ

	window.CPUAnomaly = cpuZIsAnomaly
	window.RPSAnomaly = rpsZIsAnomaly

	sensor.CPUInfo.LastValue = point.CPU
	sensor.CPUInfo.ZScoreResult = cpuZ
	sensor.CPUInfo.LastIsAnomaly = cpuZIsAnomaly

	if len(window.DataCPU) > 0 {
		sensor.CPUInfo.AvgValue = window.SumCPU / float64(len(window.DataCPU))
	}
	if len(window.DataRPS) > 0 {
		sensor.RPSInfo.AvgValue = window.SumRPS / float64(len(window.DataRPS))
	}

	sensor.RPSInfo.LastValue = point.RPS
	sensor.RPSInfo.ZScoreResult = rpsZ
	sensor.RPSInfo.LastIsAnomaly = rpsZIsAnomaly

	updateAnomalyStats(
		&sensor.CPUInfo,
		cpuZIsAnomaly,
		point.CPUAnomaly,
	)

	updateAnomalyStats(
		&sensor.RPSInfo,
		rpsZIsAnomaly,
		point.RPSAnomaly,
	)
	return a.buildState(point.Device, sensor)
}

func (a *Analyzer) buildState(
	device string,
	sensor *SensorAnalytics,
) SensorState {
	return SensorState{
		Device: device,

		CPUSensorInfo: sensor.CPUInfo,
		RPSSensorInfo: sensor.RPSInfo,
	}
}

func (a *Analyzer) GetTelemetryWindow(
	device string,
) model.TelemetryWindow {
	a.mu.RLock()
	defer a.mu.RUnlock()

	sensor, exists := a.Sensors[device]

	if !exists {
		return model.TelemetryWindow{}
	}

	window := sensor.Window

	window.DataCPU = append([]float64(nil), sensor.Window.DataCPU...)
	window.DataRPS = append([]float64(nil), sensor.Window.DataRPS...)

	window.LenCPU = len(window.DataCPU)
	window.LenRPS = len(window.DataRPS)

	return window
}

func (a *Analyzer) GetState(device string) SensorState {
	a.mu.RLock()
	defer a.mu.RUnlock()

	sensor, exists := a.Sensors[device]

	if !exists {
		return SensorState{}
	}

	return a.buildState(device, sensor)
}

func (a *Analyzer) ProcessRedis(
	point model.Telemetry,
	window model.TelemetryWindow,
) SensorState {
	a.mu.Lock()
	defer a.mu.Unlock()

	sensor, exists := a.Sensors[point.Device]
	if !exists {
		sensor = &SensorAnalytics{}
		a.Sensors[point.Device] = sensor
	}

	sensor.CPUInfo.LastValue = point.CPU
	sensor.CPUInfo.ZScoreResult = window.CPUZScore
	sensor.CPUInfo.LastIsAnomaly = window.CPUAnomaly

	sensor.RPSInfo.LastValue = point.RPS
	sensor.RPSInfo.ZScoreResult = window.RPSZScore
	sensor.RPSInfo.LastIsAnomaly = window.RPSAnomaly

	cpuLen := window.LenCPU
	if cpuLen == 0 {
		cpuLen = len(window.DataCPU)
	}
	if cpuLen > 0 {
		sensor.CPUInfo.AvgValue = window.SumCPU / float64(cpuLen)
	}

	rpsLen := window.LenRPS
	if rpsLen == 0 {
		rpsLen = len(window.DataRPS)
	}
	if rpsLen > 0 {
		sensor.RPSInfo.AvgValue = window.SumRPS / float64(rpsLen)
	}

	updateAnomalyStats(
		&sensor.CPUInfo,
		window.CPUAnomaly,
		point.CPUAnomaly,
	)

	updateAnomalyStats(
		&sensor.RPSInfo,
		window.RPSAnomaly,
		point.RPSAnomaly,
	)

	return a.buildState(point.Device, sensor)
}

func (a *Analyzer) Reset() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.Sensors = make(map[string]*SensorAnalytics)
	metrics.ResetAnomalies()
}
