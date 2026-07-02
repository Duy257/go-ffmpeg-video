package config

import "testing"

// TestLoadDefaults kiểm tra giá trị mặc định khi không set biến môi trường.
func TestLoadDefaults(t *testing.T) {
	t.Setenv("HTTP_ADDR", "")
	t.Setenv("REDIS_ADDR", "")
	t.Setenv("RAW_UPLOAD_DIR", "")
	t.Setenv("HLS_OUTPUT_DIR", "")
	t.Setenv("PUBLIC_BASE_URL", "")
	t.Setenv("WORKER_CONCURRENCY", "")

	cfg := Load()

	if cfg.HTTPAddr != ":8080" {
		t.Fatalf("HTTPAddr = %q, want :8080", cfg.HTTPAddr)
	}
	if cfg.RedisAddr != "redis:6379" {
		t.Fatalf("RedisAddr = %q, want redis:6379", cfg.RedisAddr)
	}
	if cfg.RawUploadDir != "/data/raw_uploads" {
		t.Fatalf("RawUploadDir = %q, want /data/raw_uploads", cfg.RawUploadDir)
	}
	if cfg.HLSOutputDir != "/data/hls_streams" {
		t.Fatalf("HLSOutputDir = %q, want /data/hls_streams", cfg.HLSOutputDir)
	}
	if cfg.PublicBaseURL != "" {
		t.Fatalf("PublicBaseURL = %q, want empty", cfg.PublicBaseURL)
	}
	if cfg.WorkerConcurrency != 2 {
		t.Fatalf("WorkerConcurrency = %d, want 2", cfg.WorkerConcurrency)
	}
}

// TestLoadOverrides kiểm tra khi set biến môi trường, giá trị phải được ghi đè.
func TestLoadOverrides(t *testing.T) {
	t.Setenv("HTTP_ADDR", ":9090")
	t.Setenv("REDIS_ADDR", "localhost:6379")
	t.Setenv("RAW_UPLOAD_DIR", "tmp/raw")
	t.Setenv("HLS_OUTPUT_DIR", "tmp/hls")
	t.Setenv("PUBLIC_BASE_URL", "http://localhost:8080")
	t.Setenv("WORKER_CONCURRENCY", "4")

	cfg := Load()

	if cfg.HTTPAddr != ":9090" {
		t.Fatalf("HTTPAddr = %q, want :9090", cfg.HTTPAddr)
	}
	if cfg.RedisAddr != "localhost:6379" {
		t.Fatalf("RedisAddr = %q, want localhost:6379", cfg.RedisAddr)
	}
	if cfg.RawUploadDir != "tmp/raw" {
		t.Fatalf("RawUploadDir = %q, want tmp/raw", cfg.RawUploadDir)
	}
	if cfg.HLSOutputDir != "tmp/hls" {
		t.Fatalf("HLSOutputDir = %q, want tmp/hls", cfg.HLSOutputDir)
	}
	if cfg.PublicBaseURL != "http://localhost:8080" {
		t.Fatalf("PublicBaseURL = %q, want http://localhost:8080", cfg.PublicBaseURL)
	}
	if cfg.WorkerConcurrency != 4 {
		t.Fatalf("WorkerConcurrency = %d, want 4", cfg.WorkerConcurrency)
	}
}

// TestLoadInvalidConcurrencyFallsBackToDefault kiểm tra fallback về mặc định
// khi biến WORKER_CONCURRENCY không phải số hợp lệ.
func TestLoadInvalidConcurrencyFallsBackToDefault(t *testing.T) {
	t.Setenv("WORKER_CONCURRENCY", "not-a-number")

	cfg := Load()

	if cfg.WorkerConcurrency != 2 {
		t.Fatalf("WorkerConcurrency = %d, want 2", cfg.WorkerConcurrency)
	}
}
