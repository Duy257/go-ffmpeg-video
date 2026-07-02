package status

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

type VideoState string

const (
	Queued     VideoState = "queued"
	Processing VideoState = "processing"
	Ready      VideoState = "ready"
	Failed     VideoState = "failed"
)

var ErrNotFound = errors.New("video status not found")

type Record struct {
	VideoID   string
	State     VideoState
	StreamURL string
	Error     string
	UpdatedAt time.Time
}

type Store interface {
	Set(ctx context.Context, record Record) error
	Get(ctx context.Context, videoID string) (Record, error)
}

type RedisStore struct {
	client redis.UniversalClient
}

func NewRedisStore(client redis.UniversalClient) *RedisStore {
	return &RedisStore{client: client}
}

func Key(videoID string) string {
	return "video:" + videoID + ":status"
}

func TruncateError(message string) string {
	if len(message) <= 500 {
		return message
	}
	return message[:500]
}

func (s *RedisStore) Set(ctx context.Context, record Record) error {
	if record.UpdatedAt.IsZero() {
		record.UpdatedAt = time.Now().UTC()
	}

	return s.client.HSet(ctx, Key(record.VideoID), map[string]any{
		"video_id":   record.VideoID,
		"status":     string(record.State),
		"stream_url": record.StreamURL,
		"error":      TruncateError(record.Error),
		"updated_at": record.UpdatedAt.Format(time.RFC3339Nano),
	}).Err()
}

func (s *RedisStore) Get(ctx context.Context, videoID string) (Record, error) {
	values, err := s.client.HGetAll(ctx, Key(videoID)).Result()
	if err != nil {
		return Record{}, err
	}
	if len(values) == 0 {
		return Record{}, ErrNotFound
	}

	updatedAtUnix := values["updated_at_unix"]
	if updatedAtUnix != "" {
		if seconds, parseErr := strconv.ParseInt(updatedAtUnix, 10, 64); parseErr == nil {
			return Record{
				VideoID:   values["video_id"],
				State:     VideoState(values["status"]),
				StreamURL: values["stream_url"],
				Error:     values["error"],
				UpdatedAt: time.Unix(seconds, 0).UTC(),
			}, nil
		}
	}

	updatedAt, _ := time.Parse(time.RFC3339Nano, values["updated_at"])
	return Record{
		VideoID:   values["video_id"],
		State:     VideoState(values["status"]),
		StreamURL: values["stream_url"],
		Error:     values["error"],
		UpdatedAt: updatedAt,
	}, nil
}
