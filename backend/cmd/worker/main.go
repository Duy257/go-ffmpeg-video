// Package main — Worker service cho go-ffmpeg.
// Lắng nghe Asynq queue, xử lý encode HLS, cập nhật trạng thái Redis.
package main

import (
	"log"

	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"

	"go-ffmpeg/internal/config"
	"go-ffmpeg/internal/status"
	"go-ffmpeg/internal/tasks"
	"go-ffmpeg/internal/worker"
)

func main() {
	cfg := config.Load()

	// Kết nối Redis dùng chung cho status store và Asynq server
	redisClient := redis.NewClient(&redis.Options{Addr: cfg.RedisAddr})
	statusStore := status.NewRedisStore(redisClient)
	handler := worker.NewHandler(statusStore)

	// Cấu hình Asynq server với số lượng worker đồng thời
	server := asynq.NewServer(
		asynq.RedisClientOpt{Addr: cfg.RedisAddr},
		asynq.Config{
			Concurrency: cfg.WorkerConcurrency,
			Queues: map[string]int{
				tasks.QueueVideo: 1, // Ưu tiên 1 cho queue video
			},
		},
	)

	// Đăng ký handler cho task encode HLS
	mux := asynq.NewServeMux()
	mux.HandleFunc(tasks.TypeEncodeHLS, handler.HandleEncodeHLS)

	log.Printf("worker listening for queue %s with concurrency %d", tasks.QueueVideo, cfg.WorkerConcurrency)
	if err := server.Run(mux); err != nil {
		log.Fatalf("worker failed: %v", err)
	}
}
