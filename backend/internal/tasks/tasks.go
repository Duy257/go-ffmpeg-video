// Package tasks định nghĩa payload và helper cho Asynq task encode HLS.
// Cung cấp Enqueuer interface để API có thể đẩy task vào hàng đợi.
package tasks

import (
	"context"
	"encoding/json"

	"github.com/hibiken/asynq"
)

const (
	// TypeEncodeHLS là định danh loại task dùng cho Asynq.
	TypeEncodeHLS = "video:encode_hls"
	// QueueVideo là tên hàng đợi cho tác vụ xử lý video.
	QueueVideo = "video_processing"
)

// EncodeHLSPayload chứa thông tin cần thiết để worker thực hiện encode HLS.
type EncodeHLSPayload struct {
	VideoID   string `json:"video_id"`   // ID của video cần encode
	InputPath string `json:"input_path"` // Đường dẫn file video gốc
	OutputDir string `json:"output_dir"` // Thư mục đầu ra chứa HLS segments
}

// Enqueuer là interface để đẩy task encode vào hàng đợi.
type Enqueuer interface {
	Enqueue(ctx context.Context, payload EncodeHLSPayload) error
}

// AsynqEnqueuer implements Enqueuer dùng Asynq client.
type AsynqEnqueuer struct {
	client *asynq.Client
}

// NewAsynqEnqueuer tạo enqueuer mới.
func NewAsynqEnqueuer(client *asynq.Client) *AsynqEnqueuer {
	return &AsynqEnqueuer{client: client}
}

// NewEncodeHLSTask tạo Asynq task từ payload với loại TypeEncodeHLS.
func NewEncodeHLSTask(payload EncodeHLSPayload) (*asynq.Task, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	return asynq.NewTask(TypeEncodeHLS, data), nil
}

// DecodeEncodeHLSPayload giải mã payload từ Asynq task nhận được.
func DecodeEncodeHLSPayload(task *asynq.Task) (EncodeHLSPayload, error) {
	var payload EncodeHLSPayload
	if err := json.Unmarshal(task.Payload(), &payload); err != nil {
		return EncodeHLSPayload{}, err
	}
	return payload, nil
}

// Enqueue tạo task và đẩy vào hàng đợi video_processing với tối đa 3 lần thử lại.
func (e *AsynqEnqueuer) Enqueue(ctx context.Context, payload EncodeHLSPayload) error {
	task, err := NewEncodeHLSTask(payload)
	if err != nil {
		return err
	}
	_, err = e.client.EnqueueContext(ctx, task, asynq.Queue(QueueVideo), asynq.MaxRetry(3))
	return err
}
