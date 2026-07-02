package worker

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/hibiken/asynq"

	"go-ffmpeg/internal/status"
	"go-ffmpeg/internal/tasks"
)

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
	if _, err := os.Stat(inputPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("raw file still exists or unexpected stat error: %v", err)
	}
	if runner.inputPath != inputPath {
		t.Fatalf("runner inputPath = %q, want %q", runner.inputPath, inputPath)
	}
}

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
	if _, statErr := os.Stat(inputPath); statErr != nil {
		t.Fatalf("raw file was removed on failure: %v", statErr)
	}
}

func mustTask(t *testing.T, payload tasks.EncodeHLSPayload) *asynq.Task {
	t.Helper()
	task, err := tasks.NewEncodeHLSTask(payload)
	if err != nil {
		t.Fatalf("NewEncodeHLSTask() error = %v", err)
	}
	return task
}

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
