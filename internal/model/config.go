package model

import "time"

type SensorConfig struct {
	BaseValue         float64
	MaxStep           float64
	Max               float64
	Min               float64
	AnomalyProb       float64
	AnomalyMultiplier float64
}

type Config struct {
	ServerURL string

	Duration time.Duration
	Workers  int
	Interval time.Duration
	Timeout  time.Duration
	Seed     uint64

	CPUConfig SensorConfig

	RPSConfig SensorConfig
}

type ConfigRedis struct {
	Addr        string
	Password    string
	User        string
	DB          int
	MaxRetries  int
	DialTimeout time.Duration
	Timeout     time.Duration
	TTL         time.Duration
}
