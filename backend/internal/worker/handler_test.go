package worker

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/hibiken/asynq"

	"go-ffmpeg/internal/status"
	"go-ffmpeg/internal/tasks"
)

// TestHandleEncodeHLSSuccess kiểm tra flow thành công:
// raw file được xoá, trạng thái → ready, runner nhận đúng input.
func TestHandleEncodeHLSSuccess(t *testing.T) {
	ctx := context.Background()
	rawDir := t.TempDir()
	outputDir := t.TempDir()
	inputPath := filepath.Join(rawDir, "video.mp4")
	if err := os.WriteFile(inputPath, []byte("video"), 0644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	store := status.NewFakeStore()
	runner := &fakeRunner{}
	handler := Handler{StatusStore: store, FFmpeg: runner}
	task := mustTask(t, tasks.EncodeHLSPayload{
		VideoID:   "video-1",
		InputPath: inputPath,
		OutputDir: outputDir,
	})

	if err := handler.HandleEncodeHLS(ctx, task); err != nil {
		t.Fatalf("HandleEncodeHLS() error = %v", err)
	}

	record, err := store.Get(ctx, "video-1")
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if record.State != status.Ready {
		t.Fatalf("state = %q, want ready", record.State)
	}
	if record.Error != "" {
		t.Fatalf("error = %q, want empty", record.Error)
	}
	// File raw phải được xoá sau khi encode thành công
	if _, err := os.Stat(inputPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("raw file still exists or unexpected stat error: %v", err)
	}
	if runner.inputPath != inputPath {
		t.Fatalf("runner inputPath = %q, want %q", runner.inputPath, inputPath)
	}
}

// TestHandleEncodeHLSFailureKeepsRawUpload kiểm tra khi encode thất bại:
// trạng thái → failed, raw file được giữ lại để debug.
func TestHandleEncodeHLSFailureKeepsRawUpload(t *testing.T) {
	ctx := context.Background()
	rawDir := t.TempDir()
	outputDir := t.TempDir()
	inputPath := filepath.Join(rawDir, "video.mp4")
	if err := os.WriteFile(inputPath, []byte("video"), 0644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	store := status.NewFakeStore()
	handler := Handler{
		StatusStore: store,
		FFmpeg:      &fakeRunner{err: errors.New("ffmpeg failed: exit status 1")},
	}
	task := mustTask(t, tasks.EncodeHLSPayload{
		VideoID:   "video-2",
		InputPath: inputPath,
		OutputDir: outputDir,
	})

	err := handler.HandleEncodeHLS(ctx, task)
	if err == nil {
		t.Fatal("HandleEncodeHLS() error = nil, want error")
	}

	record, getErr := store.Get(ctx, "video-2")
	if getErr != nil {
		t.Fatalf("Get() error = %v", getErr)
	}
	if record.State != status.Failed {
		t.Fatalf("state = %q, want failed", record.State)
	}
	if record.Error == "" {
		t.Fatal("error field empty")
	}
	// File raw KHÔNG được xoá khi encode thất bại
	if _, statErr := os.Stat(inputPath); statErr != nil {
		t.Fatalf("raw file was removed on failure: %v", statErr)
	}
}

func TestHandleEncodeHLSPreservesUploadMetadata(t *testing.T) {
	ctx := context.Background()
	rawDir := t.TempDir()
	outputDir := t.TempDir()
	inputPath := filepath.Join(rawDir, "video.mp4")
	if err := os.WriteFile(inputPath, []byte("video"), 0644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	uploadedAt := time.Date(2026, 7, 3, 9, 0, 0, 0, time.UTC)
	store := status.NewFakeStore()
	if err := store.Set(ctx, status.Record{
		VideoID:    "video-1",
		Filename:   "movie.mp4",
		SizeBytes:  123,
		State:      status.Queued,
		StatusURL:  "/api/videos/video-1/status",
		StreamURL:  "/hls/video-1/master.m3u8",
		UploadedAt: uploadedAt,
		UpdatedAt:  uploadedAt,
	}); err != nil {
		t.Fatalf("Set() error = %v", err)
	}

	handler := Handler{StatusStore: store, FFmpeg: &fakeRunner{}}
	task := mustTask(t, tasks.EncodeHLSPayload{
		VideoID:   "video-1",
		InputPath: inputPath,
		OutputDir: outputDir,
	})

	if err := handler.HandleEncodeHLS(ctx, task); err != nil {
		t.Fatalf("HandleEncodeHLS() error = %v", err)
	}

	record, err := store.Get(ctx, "video-1")
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if record.State != status.Ready {
		t.Fatalf("state = %q, want ready", record.State)
	}
	if record.Filename != "movie.mp4" || record.SizeBytes != 123 || !record.UploadedAt.Equal(uploadedAt) {
		t.Fatalf("metadata not preserved: %#v", record)
	}

	videos, err := store.List(ctx)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(videos) != 1 || videos[0].VideoID != "video-1" {
		t.Fatalf("listed videos = %#v, want video-1", videos)
	}
}

func TestHandleEncodeHLSFallbackRecordIsNotListed(t *testing.T) {
	ctx := context.Background()
	rawDir := t.TempDir()
	outputDir := t.TempDir()
	inputPath := filepath.Join(rawDir, "video.mp4")
	if err := os.WriteFile(inputPath, []byte("video"), 0644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	store := status.NewFakeStore()
	handler := Handler{StatusStore: store, FFmpeg: &fakeRunner{}}
	task := mustTask(t, tasks.EncodeHLSPayload{
		VideoID:   "fallback-video",
		InputPath: inputPath,
		OutputDir: outputDir,
	})

	if err := handler.HandleEncodeHLS(ctx, task); err != nil {
		t.Fatalf("HandleEncodeHLS() error = %v", err)
	}

	videos, err := store.List(ctx)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(videos) != 0 {
		t.Fatalf("len(videos) = %d, want 0 for fallback record", len(videos))
	}
}

// mustTask tạo Asynq task từ payload, fail test nếu lỗi.
func mustTask(t *testing.T, payload tasks.EncodeHLSPayload) *asynq.Task {
	t.Helper()
	task, err := tasks.NewEncodeHLSTask(payload)
	if err != nil {
		t.Fatalf("NewEncodeHLSTask() error = %v", err)
	}
	return task
}

// fakeRunner giả lập HLSRunner để test không cần FFmpeg thật.
type fakeRunner struct {
	inputPath string
	outputDir string
	err       error
}

func (f *fakeRunner) RunHLS(ctx context.Context, inputPath string, outputDir string) error {
	f.inputPath = inputPath
	f.outputDir = outputDir
	return f.err
}
