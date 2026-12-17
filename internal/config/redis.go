package config

import (
	"cmp"
	"iot-monitoring/internal/model"
	"net"
	"os"
	"strconv"
	"time"
)

func LoadConfigRedis() (*model.ConfigRedis, error) {

	port := cmp.Or(os.Getenv("REDIS_PORT"), "6379")
	host := cmp.Or(os.Getenv("REDIS_HOST"), "localhost")
	user := cmp.Or(os.Getenv("REDIS_USER"))
	password := cmp.Or(os.Getenv("REDIS_PASSWORD"))
	db, err := strconv.Atoi(cmp.Or(os.Getenv("REDIS_DB"), "0"))
	if err != nil {
		return nil, err
	}
	maxRetries, err := strconv.Atoi(cmp.Or(os.Getenv("REDIS_MAX_RETRIES"), "5"))
	if err != nil {
		return nil, err
	}

	dialTimeout, err := time.ParseDuration(
		cmp.Or(os.Getenv("REDIS_DIAL_TIMEOUT"), "1s"))
	if err != nil {
		return nil, err
	}

	timeout, err := time.ParseDuration(
		cmp.Or(os.Getenv("REDIS_TIMEOUT"), "1s"))
	if err != nil {
		return nil, err
	}
	TTL, err := time.ParseDuration(
		cmp.Or(os.Getenv("REDIS_TTL"), "5m"))
	if err != nil {
		return nil, err
	}
	return &model.ConfigRedis{
		Addr:        net.JoinHostPort(host, port),
		User:        user,
		Password:    password,
		DB:          db,
		MaxRetries:  maxRetries,
		DialTimeout: dialTimeout,
		Timeout:     timeout,
		TTL:         TTL,
	}, nil

}
