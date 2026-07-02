// Package ffmpeg xây dựng và thực thi lệnh FFmpeg để tạo HLS ABR (360p + 720p).
// Tách biệt việc xây dựng tham số (BuildHLSArgs) khỏi thực thi (Executor) để dễ test.
package ffmpeg

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
)

// Executor là interface thực thi lệnh, cho phép mock trong test.
type Executor interface {
	Run(ctx context.Context, name string, args ...string) error
}

// CommandExecutor implements Executor bằng os/exec, chạy FFmpeg thật.
type CommandExecutor struct{}

// Runner chứa Executor để chạy lệnh FFmpeg. Mặc định dùng CommandExecutor.
type Runner struct {
	Executor Executor
}

// BuildHLSArgs xây dựng tham số FFmpeg cho ABR HLS với 2 rendition 360p và 720p.
// Dùng filter_complex split để xử lý một đầu vào thành nhiều đầu ra.
func BuildHLSArgs(inputPath string, outputDir string) []string {
	// %v được FFmpeg thay thế bằng tên rendition (360p, 720p)
	segmentPattern := filepath.ToSlash(filepath.Join(outputDir, "%v", "segment_%03d.ts"))
	playlistPattern := filepath.ToSlash(filepath.Join(outputDir, "%v", "index.m3u8"))

	return []string{
		"-y", // Ghi đè file đầu ra
		"-i", inputPath,
		// Split luồng video thành 2, scale mỗi luồng xuống 360p và 720p
		"-filter_complex", "[0:v]split=2[v360src][v720src];[v360src]scale=-2:360[v360];[v720src]scale=-2:720[v720]",
		// Rendition 360p
		"-map", "[v360]",
		"-map", "0:a:0",
		"-c:v:0", "libx264",
		"-b:v:0", "800k",
		"-maxrate:v:0", "856k",
		"-bufsize:v:0", "1200k",
		"-c:a:0", "aac",
		"-b:a:0", "96k",
		// Rendition 720p
		"-map", "[v720]",
		"-map", "0:a:0",
		"-c:v:1", "libx264",
		"-b:v:1", "2800k",
		"-maxrate:v:1", "2996k",
		"-bufsize:v:1", "4200k",
		"-c:a:1", "aac",
		"-b:a:1", "128k",
		// HLS output
		"-f", "hls",
		"-hls_time", "10",
		"-hls_playlist_type", "vod",
		"-hls_segment_filename", segmentPattern,
		"-master_pl_name", "master.m3u8",
		"-var_stream_map", "v:0,a:0,name:360p v:1,a:1,name:720p",
		playlistPattern,
	}
}

// RunHLS thực thi lệnh FFmpeg với các tham số đã xây dựng.
// Cắt ngắn lỗi xuống 500 ký tự trước khi trả về.
func (r Runner) RunHLS(ctx context.Context, inputPath string, outputDir string) error {
	executor := r.Executor
	if executor == nil {
		executor = CommandExecutor{}
	}
	if err := executor.Run(ctx, "ffmpeg", BuildHLSArgs(inputPath, outputDir)...); err != nil {
		return fmt.Errorf("%s", truncate(err.Error()))
	}
	return nil
}

// Run thực thi lệnh hệ thống. Gom cả stdout và stderr vào thông báo lỗi.
func (CommandExecutor) Run(ctx context.Context, name string, args ...string) error {
	output, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("ffmpeg failed: %v: %s", err, string(output))
	}
	return nil
}

// truncate cắt chuỗi lỗi xuống tối đa 500 ký tự.
func truncate(message string) string {
	if len(message) <= 500 {
		return message
	}
	return message[:500]
}
