package worker

import (
	"context"
	"os"
	"time"

	"github.com/hibiken/asynq"

	"go-ffmpeg/internal/ffmpeg"
	"go-ffmpeg/internal/status"
	"go-ffmpeg/internal/tasks"
)

type HLSRunner interface {
	RunHLS(ctx context.Context, inputPath string, outputDir string) error
}

type Handler struct {
	StatusStore status.Store
	FFmpeg      HLSRunner
}

func NewHandler(store status.Store) Handler {
	return Handler{
		StatusStore: store,
		FFmpeg:      ffmpeg.Runner{},
	}
}

func (h Handler) HandleEncodeHLS(ctx context.Context, task *asynq.Task) error {
	payload, err := tasks.DecodeEncodeHLSPayload(task)
	if err != nil {
		return err
	}

	streamURL := "/hls/" + payload.VideoID + "/master.m3u8"
	if err := h.StatusStore.Set(ctx, status.Record{
		VideoID:   payload.VideoID,
		State:     status.Processing,
		StreamURL: streamURL,
		Error:     "",
		UpdatedAt: time.Now().UTC(),
	}); err != nil {
		return err
	}

	if err := os.MkdirAll(payload.OutputDir, 0755); err != nil {
		return err
	}

	runner := h.FFmpeg
	if runner == nil {
		runner = ffmpeg.Runner{}
	}

	if err := runner.RunHLS(ctx, payload.InputPath, payload.OutputDir); err != nil {
		_ = h.StatusStore.Set(ctx, status.Record{
			VideoID:   payload.VideoID,
			State:     status.Failed,
			StreamURL: streamURL,
			Error:     status.TruncateError(err.Error()),
			UpdatedAt: time.Now().UTC(),
		})
		return err
	}

	if err := h.StatusStore.Set(ctx, status.Record{
		VideoID:   payload.VideoID,
		State:     status.Ready,
		StreamURL: streamURL,
		Error:     "",
		UpdatedAt: time.Now().UTC(),
	}); err != nil {
		return err
	}

	return os.Remove(payload.InputPath)
}
