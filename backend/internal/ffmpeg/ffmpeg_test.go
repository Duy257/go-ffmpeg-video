package ffmpeg

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// TestBuildHLSArgs kiểm tra tham số FFmpeg có đủ các thành phần bắt buộc.
func TestBuildHLSArgs(t *testing.T) {
	args := BuildHLSArgs("input.mp4", "/data/hls_streams/video-1")
	joined := strings.Join(args, " ")

	required := []string{
		"-y",
		"-i input.mp4",
		"split=2",
		"scale=-2:360",
		"scale=-2:720",
		"-b:v:0 800k",
		"-maxrate:v:0 856k",
		"-bufsize:v:0 1200k",
		"-b:a:0 96k",
		"-b:v:1 2800k",
		"-maxrate:v:1 2996k",
		"-bufsize:v:1 4200k",
		"-b:a:1 128k",
		"-hls_time 10",
		"-hls_playlist_type vod",
		"-hls_segment_filename /data/hls_streams/video-1/%v/segment_%03d.ts",
		"-master_pl_name master.m3u8",
		"-var_stream_map v:0,a:0,name:360p v:1,a:1,name:720p",
		"/data/hls_streams/video-1/%v/index.m3u8",
	}

	for _, item := range required {
		if !strings.Contains(joined, item) {
			t.Fatalf("args missing %q in %q", item, joined)
		}
	}
}

// TestRunHLSUsesExecutor kiểm tra Runner gọi Executor với tên "ffmpeg".
func TestRunHLSUsesExecutor(t *testing.T) {
	executor := &fakeExecutor{}
	runner := Runner{Executor: executor}

	err := runner.RunHLS(context.Background(), "input.mp4", "/data/hls_streams/video-1")
	if err != nil {
		t.Fatalf("RunHLS() error = %v", err)
	}
	if executor.name != "ffmpeg" {
		t.Fatalf("executor name = %q, want ffmpeg", executor.name)
	}
	if len(executor.args) == 0 {
		t.Fatal("executor args empty")
	}
}

// TestRunHLSTruncatesReturnedError kiểm tra lỗi được cắt ngắn ≤ 500 ký tự.
func TestRunHLSTruncatesReturnedError(t *testing.T) {
	long := strings.Repeat("x", 700)
	runner := Runner{Executor: &fakeExecutor{err: errors.New(long)}}

	err := runner.RunHLS(context.Background(), "input.mp4", "/data/hls_streams/video-1")
	if err == nil {
		t.Fatal("RunHLS() error = nil, want error")
	}
	if len(err.Error()) > 500 {
		t.Fatalf("error length = %d, want <= 500", len(err.Error()))
	}
}

// fakeExecutor giả lập Executor để test không cần FFmpeg thật.
type fakeExecutor struct {
	name string
	args []string
	err  error
}

func (f *fakeExecutor) Run(ctx context.Context, name string, args ...string) error {
	f.name = name
	f.args = args
	return f.err
}
