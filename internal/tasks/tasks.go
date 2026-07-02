package tasks

import (
	"context"
	"encoding/json"

	"github.com/hibiken/asynq"
)

const (
	TypeEncodeHLS = "video:encode_hls"
	QueueVideo    = "video_processing"
)

type EncodeHLSPayload struct {
	VideoID   string `json:"video_id"`
	InputPath string `json:"input_path"`
	OutputDir string `json:"output_dir"`
}

type Enqueuer interface {
	Enqueue(ctx context.Context, payload EncodeHLSPayload) error
}

type AsynqEnqueuer struct {
	client *asynq.Client
}

func NewAsynqEnqueuer(client *asynq.Client) *AsynqEnqueuer {
	return &AsynqEnqueuer{client: client}
}

func NewEncodeHLSTask(payload EncodeHLSPayload) (*asynq.Task, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	return asynq.NewTask(TypeEncodeHLS, data), nil
}

func DecodeEncodeHLSPayload(task *asynq.Task) (EncodeHLSPayload, error) {
	var payload EncodeHLSPayload
	if err := json.Unmarshal(task.Payload(), &payload); err != nil {
		return EncodeHLSPayload{}, err
	}
	return payload, nil
}

func (e *AsynqEnqueuer) Enqueue(ctx context.Context, payload EncodeHLSPayload) error {
	task, err := NewEncodeHLSTask(payload)
	if err != nil {
		return err
	}
	_, err = e.client.EnqueueContext(ctx, task, asynq.Queue(QueueVideo), asynq.MaxRetry(3))
	return err
}
