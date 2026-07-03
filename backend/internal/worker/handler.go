// Package worker xử lý các task encode HLS từ Asynq queue.
// Flow: decode payload → set processing → chạy FFmpeg → set ready (hoặc failed) → xoá raw.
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

// HLSRunner là interface chạy FFmpeg, cho phép mock trong test worker.
type HLSRunner interface {
	RunHLS(ctx context.Context, inputPath string, outputDir string) error
}

// Handler xử lý Asynq task, gồm status store và FFmpeg runner.
type Handler struct {
	StatusStore status.Store
	FFmpeg      HLSRunner
}

// NewHandler tạo handler với Redis status store và FFmpeg runner mặc định.
func NewHandler(store status.Store) Handler {
	return Handler{
		StatusStore: store,
		FFmpeg:      ffmpeg.Runner{},
	}
}

// HandleEncodeHLS là hàm xử lý chính cho task video:encode_hls.
// Cập nhật trạng thái qua các bước: processing → ready (hoặc failed).
// Chỉ xoá file raw gốc sau khi encode thành công.
func (h Handler) HandleEncodeHLS(ctx context.Context, task *asynq.Task) error {
	payload, err := tasks.DecodeEncodeHLSPayload(task)
	if err != nil {
		return err
	}

	streamURL := "/hls/" + payload.VideoID + "/master.m3u8"
	// Bước 1: đánh dấu đang xử lý
	if err := h.StatusStore.Set(ctx, status.Record{
		VideoID:   payload.VideoID,
		State:     status.Processing,
		StreamURL: streamURL,
		Error:     "",
		UpdatedAt: time.Now().UTC(),
	}); err != nil {
		return err
	}

	// Bước 2: tạo thư mục đầu ra
	if err := os.MkdirAll(payload.OutputDir, 0755); err != nil {
		return err
	}

	runner := h.FFmpeg
	if runner == nil {
		runner = ffmpeg.Runner{}
	}

	// Bước 3: thực thi FFmpeg
	if err := runner.RunHLS(ctx, payload.InputPath, payload.OutputDir); err != nil {
		// Ghi nhận thất bại nhưng không xoá file raw (giữ lại để debug)
		_ = h.StatusStore.Set(ctx, status.Record{
			VideoID:   payload.VideoID,
			State:     status.Failed,
			StreamURL: streamURL,
			Error:     status.TruncateError(err.Error()),
			UpdatedAt: time.Now().UTC(),
		})
		return err
	}

	// Bước 4: đánh dấu hoàn thành
	if err := h.StatusStore.Set(ctx, status.Record{
		VideoID:   payload.VideoID,
		State:     status.Ready,
		StreamURL: streamURL,
		Error:     "",
		UpdatedAt: time.Now().UTC(),
	}); err != nil {
		return err
	}

	// Bước 5: dọn dẹp file raw gốc sau khi encode thành công
	return os.Remove(payload.InputPath)
}
