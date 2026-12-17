package model

type Telemetry struct {
	Device     string  `json:"device"`
	Timestamp  string  `json:"timestamp"`
	CPU        float64 `json:"CPU"`
	RPS        float64 `json:"RPS"`
	CPUAnomaly bool    `json:"CPU_anomaly"`
	RPSAnomaly bool    `json:"RPS_anomaly"`
}

type TelemetryWindow struct {
	DataCPU    []float64 `json:"data_CPU"`
	DataRPS    []float64 `json:"data_RPS"`
	SumCPU     float64   `json:"sum_CPU"`
	SumRPS     float64   `json:"sum_RPS"`
	SumSqCPU   float64   `json:"sum_sq_CPU"`
	SumSqRPS   float64   `json:"sum_sq_RPS"`
	CPUZScore  float64   `json:"last_zscore_CPU"`
	RPSZScore  float64   `json:"last_zscore_RPS"`
	CPUAnomaly bool      `json:"last_is_anomaly_CPU"`
	RPSAnomaly bool      `json:"last_is_anomaly_RPS"`
	LenCPU     int       `json:"len_CPU"`
	LenRPS     int       `json:"len_RPS"`
}
