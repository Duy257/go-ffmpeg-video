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
	VideoID    string     // Định danh duy nhất của video
	Filename   string     // Tên file gốc khi upload
	SizeBytes  int64      // Kích thước file gốc (bytes)
	State      VideoState // Trạng thái hiện tại
	StatusURL  string     // URL để poll trạng thái
	StreamURL  string     // Đường dẫn tới master.m3u8
	Error      string     // Thông báo lỗi (nếu có), tối đa 500 ký tự
	UploadedAt time.Time  // Thời gian upload
	UpdatedAt  time.Time  // Thời gian cập nhật cuối cùng
}

// Store định nghĩa interface để đọc/ghi trạng thái video.
// FakeStore implement interface này cho test, RedisStore cho production.
type Store interface {
	Set(ctx context.Context, record Record) error
	Get(ctx context.Context, videoID string) (Record, error)
	List(ctx context.Context) ([]Record, error)
}

// IndexKey trả về Redis key cho sorted-set index của catalog.
func IndexKey() string {
	return "videos:index"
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

	fields := map[string]any{
		"video_id":    record.VideoID,
		"filename":    record.Filename,
		"size_bytes":  record.SizeBytes,
		"status":      string(record.State),
		"status_url":  record.StatusURL,
		"stream_url":  record.StreamURL,
		"error":       TruncateError(record.Error),
		"uploaded_at": record.UploadedAt.Format(time.RFC3339Nano),
		"updated_at":  record.UpdatedAt.Format(time.RFC3339Nano),
	}

	if !record.UploadedAt.IsZero() {
		pipe := s.client.TxPipeline()
		pipe.HSet(ctx, Key(record.VideoID), fields)
		pipe.ZAdd(ctx, IndexKey(), redis.Z{
			Score:  float64(record.UploadedAt.UnixNano()),
			Member: record.VideoID,
		})
		_, err := pipe.Exec(ctx)
		return err
	}

	return s.client.HSet(ctx, Key(record.VideoID), fields).Err()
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
	return recordFromHash(values), nil
}

func (s *RedisStore) List(ctx context.Context) ([]Record, error) {
	videoIDs, err := s.client.ZRevRange(ctx, IndexKey(), 0, -1).Result()
	if err != nil {
		return nil, err
	}

	records := make([]Record, 0, len(videoIDs))
	for _, videoID := range videoIDs {
		record, err := s.Get(ctx, videoID)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		records = append(records, record)
	}
	return records, nil
}

func recordFromHash(values map[string]string) Record {
	updatedAt := parseStoredTime(values["updated_at"], values["updated_at_unix"])
	uploadedAt := parseStoredTime(values["uploaded_at"], "")
	sizeBytes, _ := strconv.ParseInt(values["size_bytes"], 10, 64)

	return Record{
		VideoID:    values["video_id"],
		Filename:   values["filename"],
		SizeBytes:  sizeBytes,
		State:      VideoState(values["status"]),
		StatusURL:  values["status_url"],
		StreamURL:  values["stream_url"],
		Error:      values["error"],
		UploadedAt: uploadedAt,
		UpdatedAt:  updatedAt,
	}
}

func parseStoredTime(rfc3339Value string, unixValue string) time.Time {
	if unixValue != "" {
		if seconds, err := strconv.ParseInt(unixValue, 10, 64); err == nil {
			return time.Unix(seconds, 0).UTC()
		}
	}
	if rfc3339Value == "" {
		return time.Time{}
	}
	parsed, _ := time.Parse(time.RFC3339Nano, rfc3339Value)
	return parsed
}
