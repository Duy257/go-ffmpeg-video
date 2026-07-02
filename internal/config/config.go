package config

import (
	"os"
	"strconv"
)

type Config struct {
	HTTPAddr          string
	RedisAddr         string
	RawUploadDir      string
	HLSOutputDir      string
	PublicBaseURL     string
	WorkerConcurrency int
}

func Load() Config {
	return Config{
		HTTPAddr:          envString("HTTP_ADDR", ":8080"),
		RedisAddr:         envString("REDIS_ADDR", "redis:6379"),
		RawUploadDir:      envString("RAW_UPLOAD_DIR", "/data/raw_uploads"),
		HLSOutputDir:      envString("HLS_OUTPUT_DIR", "/data/hls_streams"),
		PublicBaseURL:     envString("PUBLIC_BASE_URL", ""),
		WorkerConcurrency: envInt("WORKER_CONCURRENCY", 2),
	}
}

func envString(key string, fallback string) string {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	return value
}

func envInt(key string, fallback int) int {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed <= 0 {
		return fallback
	}
	return parsed
}
