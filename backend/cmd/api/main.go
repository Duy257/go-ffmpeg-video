// Package main — API service cho go-ffmpeg.
// Khởi tạo Redis client, Asynq client, và Gin server.
package main

import (
	"log"

	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"

	"go-ffmpeg/internal/api"
	"go-ffmpeg/internal/config"
	"go-ffmpeg/internal/status"
	"go-ffmpeg/internal/tasks"
)

func main() {
	cfg := config.Load()

	// Kết nối Redis dùng chung cho cả status store và Asynq queue
	redisClient := redis.NewClient(&redis.Options{Addr: cfg.RedisAddr})
	statusStore := status.NewRedisStore(redisClient)
	asynqClient := asynq.NewClient(asynq.RedisClientOpt{Addr: cfg.RedisAddr})
	defer asynqClient.Close()

	// Gắn kết router với các dependencies
	router := api.NewRouter(api.Config{
		RawUploadDir: cfg.RawUploadDir,
		HLSOutputDir: cfg.HLSOutputDir,
		StatusStore:  statusStore,
		Queue:        tasks.NewAsynqEnqueuer(asynqClient),
	})

	log.Printf("api listening on %s", cfg.HTTPAddr)
	if err := router.Run(cfg.HTTPAddr); err != nil {
		log.Fatalf("api failed: %v", err)
	}
}
