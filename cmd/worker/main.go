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

	redisClient := redis.NewClient(&redis.Options{Addr: cfg.RedisAddr})
	statusStore := status.NewRedisStore(redisClient)
	handler := worker.NewHandler(statusStore)

	server := asynq.NewServer(
		asynq.RedisClientOpt{Addr: cfg.RedisAddr},
		asynq.Config{
			Concurrency: cfg.WorkerConcurrency,
			Queues: map[string]int{
				tasks.QueueVideo: 1,
			},
		},
	)

	mux := asynq.NewServeMux()
	mux.HandleFunc(tasks.TypeEncodeHLS, handler.HandleEncodeHLS)

	log.Printf("worker listening for queue %s with concurrency %d", tasks.QueueVideo, cfg.WorkerConcurrency)
	if err := server.Run(mux); err != nil {
		log.Fatalf("worker failed: %v", err)
	}
}
