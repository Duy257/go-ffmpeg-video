// Package status quản lý trạng thái video dưới dạng Redis hash.
// Các trạng thái: queued → processing → ready | failed.
package status

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// VideoState là kiểu liệt kê trạng thái của một video.
type VideoState string

const (
	Queued     VideoState = "queued"     // Video đã được upload và chờ xử lý
	Processing VideoState = "processing" // Worker đang encode HLS
	Ready      VideoState = "ready"      // Encode hoàn thành, sẵn sàng phát
	Failed     VideoState = "failed"     // Encode thất bại, xem trường Error
)

// ErrNotFound trả về khi videoID không tồn tại trong store.
var ErrNotFound = errors.New("video status not found")

// Record là dữ liệu trạng thái của một video.
type Record struct {
	VideoID   string     // Định danh duy nhất của video
	State     VideoState // Trạng thái hiện tại
	StreamURL string     // Đường dẫn tới master.m3u8
	Error     string     // Thông báo lỗi (nếu có), tối đa 500 ký tự
	UpdatedAt time.Time  // Thời gian cập nhật cuối cùng
}

// Store định nghĩa interface để đọc/ghi trạng thái video.
// FakeStore implement interface này cho test, RedisStore cho production.
type Store interface {
	Set(ctx context.Context, record Record) error
	Get(ctx context.Context, videoID string) (Record, error)
}

// RedisStore implements Store dùng Redis hash.
type RedisStore struct {
	client redis.UniversalClient
}

// NewRedisStore tạo store mới kết nối tới Redis.
func NewRedisStore(client redis.UniversalClient) *RedisStore {
	return &RedisStore{client: client}
}

// Key tạo Redis key theo format "video:{videoID}:status".
func Key(videoID string) string {
	return "video:" + videoID + ":status"
}

// TruncateError cắt chuỗi lỗi xuống tối đa 500 ký tự trước khi lưu Redis.
func TruncateError(message string) string {
	if len(message) <= 500 {
		return message
	}
	return message[:500]
}

// Set ghi trạng thái video vào Redis hash.
// Tự động gán thời gian nếu UpdatedAt chưa được set.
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

// Get đọc trạng thái video từ Redis hash.
// Hỗ trợ cả updated_at_unix (cũ) và updated_at (RFC3339Nano) để tương thích.
func (s *RedisStore) Get(ctx context.Context, videoID string) (Record, error) {
	values, err := s.client.HGetAll(ctx, Key(videoID)).Result()
	if err != nil {
		return Record{}, err
	}
	if len(values) == 0 {
		return Record{}, ErrNotFound
	}

	// Thử parse dạng Unix timestamp trước cho tương thích ngược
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

	// Fallback: parse dạng RFC3339Nano
	updatedAt, _ := time.Parse(time.RFC3339Nano, values["updated_at"])
	return Record{
		VideoID:   values["video_id"],
		State:     VideoState(values["status"]),
		StreamURL: values["stream_url"],
		Error:     values["error"],
		UpdatedAt: updatedAt,
	}, nil
}
