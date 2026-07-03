// Package config cung cấp cấu hình ứng dụng từ biến môi trường.
// Hỗ trợ giá trị mặc định cho môi trường phát triển local.
package config

import (
	"os"
	"strconv"
)

// Config chứa tất cả tham số cấu hình cần thiết cho ứng dụng.
type Config struct {
	HTTPAddr          string // Địa chỉ lắng nghe HTTP (ví dụ: ":8080")
	RedisAddr         string // Địa chỉ Redis server (ví dụ: "redis:6379")
	RawUploadDir      string // Thư mục lưu video gốc upload lên
	HLSOutputDir      string // Thư mục đầu ra chứa các file HLS sau khi encode
	PublicBaseURL     string // Base URL công khai (để trống nếu dùng relative URL)
	WorkerConcurrency int    // Số worker đồng thời xử lý encode
}

// Load đọc cấu hình từ biến môi trường, dùng giá trị mặc định nếu không có.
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

// envString đọc biến môi trường dạng chuỗi, fallback nếu rỗng.
func envString(key string, fallback string) string {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	return value
}

// envInt đọc biến môi trường dạng số nguyên, fallback nếu rỗng hoặc không hợp lệ.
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
